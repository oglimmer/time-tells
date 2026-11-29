package timeline

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// withExif puts an APP1 EXIF segment (orientation + a fake GPS marker) right after the JPEG's SOI.
func withExif(t *testing.T, j []byte, orientation uint16) []byte {
	t.Helper()
	tiff := []byte("MM\x00\x2a\x00\x00\x00\x08") // big endian, IFD0 at 8
	tiff = binary.BigEndian.AppendUint16(tiff, 1)
	tiff = append(tiff, 0x01, 0x12, 0x00, 0x03, 0, 0, 0, 1) // tag 0x0112, SHORT, count 1
	tiff = binary.BigEndian.AppendUint16(tiff, orientation)
	tiff = append(tiff, 0, 0, 0, 0, 0, 0, 0, 0) // value padding, next IFD = 0
	tiff = append(tiff, []byte("GPS-52.52N-13.40E")...)
	seg := append([]byte("Exif\x00\x00"), tiff...)
	app1 := binary.BigEndian.AppendUint16([]byte{0xFF, 0xE1}, uint16(len(seg)+2))
	return append(append(append([]byte{}, j[:2]...), append(app1, seg...)...), j[2:]...)
}

func encodeJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.White) // top-left marker to check the rotation
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestCleanImageJPEG(t *testing.T) {
	in := withExif(t, encodeJPEG(t, 40, 20), 6) // stored landscape, shown rotated 90° clockwise
	if got := jpegOrientation(in); got != 6 {
		t.Fatalf("jpegOrientation = %d, want 6", got)
	}
	ct, out, err := cleanImage("image/jpeg", in)
	if err != nil || ct != "image/jpeg" {
		t.Fatalf("cleanImage: %q %v", ct, err)
	}
	if bytes.Contains(out, []byte("Exif")) || bytes.Contains(out, []byte("GPS-")) {
		t.Error("metadata survived")
	}
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 20 || b.Dy() != 40 {
		t.Errorf("size %v, want 20x40 (upright)", b.Size())
	}
	// clockwise: the stored top-left pixel ends up top-right
	if r, _, _, _ := img.At(19, 0).RGBA(); r < 0x8000 {
		t.Error("white marker not at top-right after rotation")
	}
}

func TestCleanImageScalesPNG(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 3200, 800))); err != nil {
		t.Fatal(err)
	}
	ct, out, err := cleanImage("image/png", b.Bytes())
	if err != nil || ct != "image/png" {
		t.Fatalf("cleanImage: %q %v", ct, err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(out))
	if err != nil || cfg.Width != 1600 || cfg.Height != 400 {
		t.Errorf("got %dx%d (%v), want 1600x400", cfg.Width, cfg.Height, err)
	}
}

// A tiny file that claims huge dimensions must be refused before it is decoded (memory bomb).
func TestCleanImageRefusesHugeDimensions(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	p := b.Bytes()
	binary.BigEndian.PutUint32(p[16:], 10000) // IHDR width
	binary.BigEndian.PutUint32(p[20:], 10000) // IHDR height
	binary.BigEndian.PutUint32(p[29:], crc32.ChecksumIEEE(p[12:29]))
	if _, _, err := cleanImage("image/png", p); err == nil || err.Error() != "image too large (max 30 megapixels)" {
		t.Errorf("err = %v", err)
	}
}

func TestOrientAll(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	src.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255}) // red top-left
	// where the stored top-left pixel lands, per EXIF orientation
	want := map[int]image.Point{1: {0, 0}, 2: {2, 0}, 3: {2, 1}, 4: {0, 1}, 5: {0, 0}, 6: {1, 0}, 7: {1, 2}, 8: {0, 2}}
	for o, p := range want {
		if got := orient(src, o).NRGBAAt(p.X, p.Y).R; got != 255 {
			t.Errorf("orientation %d: red not at %v", o, p)
		}
	}
}
