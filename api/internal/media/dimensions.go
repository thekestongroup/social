package media

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/gif"  // register
	_ "image/jpeg" // register
	_ "image/png"  // register

	_ "golang.org/x/image/webp" // register
)

// HeadSize: how much of the start of a picture Dimensions needs (enough for
// the headers, and a big camera EXIF block, of nearly every file).
const HeadSize = 512 << 10

// Dimensions: a picture's width and height as it's shown (a photo a phone
// took sideways and marked as such is taller than wide), from the start of
// the file. 0, 0 if it can't tell.
func Dimensions(head []byte) (int, int) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(head))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0
	}
	if o := jpegOrientation(head); o >= 5 && o <= 8 {
		return cfg.Height, cfg.Width
	}
	return cfg.Width, cfg.Height
}

// jpegOrientation: the EXIF orientation (1–8) of a JPEG, 0 if none.
func jpegOrientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 0
	}
	for i := 2; i+4 <= len(b); {
		if b[i] != 0xFF {
			return 0
		}
		marker := b[i+1]
		if marker == 0xDA || marker == 0xD9 { // image data: no more headers
			return 0
		}
		n := int(binary.BigEndian.Uint16(b[i+2:]))
		seg := i + 4
		end := i + 2 + n
		if n < 2 || end > len(b) {
			return 0
		}
		if marker == 0xE1 && end-seg >= 14 && string(b[seg:seg+6]) == "Exif\x00\x00" {
			return tiffOrientation(b[seg+6 : end])
		}
		i = end
	}
	return 0
}

func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 0
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 0
	}
	ifd := int(bo.Uint32(t[4:]))
	if ifd+2 > len(t) {
		return 0
	}
	count := int(bo.Uint16(t[ifd:]))
	for k := 0; k < count; k++ {
		e := ifd + 2 + k*12
		if e+12 > len(t) {
			return 0
		}
		if bo.Uint16(t[e:]) == 0x0112 {
			return int(bo.Uint16(t[e+8:]))
		}
	}
	return 0
}
