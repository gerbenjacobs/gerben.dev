package gerbendev

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	htmlRenderer "github.com/yuin/goldmark/renderer/html"
	"go.abhg.dev/goldmark/frontmatter"
	"go.abhg.dev/goldmark/hashtag"
)

var gm goldmark.Markdown

type KindyType string

const (
	KindyEditorPath  = "/kindy"
	KindyDataPath    = "/kd/"
	KindyContentPath = "content/kindy/"

	KindyURLLikes   = "/likes/"
	KindyURLNotes   = "/notes/"
	KindyURLPhotos  = "/photos/"
	KindyURLPosts   = "/posts/"
	KindyURLReposts = "/reposts/"
	KindyURLReplies = "/replies/"

	KindySummaryLike   = "Liked"
	KindySummaryRepost = "Reposted"

	KindyTypeInvalid KindyType = "invalid"
	KindyTypeNote    KindyType = "note"
	KindyTypePost    KindyType = "post"
	KindyTypePhoto   KindyType = "photo"
	KindyTypeLike    KindyType = "like"
	KindyTypeRepost  KindyType = "repost"
	KindyTypeReplies KindyType = "reply"
)

type HashtagResolver struct{}

func (r *HashtagResolver) ResolveHashtag(n *hashtag.Node) (destination []byte, err error) {
	// if parent type is a link, we don't want to resolve it
	if n.Parent().Kind() == ast.KindLink {
		return nil, nil
	}
	return append([]byte("/tags/"), n.Tag...), nil
}

func init() {
	gm = goldmark.New(
		goldmark.WithRendererOptions(htmlRenderer.WithUnsafe()),
		goldmark.WithExtensions(
			extension.GFM,
			extension.Footnote,
			&frontmatter.Extender{},
			&hashtag.Extender{
				Resolver: &HashtagResolver{},
				Variant:  hashtag.ObsidianVariant,
				Attributes: []hashtag.Attribute{
					{
						Name:  "class",
						Value: "p-category",
					},
					{
						Name:  "rel",
						Value: "tag",
					},
				},
			},
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
		),
	)
}

// Kindy is a data structure for content that adheres to Microformats 2
type Kindy struct {
	Type        KindyType          `json:"type"`
	Title       string             `json:"title,omitempty"`
	Summary     template.HTML      `json:"summary,omitempty"`
	Content     template.HTML      `json:"content,omitempty"`
	Markdown    string             `json:"markdown,omitempty"`
	Image       string             `json:"image,omitempty"`
	PublishedAt time.Time          `json:"publishedAt"`
	Slug        string             `json:"slug,omitempty"`
	Permalink   string             `json:"permalink,omitempty"`
	Author      *KindyAuthor       `json:"author,omitempty"`
	Syndication []KindySyndication `json:"syndication,omitempty"`
	LikeOf      string             `json:"likeOf,omitempty"`
	RepostOf    string             `json:"repostOf,omitempty"`
	ReplyTo     string             `json:"replyTo,omitempty"`
	Geo         *KindyGeo          `json:"geo,omitempty"`
	Tags        []string           `json:"tags,omitempty"`
	Emoji       string             `json:"emoji,omitempty"`
}

type KindyAuthor struct {
	Name  string `json:"name,omitempty"`
	URL   string `json:"url,omitempty"`
	Photo string `json:"photo,omitempty"`
}

type KindySyndication struct {
	Type string `json:"type,omitempty"` // Free form field to be set by the user, can be used to display different type of icons
	URL  string `json:"url,omitempty"`
}

type KindyGeo struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// MFType returns the microformat h-type based on the type of Kindy
func (k Kindy) MFType() string {
	return "h-entry"
}

func (k Kindy) Thumbnail() string {
	if k.Type == KindyTypePhoto {
		filePath := string(k.Content)
		ext := filepath.Ext(filePath)
		thumb := fmt.Sprintf("%s_thumb%s", strings.TrimSuffix(filePath, ext), ext)

		// if ext is mp4, double check the file exists
		if ext == ".mp4" {
			f := filepath.Clean(filepath.Join(KindyContentPath, "data", k.Type.URL(), strings.TrimSuffix(filepath.Base(filePath), ext)+"_thumb"+ext))
			if _, err := os.Stat(f); err != nil {
				return ""
			}
		}

		return thumb
	}

	return ""
}

// HasContent returns true if the Kindy has content
// either as Markdown or as HTML
func (k Kindy) HasContent() bool {
	return k.Markdown != "" || k.Content != ""
}

// GetContent returns content or Markdown if it exists
func (k Kindy) GetContent() template.HTML {
	if k.Markdown != "" {
		return template.HTML(MarkdownToHTML(k.Markdown))
	}
	return k.Content
}

// ContentStripped strips all HTML with a strict policy
// but still returns a template.HTML so that properly escaped HTML entities still work
// It has an 'optional' args list, but we really only except 1 int which limits the length
func (k Kindy) ContentStripped(args ...int) template.HTML {
	p := bluemonday.StrictPolicy()
	content := p.Sanitize(string(k.GetContent()))
	content = strings.Join(strings.Fields(content), " ")
	if len(args) > 0 && len(content) > args[0] {
		content = content[:args[0]] + "&hellip;"
	}
	return template.HTML(content)
}

