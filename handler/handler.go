package handler

import (
	"html/template"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	local "github.com/gerbenjacobs/gerben.dev"
	"github.com/gerbenjacobs/gerben.dev/internal"
	"github.com/mmcdole/gofeed"
)

const (
	codeSourcePath = "https://github.com/gerbenjacobs/gerben.dev/blob/main/"
)

var Env string

// layoutFiles are all the files required to create the site w.r.t. template/define
var layoutFiles = []string{
	"static/views/baseLayout.html",
	"static/views/partials/navbar.html",
	"static/views/partials/aside-hcard.html",
}

// Handler is your dependency container
type Handler struct {
	mux http.Handler
	Dependencies
}

// Dependencies contains all the dependencies your application and its services require
type Dependencies struct {
	SecretKey string
	S3Client  *s3.Client
}

// New creates a new handler given a set of dependencies
func New(env string, dependencies Dependencies) *Handler {
	Env = env
	h := &Handler{
		Dependencies: dependencies,
	}

	r := http.NewServeMux()

	// static
	r.Handle("GET /dist/", http.StripPrefix("/dist/", http.FileServer(http.Dir("static/dist"))))
	r.Handle("GET /images/", http.StripPrefix("/images/", http.FileServer(http.Dir("static/images"))))
	r.Handle("GET /css/", http.StripPrefix("/css/", http.FileServer(http.Dir("static/css"))))
	r.Handle("GET /js/", http.StripPrefix("/js/", http.FileServer(http.Dir("static/js"))))
	r.Handle("GET /robots.txt", http.HandlerFunc(singlePage("static/robots.txt", "", "")))
	r.Handle("GET /humans.txt", http.HandlerFunc(singlePage("static/humans.txt", "", "")))
	// r.HandleFunc("GET /.well-known/atproto-did", singlePage("static/did")) // disabled for now
	r.HandleFunc("GET /.well-known/about.md", singlePage("static/socialspec/about.md", "text/markdown", "*"))
	r.HandleFunc("GET /.well-known/contact.vcf", singlePage("static/socialspec/contact.vcf", "text/directory", "*"))

	// Pages
	r.Handle("GET /{$}", http.HandlerFunc(h.indexPage))
	r.Handle("GET /changelog", http.HandlerFunc(h.singlePageLayout("static/views/changelog.html", internal.Metadata{
		Env: Env, Permalink: "/changelog", Title: "Changelog",
		Description: "This page explains all the (structural) changes that happened to this site.",
	},
	)))
	r.Handle("GET /collection", http.HandlerFunc(h.singlePageLayout("static/views/collection.html", internal.Metadata{
		Env: Env, Permalink: "/collection", Title: "My Collection", Image: "/kd/photos/PXL_20240911_124800628.jpg",
		Description: "Sometimes when my kids and I play, I collect things, achievements, and other stuff. This page lists them.",
	})))
	r.Handle("GET /projects", http.HandlerFunc(h.singlePageLayout("static/views/projects.html", internal.Metadata{
		Env: Env, Permalink: "/projects", Title: "My projects", Image: "/kd/photos/PXL_20240924_105523447.jpg",
		Description: "These are some of the projects, tools and libraries I have worked on.",
	})))
	r.Handle("GET /now", http.HandlerFunc(tempRedirect("/posts/now-autumn-2026")))

	r.Handle("GET /sitemap", http.HandlerFunc(h.sitemap))
	r.Handle("GET /sitemap.xml", http.HandlerFunc(h.sitemapXML))
	r.Handle("GET /tags/{tag}", http.HandlerFunc(h.tags))
	r.Handle("GET /listening", http.HandlerFunc(h.listening))
	r.Handle("GET /timeline", http.HandlerFunc(h.timeline))
	r.Handle("GET /previously", http.HandlerFunc(h.previously))
	r.Handle("GET /poems", http.HandlerFunc(h.poems))
	r.Handle("GET /guestbook", http.HandlerFunc(h.singlePageLayout("static/views/guestbook.html", internal.Metadata{
		Env: Env, Permalink: "/guestbook", Title: "Guestbook", Image: "/kd/photos/media/posts/201708/20589962_1910033659266805_279438930284118016_n_17883782809073455.jpg",
		Description: "Feel free to leave a message in my guestbook!",
	})))

	// XML/RSS feeds
	r.Handle("GET /timeline.xml", http.HandlerFunc(h.timelineXML))
	r.Handle("GET /feed.xml", http.HandlerFunc(h.postsXML))
	r.Handle("GET /photos.xml", http.HandlerFunc(h.photosXML))

	// Kindy endpoints
	r.Handle("GET /notes/{file}", http.HandlerFunc(Kindy))
	r.Handle("GET /posts/{file}", http.HandlerFunc(Kindy))
	r.Handle("GET /likes/{file}", http.HandlerFunc(Kindy))
	r.Handle("GET /reposts/{file}", http.HandlerFunc(Kindy))
	r.Handle("GET /replies/{file}", http.HandlerFunc(Kindy))
	r.Handle("GET /photos/{file}", http.HandlerFunc(Kindy))
	r.Handle("POST /kindy/update", http.HandlerFunc(KindyUpdate))
	// r.Handle("GET /kd/", http.StripPrefix("/kd/", http.FileServer(http.Dir("content/kindy/data"))))
	r.HandleFunc("GET /kd/", func(w http.ResponseWriter, r *http.Request) {
		url := "https://images.gerben.dev/" + strings.TrimPrefix(r.RequestURI, "/kd/")
		http.Redirect(w, r, url, http.StatusFound)
	})
	r.Handle("/kindy", internal.BasicAuth(kindyEditor, h.SecretKey))

	r.Handle("GET /posts/{$}", http.HandlerFunc(h.posts))
	r.Handle("GET /photos/featured", http.HandlerFunc(h.photos(true)))
	r.Handle("GET /photos/{$}", http.HandlerFunc(h.photos(false)))
	r.HandleFunc("GET /notes/{$}", redirect("/timeline"))
	r.HandleFunc("GET /likes/{$}", redirect("/timeline"))
	r.HandleFunc("GET /reposts/{$}", redirect("/timeline"))
	r.HandleFunc("GET /tags/{$}", redirect("/timeline"))

	// API endpoints
	r.Handle("POST /api/opengraph", http.HandlerFunc(h.apiOpenGraph))
	r.Handle("POST /api/nextprevious", http.HandlerFunc(h.apiNextPrevious))
	r.Handle("POST /api/thumbsup", http.HandlerFunc(h.apiThumbsUp))
	r.Handle("GET /api/thumbsup/count", http.HandlerFunc(h.apiThumbsUpCount))
	r.Handle("GET /api/habbo/{hotel}/{route...}", ratelimiter(http.HandlerFunc(h.apiHabbo)))

	h.mux = blockOldBrowsers(internal.LogWriter(r))
	return h
}

