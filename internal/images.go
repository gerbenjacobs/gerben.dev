package internal

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	local "github.com/gerbenjacobs/gerben.dev"
	"github.com/gerbenjacobs/resize"
)

const (
	MaxImageWidth  = 1280
	MaxThumbWidth  = 300
	ThumbExtension = "_thumb"
)

func HandleR2File(client *s3.Client, bucketName string, file multipart.File, header *multipart.FileHeader, prefix string) (string, error) {
	fileName := fmt.Sprintf("%s/%d/%s", prefix, time.Now().Year(), header.Filename)

	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	img, fileType, err := image.Decode(file)
	if err != nil {
		return "", fmt.Errorf("decode image: %w", err)
	}

	// Resize image if it's wider than MaxImageWidth.
	if img.Bounds().Dx() > MaxImageWidth {
		img = resize.Resize(MaxImageWidth, 0, img, resize.Lanczos3)
	}

	var buf bytes.Buffer
	if err := encodeImage(&buf, img, fileType); err != nil {
		return "", fmt.Errorf("encode image: %w", err)
	}

	origReader := bytes.NewReader(buf.Bytes())
	input := &s3.PutObjectInput{
		Bucket:        aws.String(bucketName),
		Key:           aws.String(fileName),
		Body:          origReader,
		ContentLength: aws.Int64(int64(buf.Len())),
		ContentType:   aws.String(contentType),
	}

	// 1. Put original (or resized) image using a seekable reader.
	_, err = client.PutObject(context.TODO(), input)
	if err != nil {
		return "", fmt.Errorf("put object: %w", err)
	}

	// 2. Create thumbnail from img and upload via a seekable reader.
	fpThumb := fileWithoutExtension(fileName) + ThumbExtension + filepath.Ext(fileName)
	var bufThumb bytes.Buffer
	thumbImg := resize.Resize(MaxThumbWidth, 0, img, resize.Lanczos3)
	if err := encodeImage(&bufThumb, thumbImg, fileType); err != nil {
		return "", fmt.Errorf("encode thumbnail: %w", err)
	}

	thumbInput := &s3.PutObjectInput{
		Bucket:        aws.String(bucketName),
		Key:           aws.String(fpThumb),
		Body:          bytes.NewReader(bufThumb.Bytes()),
		ContentLength: aws.Int64(int64(bufThumb.Len())),
		ContentType:   aws.String(contentType),
	}
	_, err = client.PutObject(context.TODO(), thumbInput)
	if err != nil {
		return "", fmt.Errorf("put thumbnail object: %w", err)
	}

	return fileName, nil
}

func HandleUploadedFile(file multipart.File, header *multipart.FileHeader) (*os.File, error) {
	img, fileType, err := image.Decode(file)
	if err != nil {
		return nil, err
	}

	// resize image if it's too large
	if img.Bounds().Dx() > MaxImageWidth {
		img = resize.Resize(MaxImageWidth, 0, img, resize.Lanczos3)
	}

	// create folder if not exists
	yearFolder := local.KindyContentPath + "data/photos/" + fmt.Sprintf("%d/", time.Now().Year())
	err = os.MkdirAll(yearFolder, os.ModePerm)
	if err != nil {
		return nil, err
	}
	dst, err := os.Create(yearFolder + header.Filename)
	if err != nil {
		return nil, err
	}
	defer dst.Close()

	if err := encodeImage(dst, img, fileType); err != nil {
		return nil, err
	}

	// create thumbnail
	if err := createThumbnail(dst.Name(), img, fileType); err != nil {
		return nil, err
	}

	return dst, nil
}

func createThumbnail(fp string, img image.Image, fileType string) error {
	fpThumb := fileWithoutExtension(fp) + ThumbExtension + filepath.Ext(fp)
	dst, err := os.Create(fpThumb)
	if err != nil {
		return err
	}
	defer dst.Close()

	img = resize.Resize(MaxThumbWidth, 0, img, resize.Lanczos3)

	return encodeImage(dst, img, fileType)
}

func encodeImage(file io.Writer, img image.Image, fileType string) error {
	switch fileType {
	case "jpg", "jpeg", "webp":
		return jpeg.Encode(file, img, &jpeg.Options{Quality: 85})
	case "png":
		return png.Encode(file, img)
	default:
		return fmt.Errorf("unsupported file type %q", fileType)
	}
}

func fileWithoutExtension(filePath string) string {
	return strings.TrimSuffix(filePath, filepath.Ext(filePath))
}
