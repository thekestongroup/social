package media

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestPlaceholder(t *testing.T) {
	// Red on the left, blue on the right, 300 × 150.
	img := image.NewNRGBA(image.Rect(0, 0, 300, 150))
	for y := range 150 {
		for x := range 300 {
			c := color.NRGBA{255, 0, 0, 255}
			if x >= 150 {
				c = color.NRGBA{0, 0, 255, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	s, err := Placeholder(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) < 5 || len(b) > 40 {
		t.Fatalf("len %d", len(b))
	}
	// Landscape, no alpha.
	if b[4]&0x80 == 0 || b[2]&0x80 != 0 {
		t.Fatalf("header %v", b[:5])
	}
	t.Log(s)
}
