// Package media validates and normalises user-uploaded images. Nothing the client says
// is trusted: the type comes from the bytes, dimensions are checked before decoding
// (decompression bombs), and JPEG/PNG are decoded and RE-ENCODED, which drops every
// metadata block (EXIF incl. GPS location, XMP, comments) and neutralises polyglot files.
// EXIF orientation is applied to the pixels first so photos stay upright.
// WebP has no stdlib decoder, so it is validated structurally and its EXIF/XMP chunks are
// removed; WebP is not resized and must already be within MaxSide.
package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
)

// Limits for one image. Zero values use the defaults.
type Limits struct {
	MaxBytes  int64 // encoded upload size
	MaxPixels int   // width*height before decoding
	MaxSide   int   // output longest side; larger JPEG/PNG are downscaled
}

const (
	DefaultMaxBytes  = 10 << 20
	DefaultMaxPixels = 50_000_000 // 48 MP phone cameras fit
	DefaultMaxSide   = 2048
	MinSide          = 16
)

var (
	ErrTooLarge    = errors.New("image file is too large")
	ErrUnsupported = errors.New("unsupported image type (JPEG, PNG or WebP only)")
	ErrInvalid     = errors.New("file is not a valid image")
	ErrDimensions  = errors.New("image dimensions are out of range")
	ErrAnimated    = errors.New("animated images are not supported")
)

// Image is a processed, metadata-free image ready to store.
type Image struct {
	Data          []byte
	ContentType   string // image/jpeg | image/png | image/webp
	Ext           string // .jpg | .png | .webp
	Width, Height int
}

func (l Limits) withDefaults() Limits {
	if l.MaxBytes <= 0 {
		l.MaxBytes = DefaultMaxBytes
	}
	if l.MaxPixels <= 0 {
		l.MaxPixels = DefaultMaxPixels
	}
	if l.MaxSide <= 0 {
		l.MaxSide = DefaultMaxSide
	}
	return l
}

// Process reads at most MaxBytes+1 bytes from r and returns a normalised image.
func Process(r io.Reader, lim Limits) (*Image, error) {
	lim = lim.withDefaults()
	raw, err := io.ReadAll(io.LimitReader(r, lim.MaxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > lim.MaxBytes {
		return nil, ErrTooLarge
	}
	switch http.DetectContentType(raw) {
	case "image/jpeg":
		return processRaster(raw, lim, "jpeg")
	case "image/png":
		return processRaster(raw, lim, "png")
	case "image/webp":
		return processWebP(raw, lim)
	default:
		return nil, ErrUnsupported
	}
}

func checkDims(w, h int, lim Limits) error {
	if w < MinSide || h < MinSide || w*h > lim.MaxPixels || w > 30000 || h > 30000 {
		return fmt.Errorf("%w: %dx%d", ErrDimensions, w, h)
	}
	return nil
}

func processRaster(raw []byte, lim Limits, format string) (*Image, error) {
	cfg, gotFormat, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || gotFormat != format {
		return nil, ErrInvalid
	}
	if err := checkDims(cfg.Width, cfg.Height, lim); err != nil {
		return nil, err
	}
	var img image.Image
	if format == "jpeg" {
		img, err = jpeg.Decode(bytes.NewReader(raw))
	} else {
		img, err = png.Decode(bytes.NewReader(raw))
	}
	if err != nil {
		return nil, ErrInvalid
	}
	img = downscale(img, lim.MaxSide)
	if format == "jpeg" {
		img = applyOrientation(img, jpegOrientation(raw))
	}
	var buf bytes.Buffer
	out := &Image{Width: img.Bounds().Dx(), Height: img.Bounds().Dy()}
	if format == "jpeg" {
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85})
		out.ContentType, out.Ext = "image/jpeg", ".jpg"
	} else {
		err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img)
		out.ContentType, out.Ext = "image/png", ".png"
	}
	if err != nil {
		return nil, err
	}
	out.Data = buf.Bytes()
	return out, nil
}

// ---------------------------------------------------------------- resizing

