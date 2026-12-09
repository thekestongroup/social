package media

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestDimensions(t *testing.T) {
	var p bytes.Buffer
	_ = png.Encode(&p, image.NewRGBA(image.Rect(0, 0, 30, 20)))
	if w, h := Dimensions(p.Bytes()); w != 30 || h != 20 {
		t.Errorf("png: %d×%d", w, h)
	}
	var j bytes.Buffer
	_ = jpeg.Encode(&j, image.NewRGBA(image.Rect(0, 0, 40, 10)), nil)
	if w, h := Dimensions(j.Bytes()); w != 40 || h != 10 {
		t.Errorf("jpeg: %d×%d", w, h)
	}
	// The same JPEG, marked as taken sideways (orientation 6).
	tiff := []byte("MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	app1 := append([]byte("Exif\x00\x00"), tiff...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(app1)+2))
	rotated := append(append(append([]byte{0xFF, 0xD8}, seg...), app1...), j.Bytes()[2:]...)
	if w, h := Dimensions(rotated); w != 10 || h != 40 {
		t.Errorf("rotated jpeg: %d×%d", w, h)
	}
	if w, h := Dimensions([]byte("nope")); w != 0 || h != 0 {
		t.Errorf("junk: %d×%d", w, h)
	}
}
