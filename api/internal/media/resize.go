package media

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"io"

	"github.com/gen2brain/webp"
	xdraw "golang.org/x/image/draw"
)

// Pictures are kept as they were uploaded, and shown at the size they're
// needed, the way Discord does: a smaller copy is made, as WebP, the first
// time a width is asked for, then kept. Widths are rounded up to one of
// these, so there are only a few copies of each picture.
var Widths = []int{320, 640, 1280, 1920, 2560}

// SnapWidth: the width a copy is made at for a request for w pixels.
func SnapWidth(w int) int {
	for _, s := range Widths {
		if w <= s {
			return s
		}
	}
	return Widths[len(Widths)-1]
}

// MaxPixels: bigger pictures aren't resized (it would take too much
// memory); the original is shown instead.
const MaxPixels = 64 << 20

var ErrTooBig = errors.New("media: picture too big to resize")

// Resize: the picture in b, turned the way it's shown (EXIF orientation),
// width at most w, as WebP. Never made bigger than it is.
func Resize(b []byte, w int) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > MaxPixels {
		return nil, ErrTooBig
	}
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	o := jpegOrientation(b)
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	// The size as shown, then the copy's size in the file's own turn.
	dw, dh := sw, sh
	if o >= 5 && o <= 8 {
		dw, dh = sh, sw
	}
	tw := min(w, dw)
	th := max(1, (dh*tw+dw/2)/dw)
	cw, ch := tw, th
	if o >= 5 && o <= 8 {
		cw, ch = th, tw
	}
	scaled := image.NewNRGBA(image.Rect(0, 0, cw, ch))
	xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), src, src.Bounds(), draw.Src, nil)
	out := orient(scaled, o)
	var buf bytes.Buffer
	if err := webp.Encode(&buf, out, webp.Options{Quality: 80, Method: 4}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// orient turns img the way EXIF orientation o (1–8) says it's shown.
func orient(img *image.NRGBA, o int) *image.NRGBA {
	if o < 2 || o > 8 {
		return img
	}
	sw, sh := img.Bounds().Dx(), img.Bounds().Dy()
	ow, oh := sw, sh
	if o >= 5 {
		ow, oh = sh, sw
	}
	out := image.NewNRGBA(image.Rect(0, 0, ow, oh))
	for y := range oh {
		for x := range ow {
			var sx, sy int
			switch o {
			case 2:
				sx, sy = sw-1-x, y
			case 3:
				sx, sy = sw-1-x, sh-1-y
			case 4:
				sx, sy = x, sh-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, sh-1-x
			case 7:
				sx, sy = sw-1-y, sh-1-x
			case 8:
				sx, sy = sw-1-y, x
			}
			si := img.PixOffset(sx, sy)
			di := out.PixOffset(x, y)
			copy(out.Pix[di:di+4], img.Pix[si:si+4])
		}
	}
	return out
}

// ReadAllMax reads r, or fails past max bytes.
func ReadAllMax(r io.Reader, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, ErrTooBig
	}
	return b, nil
}