// downscale shrinks img so its longest side is at most maxSide, averaging every source
// pixel that falls into each destination pixel (box filter: good quality for downscaling).
func downscale(img image.Image, maxSide int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxSide && h <= maxSide {
		return img
	}
	dw, dh := maxSide, h*maxSide/w
	if h > w {
		dw, dh = w*maxSide/h, maxSide
	}
	dw, dh = max(dw, 1), max(dh, 1)
	// Source rows map monotonically onto destination rows, so one row of accumulators
	// suffices (memory O(dw), not O(dw*dh)).
	type acc struct{ r, g, b, a, n uint64 }
	row := make([]acc, dw)
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	px := pixelReader(img)
	flush := func(dy int) {
		for dx := range row {
			s := &row[dx]
			if s.n > 0 {
				o := dy*dst.Stride + dx*4
				dst.Pix[o] = uint8(s.r / s.n >> 8)
				dst.Pix[o+1] = uint8(s.g / s.n >> 8)
				dst.Pix[o+2] = uint8(s.b / s.n >> 8)
				dst.Pix[o+3] = uint8(s.a / s.n >> 8)
			}
			*s = acc{}
		}
	}
	cur := 0
	for y := 0; y < h; y++ {
		if dy := y * dh / h; dy != cur {
			flush(cur)
			cur = dy
		}
		for x := 0; x < w; x++ {
			r, g, bl, a := px(b.Min.X+x, b.Min.Y+y)
			s := &row[x*dw/w]
			s.r += uint64(r)
			s.g += uint64(g)
			s.b += uint64(bl)
			s.a += uint64(a)
			s.n++
		}
	}
	flush(cur)
	return dst
}

// pixelReader returns a fast premultiplied 16-bit RGBA accessor for common types.
func pixelReader(img image.Image) func(x, y int) (r, g, b, a uint32) {
	switch m := img.(type) {
	case *image.YCbCr: // nearly every JPEG
		return func(x, y int) (uint32, uint32, uint32, uint32) {
			yi, ci := m.YOffset(x, y), m.COffset(x, y)
			r, g, b := color.YCbCrToRGB(m.Y[yi], m.Cb[ci], m.Cr[ci])
			return uint32(r) * 0x101, uint32(g) * 0x101, uint32(b) * 0x101, 0xffff
		}
	case *image.NRGBA:
		return func(x, y int) (uint32, uint32, uint32, uint32) { return m.NRGBAAt(x, y).RGBA() }
	case *image.RGBA:
		return func(x, y int) (uint32, uint32, uint32, uint32) { return m.RGBAAt(x, y).RGBA() }
	default:
		return func(x, y int) (uint32, uint32, uint32, uint32) { return img.At(x, y).RGBA() }
	}
}

// ---------------------------------------------------------------- EXIF orientation

// jpegOrientation returns the EXIF Orientation (1-8) of a JPEG, or 1 when absent/invalid.
func jpegOrientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 1
	}
	for i := 2; i+4 <= len(b); {
		if b[i] != 0xFF {
			return 1
		}
		marker := b[i+1]
		if marker == 0xD9 || marker == 0xDA { // end of image / start of scan
			return 1
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) { // standalone markers
			i += 2
			continue
		}
		size := int(binary.BigEndian.Uint16(b[i+2:]))
		if size < 2 || i+2+size > len(b) {
			return 1
		}
		seg := b[i+4 : i+2+size]
		if marker == 0xE1 && len(seg) > 6 && string(seg[:6]) == "Exif\x00\x00" {
			return tiffOrientation(seg[6:])
		}
		i += 2 + size
	}
	return 1
}

func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(t[2:]) != 42 {
		return 1
	}
	ifd := int(bo.Uint32(t[4:]))
	if ifd < 8 || ifd+2 > len(t) {
		return 1
	}
	n := int(bo.Uint16(t[ifd:]))
	for k := 0; k < n; k++ {
		e := ifd + 2 + k*12
		if e+12 > len(t) {
			return 1
		}
		if bo.Uint16(t[e:]) == 0x0112 && bo.Uint16(t[e+2:]) == 3 { // Orientation, SHORT
			if v := int(bo.Uint16(t[e+8:])); v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}

// applyOrientation returns img transformed so it displays upright for EXIF value o.
func applyOrientation(img image.Image, o int) image.Image {
	if o <= 1 || o > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	px := pixelReader(img)
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var sx, sy int
			switch o {
			case 2: // mirror horizontal
				sx, sy = w-1-x, y
			case 3: // rotate 180
				sx, sy = w-1-x, h-1-y
			case 4: // mirror vertical
				sx, sy = x, h-1-y
			case 5: // transpose
				sx, sy = y, x
			case 6: // rotate 90° clockwise
				sx, sy = y, h-1-x
			case 7: // transverse
				sx, sy = w-1-y, h-1-x
			case 8: // rotate 90° counter-clockwise
				sx, sy = w-1-y, x
			}
			r, g, bl, a := px(b.Min.X+sx, b.Min.Y+sy)
			o4 := (y*dw + x) * 4
			dst.Pix[o4], dst.Pix[o4+1], dst.Pix[o4+2], dst.Pix[o4+3] = uint8(r>>8), uint8(g>>8), uint8(bl>>8), uint8(a>>8)
		}
	}
	return dst
}