// ServeHTTP makes sure Handler implements the http.Handler interface
// this keeps the underlying mux private
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

var rl = internal.NewRateLimiter(60, 1*time.Second)

func ratelimiter(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-rl.C
		next.ServeHTTP(w, r)
	})
}

func redirect(url string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, url, http.StatusFound)
	}
}

func tempRedirect(url string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, url, http.StatusTemporaryRedirect)
	}
}

func singlePage(fileName string, contentType string, cors string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		if contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}

		if cors != "" {
			w.Header().Set("Access-Control-Allow-Origin", cors)
		}

		http.ServeFile(w, r, fileName)
	}
}

var blockedUARe = regexp.MustCompile(`(?m)(Firefox|Chrome)/((1)([0-4])[0-9]|[0-9][0-9])\.`)

func blockOldBrowsers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua := r.UserAgent()
		// allow IndieAuth, tools with Feed in their UA.
		if internal.GetIP(r) != "173.230.155.197" &&
			!strings.Contains(strings.ToLower(ua), "feed") &&
			!strings.Contains(strings.ToLower(ua), "webmention.io") &&
			!strings.Contains(strings.ToLower(ua), "lighthouse") &&
			blockedUARe.MatchString(ua) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("AI blocked. If you're not AI, please contact us."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) singlePageLayout(fileName string, metadata internal.Metadata) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		t := template.Must(template.ParseFiles(append(layoutFiles, fileName)...))

		metadata.SourceLink = codeSourcePath + fileName

		type pageData struct {
			Metadata internal.Metadata
		}
		if err := t.Execute(w, pageData{metadata}); err != nil {
			http.Error(w, "failed to execute template:"+err.Error(), http.StatusInternalServerError)
		}
	}
}

func (h *Handler) tags(w http.ResponseWriter, r *http.Request) {
	t := template.Must(template.ParseFiles(append(layoutFiles, "static/views/tags.html", "static/views/partials/timeline-paginated.gohtml")...))

	// find all Kindy content with the tag
	tag := strings.ToLower(r.PathValue("tag"))
	tagInfo := internal.GetTag(tag)
	var paths []string
	for _, entry := range tagInfo.Entries {
		paths = append(paths, entry.KindyPath)
	}

	entries, err := internal.GetKindyPaths(paths)
	if err != nil {
		slog.Error("failed to load kindy entries", "error", err)
	}

	// get all tags
	allTags := internal.GetAllTags()

	type pageData struct {
		Metadata internal.Metadata
		Tag      string
		Entries  []local.Kindy
		AllTags  map[string]internal.TagInfo
		NewSince string
	}
	data := pageData{
		Metadata: internal.Metadata{
			Env:         Env,
			Title:       tag + " | Tags",
			Description: "All content on gerben.dev for the term: #" + tag,
			Permalink:   "/tags/" + tag,
		},
		Tag:      tag,
		Entries:  entries,
		AllTags:  allTags,
		NewSince: "",
	}
	if err := t.Execute(w, data); err != nil {
		http.Error(w, "failed to execute template:"+err.Error(), http.StatusInternalServerError)
	}
}

func (h *Handler) listening(w http.ResponseWriter, r *http.Request) {
	pageFile := "static/views/listening.html"
	t := template.Must(template.ParseFiles(append(layoutFiles, pageFile)...))

	feed, err := internal.GetListeningData(true)
	if err != nil {
		http.Error(w, "failed to get listening data: "+err.Error(), http.StatusInternalServerError)
		return
	}
	type pageData struct {
		Metadata internal.Metadata
		Feed     *gofeed.Feed
	}
	data := pageData{
		Metadata: internal.Metadata{
			Env:         Env,
			Title:       "Listening",
			Description: "This page lists what I'm currently listening to.",
			Permalink:   "/listening",
			SourceLink:  codeSourcePath + pageFile,
		},
		Feed: feed,
	}
	if feed != nil && len(feed.Items) > 0 && feed.Items[0].Image != nil {
		data.Metadata.Image = feed.Items[0].Image.URL
	}
	if err := t.Execute(w, data); err != nil {
		http.Error(w, "failed to execute template:"+err.Error(), http.StatusInternalServerError)
	}
}
