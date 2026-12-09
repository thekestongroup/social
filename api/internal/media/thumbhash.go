package media

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/draw"
	"math"

	xdraw "golang.org/x/image/draw"
)

// Placeholder: a ThumbHash of the picture in b (https://evanw.github.io/thumbhash/),
// base64: about 25 bytes from which the app draws a very blurry version of
// it while the picture loads (Keston UI's Picture). Turned the way it's
// shown (EXIF orientation).
func Placeholder(b []byte) (string, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > MaxPixels {
		return "", ErrTooBig
	}
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	// At most 100 × 100 (ThumbHash's limit; plenty for something this blurry).
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	scale := math.Min(1, 100/math.Max(float64(sw), float64(sh)))
	tw, th := max(1, int(math.Round(float64(sw)*scale))), max(1, int(math.Round(float64(sh)*scale)))
	small := image.NewNRGBA(image.Rect(0, 0, tw, th))
	xdraw.ApproxBiLinear.Scale(small, small.Bounds(), src, src.Bounds(), draw.Src, nil)
	small = orient(small, jpegOrientation(b))
	return base64.StdEncoding.EncodeToString(thumbHash(small)), nil
}

// thumbHash: Evan Wallace's ThumbHash encoder (MIT), for a picture of at
// most 100 × 100.
func thumbHash(img *image.NRGBA) []byte {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	px := img.Pix
	stride := img.Stride
	at := func(x, y int) []uint8 { i := y*stride + x*4; return px[i : i+4] }

	var avgR, avgG, avgB, avgA float64
	for y := range h {
		for x := range w {
			p := at(x, y)
			alpha := float64(p[3]) / 255
			avgR += alpha / 255 * float64(p[0])
			avgG += alpha / 255 * float64(p[1])
			avgB += alpha / 255 * float64(p[2])
			avgA += alpha
		}
	}
	if avgA > 0 {
		avgR /= avgA
		avgG /= avgA
		avgB /= avgA
	}
	hasAlpha := avgA < float64(w*h)
	lLimit := 7.0
	if hasAlpha {
		lLimit = 5
	}
	mx := float64(max(w, h))
	lx := max(1, int(round(lLimit*float64(w)/mx)))
	ly := max(1, int(round(lLimit*float64(h)/mx)))

	n := w * h
	l, p, q, a := make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
	for y := range h {
		for x := range w {
			i := x + y*w
			c := at(x, y)
			alpha := float64(c[3]) / 255
			r := avgR*(1-alpha) + alpha/255*float64(c[0])
			g := avgG*(1-alpha) + alpha/255*float64(c[1])
			b := avgB*(1-alpha) + alpha/255*float64(c[2])
			l[i] = (r + g + b) / 3
			p[i] = (r+g)/2 - b
			q[i] = r - g
			a[i] = alpha
		}
	}

	encode := func(ch []float64, nx, ny int) (dc float64, ac []float64, scale float64) {
		fx := make([]float64, w)
		for cy := 0; cy < ny; cy++ {
			for cx := 0; cx*ny < nx*(ny-cy); cx++ {
				f := 0.0
				for x := range w {
					fx[x] = math.Cos(math.Pi / float64(w) * float64(cx) * (float64(x) + 0.5))
				}
				for y := range h {
					fy := math.Cos(math.Pi / float64(h) * float64(cy) * (float64(y) + 0.5))
					for x := range w {
						f += ch[x+y*w] * fx[x] * fy
					}
				}
				f /= float64(w * h)
				if cx > 0 || cy > 0 {
					ac = append(ac, f)
					scale = math.Max(scale, math.Abs(f))
				} else {
					dc = f
				}
			}
		}
		if scale > 0 {
			for i := range ac {
				ac[i] = 0.5 + 0.5/scale*ac[i]
			}
		}
		return dc, ac, scale
	}

	lDc, lAc, lScale := encode(l, max(3, lx), max(3, ly))
	pDc, pAc, pScale := encode(p, 3, 3)
	qDc, qAc, qScale := encode(q, 3, 3)
	var aDc, aScale float64
	var aAc []float64
	if hasAlpha {
		aDc, aAc, aScale = encode(a, 5, 5)
	}

	isLandscape := w > h
	header24 := int(round(63*lDc)) | int(round(31.5+31.5*pDc))<<6 | int(round(31.5+31.5*qDc))<<12 | int(round(31*lScale))<<18
	if hasAlpha {
		header24 |= 1 << 23
	}
	header16 := int(round(63*pScale))<<3 | int(round(63*qScale))<<9
	if isLandscape {
		header16 |= ly | 1<<15
	} else {
		header16 |= lx
	}
	hash := []byte{byte(header24), byte(header24 >> 8), byte(header24 >> 16), byte(header16), byte(header16 >> 8)}
	acStart := 5
	if hasAlpha {
		hash = append(hash, byte(int(round(15*aDc))|int(round(15*aScale))<<4))
		acStart = 6
	}
	channels := [][]float64{lAc, pAc, qAc}
	if hasAlpha {
		channels = append(channels, aAc)
	}
	index := 0
	for _, ac := range channels {
		for _, f := range ac {
			i := acStart + index>>1
			for len(hash) <= i {
				hash = append(hash, 0)
			}
			hash[i] |= byte(int(round(15*f)) << ((index & 1) << 2))
			index++
		}
	}
	return hash
}

// round: JavaScript's Math.round (halves up), as the reference does.
func round(x float64) float64 { return math.Floor(x + 0.5) }
