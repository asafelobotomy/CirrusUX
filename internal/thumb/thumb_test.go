package thumb

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// half is red on its left half and blue on its right.
func half(w, h int, alpha uint8) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{R: 255, A: alpha}
			if x >= w/2 {
				c = color.NRGBA{B: 255, A: alpha}
			}
			m.SetNRGBA(x, y, c)
		}
	}
	return m
}

func jpegOf(t *testing.T, w, h, turn int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, half(w, h, 255), nil); err != nil {
		t.Fatal(err)
	}
	if turn == 0 {
		return b.Bytes()
	}
	exif := append([]byte("Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00"), byte(turn), 0, 0, 0, 0, 0, 0, 0)
	out := append([]byte{0xff, 0xd8, 0xff, 0xe1}, binary.BigEndian.AppendUint16(nil, uint16(len(exif)+2))...)
	return append(append(out, exif...), b.Bytes()[2:]...)
}

func open(t *testing.T, raw []byte) (image.Image, string) {
	t.Helper()
	out, err := Make(raw)
	if err != nil {
		t.Fatal(err)
	}
	m, kind, err := image.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	return m, kind
}

func isRed(c color.Color) bool { r, _, b, _ := c.RGBA(); return r > b }

func TestAPhotoIsMadeSmallAndTheRightWayUp(t *testing.T) {
	// Where red, the left half as stored, is once the photo is turned.
	for turn, red := range map[int]string{0: "left", 1: "left", 2: "right", 3: "right", 4: "left", 5: "top", 6: "top", 7: "bottom", 8: "bottom"} {
		m, kind := open(t, jpegOf(t, 1200, 800, turn))
		w, h := m.Bounds().Dx(), m.Bounds().Dy()
		wantW, wantH := Side, Side*2/3
		if turn >= 5 {
			wantW, wantH = wantH, wantW
		}
		if kind != "jpeg" || w != wantW || h != wantH {
			t.Errorf("turn %d: %s of %d by %d", turn, kind, w, h)
			continue
		}
		at := map[string]image.Point{"left": {10, h / 2}, "right": {w - 10, h / 2}, "top": {w / 2, 10}, "bottom": {w / 2, h - 10}}
		for side, p := range at {
			across := side == "left" || side == "right"
			if across == (red == "left" || red == "right") && isRed(m.At(p.X, p.Y)) != (side == red) {
				t.Errorf("turn %d: red isn't at the %s", turn, red)
			}
		}
	}
}

func TestASmallSeeThroughPictureStaysSo(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, half(20, 10, 100)); err != nil {
		t.Fatal(err)
	}
	m, kind := open(t, b.Bytes())
	if _, _, _, a := m.At(3, 3).RGBA(); kind != "png" || m.Bounds().Dx() != 20 || a>>8 != 100 {
		t.Errorf("%s, %v, alpha %d", kind, m.Bounds(), a>>8)
	}
}

func TestWhatNoThumbnailIsMadeOf(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, half(4, 4, 255)); err != nil {
		t.Fatal(err)
	}
	// A tiny file that says it is a huge picture mustn't be unpacked.
	huge := bytes.Clone(b.Bytes())
	binary.BigEndian.PutUint32(huge[16:], 60_000)
	binary.BigEndian.PutUint32(huge[20:], 60_000)
	for name, raw := range map[string][]byte{"empty": nil, "text": []byte("hello"), "huge": huge, "cut short": jpegOf(t, 400, 400, 6)[:900]} {
		if _, err := Make(raw); err == nil {
			t.Errorf("%s: made one", name)
		}
	}
}