func (k Kindy) MustTitle() string {
	if k.Type == KindyTypeLike || k.Type == KindyTypeRepost {
		url := k.LikeOf
		if k.Type == KindyTypeRepost {
			url = k.RepostOf
		}
		return string(k.Summary) + " " + url
	}
	if k.Title != "" {
		return k.Title
	}
	if k.Summary != "" {
		return string(k.Summary)
	}
	if k.Type == KindyTypeNote || k.Type == KindyTypeReplies {
		// for Notes, we might as well use the content
		p := bluemonday.StrictPolicy()
		return p.Sanitize(string(k.GetContent()))
	}
	if k.Permalink != "" {
		return k.Permalink
	}

	return string(k.Type)
}

func (k Kindy) MustDescription() template.HTML {
	p := bluemonday.StrictPolicy()
	if k.Summary != "" {
		return template.HTML(p.Sanitize(string(k.Summary)))
	}
	if k.Title != "" {
		return template.HTML(p.Sanitize(string(k.Title)))
	}
	content := k.GetContent()
	if content != "" {
		return template.HTML(p.Sanitize(string(content)))
	}

	return template.HTML(k.MustTitle())
}

func (k Kindy) HasFlickrSyndication() bool {
	for _, s := range k.Syndication {
		if s.Type == "flickr" {
			return true
		}
	}
	return false
}

func (k Kindy) TimeAgo() string {
	return humanize.Time(k.PublishedAt)
}

func (k Kindy) IsVideo() bool {
	if k.Type != KindyTypePhoto {
		return false
	}
	return strings.HasSuffix(string(k.Content), ".mp4")
}

func (k Kindy) GetImage() string {
	if k.Type == KindyTypePhoto {
		return string(k.Content)
	}
	if k.Image != "" {
		return k.Image
	}
	return ""
}

func (kt KindyType) Emoji() string {
	emojis := map[KindyType]string{
		KindyTypePost:    "📝",
		KindyTypeNote:    "📜",
		KindyTypePhoto:   "📸",
		KindyTypeRepost:  "🔁",
		KindyTypeLike:    "⭐",
		KindyTypeReplies: "💬",
	}
	if v, ok := emojis[kt]; ok {
		return v
	}
	// default to post
	return emojis[KindyTypePost]
}

func (kt KindyType) URL() string {
	switch kt {
	case KindyTypeNote:
		return KindyURLNotes
	case KindyTypePhoto:
		return KindyURLPhotos
	case KindyTypePost:
		return KindyURLPosts
	case KindyTypeRepost:
		return KindyURLReposts
	case KindyTypeLike:
		return KindyURLLikes
	case KindyTypeReplies:
		return KindyURLReplies
	default:
		return ""
	}
}

// URLToKindyType finds the KindyType based on the URL path
func URLToKindyType(url string) KindyType {
	switch {
	case strings.HasPrefix(url, KindyURLNotes):
		return KindyTypeNote
	case strings.HasPrefix(url, KindyURLPhotos):
		return KindyTypePhoto
	case strings.HasPrefix(url, KindyURLPosts):
		return KindyTypePost
	case strings.HasPrefix(url, KindyURLReposts):
		return KindyTypeRepost
	case strings.HasPrefix(url, KindyURLLikes):
		return KindyTypeLike
	case strings.HasPrefix(url, KindyURLReplies):
		return KindyTypeReplies
	default:
		return KindyTypeInvalid
	}
}

func (kt KindyType) IsValid() bool {
	return kt == KindyTypeNote ||
		kt == KindyTypePhoto ||
		kt == KindyTypePost ||
		kt == KindyTypeRepost ||
		kt == KindyTypeLike ||
		kt == KindyTypeReplies
}

func (kt KindyType) IsTimelineType() bool {
	return kt == KindyTypeNote ||
		kt == KindyTypeReplies ||
		kt == KindyTypeRepost ||
		kt == KindyTypeLike
}

func MarkdownToHTML(md string) string {
	var buf bytes.Buffer
	if err := gm.Convert([]byte(md), &buf); err != nil {
		slog.Error("failed to convert markdown to html", "error", err)
	}

	result := ConvertYouTube(buf.String())
	return result
}

var (
	youtubeShortcodeRE = regexp.MustCompile(`(?i)\[\[youtube:(.*?)\]\]`)
	youtubeIDRE        = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
)

func ConvertYouTube(text string) string {
	const youtubeTemplate = `<img src="https://i.ytimg.com/vi/%s/sddefault.jpg" class="u-photo" hidden="hidden" alt="Video thumbnail"><a href="https://www.youtube.com/watch?v=%s">https://www.youtube.com/watch?v=%s</a><lite-youtube videoid="%s" class="m-auto"></lite-youtube>`

	return youtubeShortcodeRE.ReplaceAllStringFunc(text, func(match string) string {
		submatches := youtubeShortcodeRE.FindStringSubmatch(match)
		if len(submatches) < 2 {
			return match
		}

		videoID := strings.TrimSpace(submatches[1])
		if !youtubeIDRE.MatchString(videoID) {
			return match
		}

		safeVideoID := html.EscapeString(videoID)
		return fmt.Sprintf(youtubeTemplate, safeVideoID, safeVideoID, safeVideoID, safeVideoID)
	})
}
