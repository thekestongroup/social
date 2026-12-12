package media

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestSniffImageAndStripMetadata(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 12, 8))
	src.Set(0, 0, color.RGBA{R: 200, G: 100, B: 50, A: 255})

	var jbuf bytes.Buffer
	if err := jpeg.Encode(&jbuf, src, nil); err != nil {
		t.Fatal(err)
	}
	raw := jbuf.Bytes()
	// Inject a fake APP1 EXIF segment containing GPS marker text right after SOI.
	exifPayload := []byte("Exif\x00\x00II*\x00SECRET_GPS_COORD")
	app1 := make([]byte, 4+len(exifPayload))
	app1[0], app1[1] = 0xFF, 0xE1
	binary.BigEndian.PutUint16(app1[2:4], uint16(2+len(exifPayload)))
	copy(app1[4:], exifPayload)
	withExif := append([]byte{raw[0], raw[1]}, append(app1, raw[2:]...)...)

	clean, ct, w, h, err := StripImageMetadata(withExif)
	if err != nil {
		t.Fatalf("StripImageMetadata error: %v", err)
	}
	if ct != "image/jpeg" || w != 12 || h != 8 {
		t.Fatalf("got (%q, %dx%d), want (image/jpeg, 12x8)", ct, w, h)
	}
	if bytes.Contains(clean, []byte("SECRET_GPS_COORD")) {
		t.Fatal("EXIF metadata survived sanitization")
	}

	var pbuf bytes.Buffer
	if err := png.Encode(&pbuf, src); err != nil {
		t.Fatal(err)
	}
	_, pCT, pw, ph, err := StripImageMetadata(pbuf.Bytes())
	if err != nil || pCT != "image/png" || pw != 12 || ph != 8 {
		t.Fatalf("PNG sanitize = (%q, %dx%d, %v)", pCT, pw, ph, err)
	}

	if _, _, _, _, err := StripImageMetadata([]byte("<html><script>alert(1)</script></html>")); err == nil {
		t.Fatal("expected HTML spoof to be rejected")
	}
}

func TestSniffNonHTML(t *testing.T) {
	if SniffNonHTML([]byte("  <!DOCTYPE html><html>")) {
		t.Error("expected HTML to fail")
	}
	if SniffNonHTML([]byte("<svg xmlns='http://www.w3.org/2000/svg'>")) {
		t.Error("expected SVG to fail")
	}
	if !SniffNonHTML([]byte{0x00, 0x00, 0x00, 0x20, 'f', 't', 'y', 'p'}) {
		t.Error("expected MP4 header to pass")
	}
}
