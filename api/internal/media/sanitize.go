package media

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"strings"

	_ "golang.org/x/image/webp"
)

var ErrUnsupportedMedia = errors.New("media: unsupported file type")

// SniffImage inspects leading magic bytes and returns the real image MIME type
// if it is JPEG, PNG, GIF, or WebP.
func SniffImage(data []byte) (string, bool) {
	if len(data) < 4 {
		return "", false
	}
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return "image/jpeg", true
	}
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}) {
		return "image/png", true
	}
	if len(data) >= 6 && (bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a"))) {
		return "image/gif", true
	}
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		return "image/webp", true
	}
	switch http.DetectContentType(data) {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		ct := http.DetectContentType(data)
		return ct, true
	}
	return "", false
}

// StripImageMetadata verifies real image headers via magic bytes, applies EXIF
// orientation for JPEG, and re-encodes JPEG/PNG images to strip EXIF/GPS/XMP
// metadata. GIF and WebP files are config-validated and returned untouched so
// animation frames are preserved.
func StripImageMetadata(data []byte) (out []byte, ct string, width, height int, err error) {
	ct, ok := SniffImage(data)
	if !ok {
		return nil, "", 0, 0, ErrUnsupportedMedia
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", 0, 0, ErrUnsupportedMedia
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > MaxPixels {
		return nil, "", 0, 0, ErrTooBig
	}
	if ct == "image/gif" || ct == "image/webp" {
		return data, ct, cfg.Width, cfg.Height, nil
	}

	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", 0, 0, ErrUnsupportedMedia
	}
	var img image.Image = src
	if ct == "image/jpeg" {
		if o := jpegOrientation(data); o >= 2 && o <= 8 {
			b := src.Bounds()
			nrgba := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
			draw.Draw(nrgba, nrgba.Bounds(), src, b.Min, draw.Src)
			img = orient(nrgba, o)
		}
	}
	var buf bytes.Buffer
	switch ct {
	case "image/jpeg":
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
			return nil, "", 0, 0, err
		}
	case "image/png":
		if err := png.Encode(&buf, img); err != nil {
			return nil, "", 0, 0, err
		}
	}
	b := img.Bounds()
	return buf.Bytes(), ct, b.Dx(), b.Dy(), nil
}

// SniffNonHTML returns false if leading bytes look like HTML, SVG, or XML
// masquerading as another media type.
func SniffNonHTML(head []byte) bool {
	s := strings.ToLower(strings.TrimSpace(string(head)))
	if len(s) == 0 {
		return false
	}
	for _, prefix := range []string{"<!doctype", "<html", "<svg", "<?xml", "<script", "<head", "<body"} {
		if strings.HasPrefix(s, prefix) {
			return false
		}
	}
	return true
}
