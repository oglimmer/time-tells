package timeline

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"image/png"
	"sync"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // registers the WebP decoder
)

const (
	// MaxImagePixels caps the decoded size: ~4 bytes per pixel must fit in the pod's 256 MB.
	MaxImagePixels = 30_000_000
	maxEdge        = 1600 // long edge of a stored image; enough for a full-width story image on a retina screen
)

// one decode at a time, so peak memory is one image however many uploads arrive
var cleanMu sync.Mutex

// cleanImage re-encodes an image of a sniffed type: it drops all metadata (EXIF, GPS), applies the
// EXIF rotation and scales the long edge down to maxEdge. GIFs pass unchanged (keeps animation; no EXIF).
func cleanImage(ct string, data []byte) (string, []byte, error) {
	if ct == "image/gif" {
		return ct, data, nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", nil, InvalidError("the image could not be read")
	}
	if cfg.Width*cfg.Height > MaxImagePixels {
		return "", nil, InvalidError("image too large (max 30 megapixels)")
	}
	cleanMu.Lock()
	defer cleanMu.Unlock()
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", nil, InvalidError("the image could not be read")
	}
	orientation := 1
	if ct == "image/jpeg" {
		orientation = jpegOrientation(data)
	}
	img := orient(scale(src), orientation)

	var out bytes.Buffer
	if ct == "image/jpeg" || (ct == "image/webp" && img.Opaque()) {
		ct, err = "image/jpeg", jpeg.Encode(&out, img, &jpeg.Options{Quality: 85})
	} else {
		ct, err = "image/png", png.Encode(&out, img)
	}
	return ct, out.Bytes(), err
}

// scale copies src into an NRGBA image whose long edge is at most maxEdge. It shrinks by at most
// half per pass: bilinear is then alias-free (at 2x it averages 2x2 pixels) and, unlike the
// CatmullRom kernel, needs no scratch buffer (that one was ~150 MB for a 12 MP photo).
func scale(src image.Image) *image.NRGBA {
	b := src.Bounds()
	if max(b.Dx(), b.Dy()) <= maxEdge {
		dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
		return dst
	}
	for {
		w, h := b.Dx(), b.Dy()
		m := max(w, h)
		t := max(maxEdge, (m+1)/2)
		dst := image.NewNRGBA(image.Rect(0, 0, max(1, w*t/m), max(1, h*t/m)))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
		if t == maxEdge {
			return dst
		}
		src, b = dst, dst.Bounds()
	}
}

// orient turns src upright for an EXIF orientation value (1 = already upright, 2-8 = flips/rotations).
func orient(src *image.NRGBA, o int) *image.NRGBA {
	if o < 2 || o > 8 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch o {
			case 2: // mirror
				dx, dy = w-1-x, y
			case 3: // 180°
				dx, dy = w-1-x, h-1-y
			case 4: // flip
				dx, dy = x, h-1-y
			case 5: // transpose
				dx, dy = y, x
			case 6: // 90° clockwise
				dx, dy = h-1-y, x
			case 7: // transverse
				dx, dy = h-1-y, w-1-x
			case 8: // 90° counter-clockwise
				dx, dy = y, w-1-x
			}
			dst.SetNRGBA(dx, dy, src.NRGBAAt(x, y))
		}
	}
	return dst
}

// jpegOrientation reads the EXIF orientation tag (0x0112) from a JPEG's APP1 segment; 1 when absent.
func jpegOrientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 1
	}
	for i := 2; i+4 <= len(b) && b[i] == 0xFF; {
		marker, n := b[i+1], int(binary.BigEndian.Uint16(b[i+2:]))
		if marker == 0xDA || n < 2 || i+2+n > len(b) { // start of scan: no metadata after it
			return 1
		}
		if seg := b[i+4 : i+2+n]; marker == 0xE1 && len(seg) > 14 && string(seg[:6]) == "Exif\x00\x00" {
			return tiffOrientation(seg[6:])
		}
		i += 2 + n
	}
	return 1
}

func tiffOrientation(t []byte) int {
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	off := int(bo.Uint32(t[4:]))
	if off < 8 || off+2 > len(t) {
		return 1
	}
	for k := range int(bo.Uint16(t[off:])) {
		e := off + 2 + 12*k
		if e+12 > len(t) {
			return 1
		}
		if bo.Uint16(t[e:]) == 0x0112 {
			return int(bo.Uint16(t[e+8:]))
		}
	}
	return 1
}