// ---------------------------------------------------------------- WebP

// processWebP validates the RIFF container, reads the canvas size and keeps only the
// chunks needed to render (VP8X, VP8, VP8L, ALPH, ICCP), clearing the EXIF/XMP flags.
// Animated WebP is rejected.
func processWebP(raw []byte, lim Limits) (*Image, error) {
	if len(raw) < 20 || string(raw[:4]) != "RIFF" || string(raw[8:12]) != "WEBP" {
		return nil, ErrInvalid
	}
	if riff := int(binary.LittleEndian.Uint32(raw[4:])); riff+8 != len(raw) {
		return nil, ErrInvalid // truncated or trailing data (polyglot)
	}
	var out bytes.Buffer
	out.WriteString("RIFF\x00\x00\x00\x00WEBP")
	w, h, vp8x := 0, 0, -1
	sawImage := false
	for i := 12; i < len(raw); {
		if i+8 > len(raw) {
			return nil, ErrInvalid
		}
		id := string(raw[i : i+4])
		size := int(binary.LittleEndian.Uint32(raw[i+4:]))
		end := i + 8 + size
		if size < 0 || end > len(raw) {
			return nil, ErrInvalid
		}
		pad := size & 1
		if end+pad > len(raw) {
			return nil, ErrInvalid
		}
		data := raw[i+8 : end]
		switch id {
		case "VP8X":
			if len(data) < 10 || i != 12 {
				return nil, ErrInvalid
			}
			if data[0]&0x02 != 0 {
				return nil, ErrAnimated
			}
			w = 1 + int(uint32(data[4])|uint32(data[5])<<8|uint32(data[6])<<16)
			h = 1 + int(uint32(data[7])|uint32(data[8])<<8|uint32(data[9])<<16)
			vp8x = out.Len()
		case "VP8 ":
			if len(data) < 10 || data[3] != 0x9d || data[4] != 0x01 || data[5] != 0x2a {
				return nil, ErrInvalid
			}
			if vp8x < 0 {
				w = int(binary.LittleEndian.Uint16(data[6:]) & 0x3fff)
				h = int(binary.LittleEndian.Uint16(data[8:]) & 0x3fff)
			}
			sawImage = true
		case "VP8L":
			if len(data) < 5 || data[0] != 0x2f {
				return nil, ErrInvalid
			}
			if vp8x < 0 {
				bits := binary.LittleEndian.Uint32(data[1:])
				w = int(bits&0x3fff) + 1
				h = int(bits>>14&0x3fff) + 1
			}
			sawImage = true
		case "ANIM", "ANMF":
			return nil, ErrAnimated
		case "ALPH", "ICCP":
			// alpha plane / colour profile: needed to render correctly
		default:
			// EXIF/XMP (may contain GPS location / personal data) and any unknown chunk
			// (could carry a non-image payload) are dropped: whitelist, not blacklist.
			i = end + pad
			continue
		}
		out.Write(raw[i : end+pad])
		i = end + pad
	}
	if !sawImage {
		return nil, ErrInvalid
	}
	if err := checkDims(w, h, lim); err != nil {
		return nil, err
	}
	if w > lim.MaxSide || h > lim.MaxSide {
		return nil, fmt.Errorf("%w: WebP must be at most %dpx per side (%dx%d)", ErrDimensions, lim.MaxSide, w, h)
	}
	b := out.Bytes()
	if vp8x >= 0 {
		b[vp8x+8] &^= 0x08 | 0x04 // clear EXIF and XMP flags
	}
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	return &Image{Data: b, ContentType: "image/webp", Ext: ".webp", Width: w, Height: h}, nil
}
