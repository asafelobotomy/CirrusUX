// Package thumb makes small pictures of big ones. The agent does this, not
// the root helper: the pictures are other people's files. Only what Go
// itself can read is handled (JPEG, PNG and GIF).
package thumb

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	_ "image/gif" // the first picture of one
	"image/jpeg"
	"image/png"
)

const (
	// Side is a thumbnail's longest side.
	Side = 360
	// MaxFile is the largest file that is opened.
	MaxFile = 64 << 20
	// A picture's size is known before it is unpacked. Most cameras' files
	// take 1.5 to 3 bytes a pixel, the others 8 or more.
	maxPlain  = 110_000_000
	maxOthers = 25_000_000
)

var errTooBig = errors.New("that picture is too big for a thumbnail")

// Make returns a JPEG, or a PNG if the picture is see-through.
func Make(raw []byte) ([]byte, error) {
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("that isn't a picture a thumbnail can be made of")
	}
	turn, limit := 1, maxOthers
	if kind == "jpeg" {
		var plain bool
		if turn, plain = scanJPEG(raw); plain {
			limit = maxPlain
		}
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > limit/cfg.Height {
		return nil, errTooBig
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("that picture is damaged")
	}
	small := shrink(img, turn)
	var out bytes.Buffer
	if small.Opaque() {
		err = jpeg.Encode(&out, small, &jpeg.Options{Quality: 80})
	} else {
		err = png.Encode(&out, small)
	}
	return out.Bytes(), err
}

// shrink scales a picture down to Side and turns it the right way up. Each
// new pixel is the average of up to 16 spread over the ones it stands for,
// which looks right and doesn't read all of a big photo again.
func shrink(img image.Image, turn int) *image.RGBA {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if turn >= 5 {
		w, h = h, w // as it is seen
	}
	tw, th := w, h
	if long := max(w, h); long > Side {
		tw, th = max(1, w*Side/long), max(1, h*Side/long)
	}
	out := image.NewRGBA(image.Rect(0, 0, tw, th))
	nx, ny := min(4, (w+tw-1)/tw), min(4, (h+th-1)/th)
	for y := range th {
		for x := range tw {
			var r, g, bl, a uint32
			for j := range ny {
				for i := range nx {
					sx := (x*nx*2 + i*2 + 1) * w / (tw * nx * 2)
					sy := (y*ny*2 + j*2 + 1) * h / (th * ny * 2)
					px, py := unturn(turn, sx, sy, b.Dx(), b.Dy())
					cr, cg, cb, ca := img.At(b.Min.X+px, b.Min.Y+py).RGBA()
					r, g, bl, a = r+cr, g+cg, bl+cb, a+ca
				}
			}
			n := uint32(nx*ny) * 257
			out.SetRGBA(x, y, color.RGBA{uint8(r / n), uint8(g / n), uint8(bl / n), uint8(a / n)})
		}
	}
	return out
}

// unturn finds the stored pixel for one as it is seen. turn is the EXIF
// orientation: how the camera was held. w and h are the stored size.
func unturn(turn, x, y, w, h int) (int, int) {
	switch turn {
	case 2:
		return w - 1 - x, y
	case 3:
		return w - 1 - x, h - 1 - y
	case 4:
		return x, h - 1 - y
	case 5:
		return y, x
	case 6:
		return y, h - 1 - x
	case 7:
		return w - 1 - y, h - 1 - x
	case 8:
		return w - 1 - y, x
	}
	return x, y
}

// scanJPEG reads a JPEG's headers for its orientation (1 if it has none),
// and whether it is a plain one, which takes little memory to open.
func scanJPEG(raw []byte) (turn int, plain bool) {
	turn = 1
	for at := 2; at+4 <= len(raw) && raw[at] == 0xff; {
		mark := raw[at+1]
		if mark == 0xff { // padding
			at++
			continue
		}
		n := int(binary.BigEndian.Uint16(raw[at+2:]))
		if n < 2 || at+2+n > len(raw) {
			break
		}
		part := raw[at+4 : at+2+n]
		switch {
		case mark == 0xe1 && bytes.HasPrefix(part, []byte("Exif\x00\x00")):
			turn = orientation(part[6:])
		case mark == 0xc0 || mark == 0xc1:
			return turn, true
		case mark == 0xc2 || mark == 0xda:
			return turn, false
		}
		at += 2 + n
	}
	return turn, false
}

func orientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var o binary.ByteOrder = binary.BigEndian
	if tiff[0] == 'I' {
		o = binary.LittleEndian
	}
	at := int64(o.Uint32(tiff[4:]))
	if at+2 > int64(len(tiff)) {
		return 1
	}
	n := int64(o.Uint16(tiff[at:]))
	for i := range n {
		e := at + 2 + i*12
		if e+12 > int64(len(tiff)) {
			break
		}
		if o.Uint16(tiff[e:]) == 0x0112 {
			if v := int(o.Uint16(tiff[e+8:])); v >= 1 && v <= 8 {
				return v
			}
			break
		}
	}
	return 1
}
