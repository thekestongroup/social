package media

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"github.com/gen2brain/webp"
)

func TestSnapWidth(t *testing.T) {
	for in, want := range map[int]int{1: 320, 320: 320, 321: 640, 1000: 1280, 9999: 2560} {
		if got := SnapWidth(in); got != want {
			t.Errorf("SnapWidth(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestResize(t *testing.T) {
	// 800×400, left half red, right half blue.
	src := image.NewRGBA(image.Rect(0, 0, 800, 400))
	for y := range 400 {
		for x := range 800 {
			c := color.RGBA{255, 0, 0, 255}
			if x >= 400 {
				c = color.RGBA{0, 0, 255, 255}
			}
			src.Set(x, y, c)
		}
	}
	var j bytes.Buffer
	_ = jpeg.Encode(&j, src, &jpeg.Options{Quality: 95})

	out, err := Resize(j.Bytes(), 320)
	if err != nil {
		t.Fatal(err)
	}
	img, err := webp.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 320 || b.Dy() != 160 {
		t.Fatalf("size %v", b)
	}

	// Never bigger than it is.
	out, _ = Resize(j.Bytes(), 2560)
	img, _ = webp.Decode(bytes.NewReader(out))
	if b := img.Bounds(); b.Dx() != 800 {
		t.Fatalf("enlarged: %v", b)
	}

	// Marked as taken sideways (6: turn clockwise): shown 400×800, red at the top.
	tiff := []byte("MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	app1 := append([]byte("Exif\x00\x00"), tiff...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(app1)+2))
	rotated := append(append(append([]byte{0xFF, 0xD8}, seg...), app1...), j.Bytes()[2:]...)
	out, err = Resize(rotated, 320)
	if err != nil {
		t.Fatal(err)
	}
	img, _ = webp.Decode(bytes.NewReader(out))
	if b := img.Bounds(); b.Dx() != 320 || b.Dy() != 640 {
		t.Fatalf("rotated size %v", b)
	}
	if r, _, bl, _ := img.At(160, 80).RGBA(); r < 0xC000 || bl > 0x4000 {
		t.Errorf("top should be red, got r=%x b=%x", r, bl)
	}
	if r, _, bl, _ := img.At(160, 560).RGBA(); bl < 0xC000 || r > 0x4000 {
		t.Errorf("bottom should be blue, got r=%x b=%x", r, bl)
	}
}
