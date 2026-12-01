package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

// marked returns a w×h blue image with a red 6×6 block in the top-left corner.
func marked(w, h int) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBA{20, 40, 220, 255}
			if x < 6 && y < 6 {
				c = color.NRGBA{230, 20, 20, 255}
			}
			m.SetNRGBA(x, y, c)
		}
	}
	return m
}

func encJPEG(t *testing.T, img image.Image) []byte {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// withExif inserts an APP1 Exif segment (Orientation + a fake GPS string) after SOI.
func withExif(jpg []byte, orientation uint16, littleEndian bool) []byte {
	var bo interface {
		binary.ByteOrder
		binary.AppendByteOrder
	} = binary.BigEndian
	hdr := []byte("MM\x00\x2a")
	if littleEndian {
		bo, hdr = binary.LittleEndian, []byte("II\x2a\x00")
	}
	tiff := append([]byte{}, hdr...)
	tiff = bo.AppendUint32(tiff, 8) // IFD0 offset
	tiff = bo.AppendUint16(tiff, 1) // one entry
	tiff = bo.AppendUint16(tiff, 0x0112)
	tiff = bo.AppendUint16(tiff, 3) // SHORT
	tiff = bo.AppendUint32(tiff, 1)
	tiff = bo.AppendUint16(tiff, orientation)
	tiff = append(tiff, 0, 0)
	tiff = bo.AppendUint32(tiff, 0)
	tiff = append(tiff, []byte("GPSLatitude=13.7563N GPSLongitude=100.5018E")...)
	seg := append([]byte("Exif\x00\x00"), tiff...)
	app1 := []byte{0xFF, 0xE1, byte((len(seg) + 2) >> 8), byte(len(seg) + 2)}
	out := append([]byte{}, jpg[:2]...)
	out = append(out, app1...)
	out = append(out, seg...)
	return append(out, jpg[2:]...)
}

func isRed(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r>>8 > 170 && g>>8 < 90 && b>>8 < 90
}

func TestJPEGOrientationAndMetadataStripped(t *testing.T) {
	const w, h = 60, 30
	// Where the stored top-left corner must appear once displayed upright (EXIF spec).
	corner := map[uint16]string{1: "TL", 2: "TR", 3: "BR", 4: "BL", 5: "TL", 6: "TR", 7: "BR", 8: "BL"}
	for o := uint16(1); o <= 8; o++ {
		for _, le := range []bool{false, true} {
			src := withExif(encJPEG(t, marked(w, h)), o, le)
			if got := jpegOrientation(src); got != int(o) {
				t.Fatalf("o=%d le=%v parsed %d", o, le, got)
			}
			img, err := Process(bytes.NewReader(src), Limits{})
			if err != nil {
				t.Fatalf("o=%d: %v", o, err)
			}
			wantW, wantH := w, h
			if o >= 5 {
				wantW, wantH = h, w
			}
			if img.Width != wantW || img.Height != wantH || img.ContentType != "image/jpeg" || img.Ext != ".jpg" {
				t.Fatalf("o=%d: %dx%d %s", o, img.Width, img.Height, img.ContentType)
			}
			if bytes.Contains(img.Data, []byte("Exif")) || bytes.Contains(img.Data, []byte("GPSLatitude")) {
				t.Fatalf("o=%d: metadata survived", o)
			}
			dec, err := jpeg.Decode(bytes.NewReader(img.Data))
			if err != nil {
				t.Fatal(err)
			}
			pts := map[string]image.Point{"TL": {1, 1}, "TR": {wantW - 2, 1}, "BL": {1, wantH - 2}, "BR": {wantW - 2, wantH - 2}}
			for name, p := range pts {
				if red := isRed(dec.At(p.X, p.Y)); red != (name == corner[o]) {
					t.Errorf("o=%d le=%v: corner %s red=%v, marker expected at %s", o, le, name, red, corner[o])
				}
			}
		}
	}
}

func TestOrientationParserRobustness(t *testing.T) {
	plain := encJPEG(t, marked(32, 32))
	cases := map[string][]byte{
		"no exif":       plain,
		"bad value 9":   withExif(plain, 9, false),
		"not jpeg":      []byte("hello"),
		"truncated seg": append([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0xFF, 0xFF}, []byte("Exif\x00\x00")...),
		"bad tiff":      append([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x0C}, []byte("Exif\x00\x00XX\x00\x00")...),
	}
	for name, b := range cases {
		if got := jpegOrientation(b); got != 1 {
			t.Errorf("%s: %d", name, got)
		}
	}
}

func encPNGWithText(t *testing.T, img image.Image, text string) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	raw := b.Bytes()
	// insert a tEXt chunk right after IHDR (8-byte signature + 25-byte IHDR chunk)
	data := []byte("Comment\x00" + text)
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	chunk = append(chunk, "tEXt"...)
	chunk = append(chunk, data...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(append([]byte("tEXt"), data...)))
	out := append([]byte{}, raw[:33]...)
	out = append(out, chunk...)
	return append(out, raw[33:]...)
}

func TestPNGTextStrippedAlphaKeptAndResized(t *testing.T) {
	m := marked(3000, 1000)
	m.SetNRGBA(2999, 999, color.NRGBA{0, 0, 0, 0})
	for x := 2900; x < 3000; x++ {
		for y := 900; y < 1000; y++ {
			m.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 0}) // transparent bottom-right block
		}
	}
	src := encPNGWithText(t, m, "home address: 99 Sukhumvit")
	img, err := Process(bytes.NewReader(src), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if img.ContentType != "image/png" || img.Width != 2048 || img.Height != 682 {
		t.Fatalf("%s %dx%d", img.ContentType, img.Width, img.Height)
	}
	if bytes.Contains(img.Data, []byte("Sukhumvit")) || bytes.Contains(img.Data, []byte("tEXt")) {
		t.Fatal("PNG text chunk survived")
	}
	dec, _ := png.Decode(bytes.NewReader(img.Data))
	if _, _, _, a := dec.At(2047, 681).RGBA(); a != 0 {
		t.Fatalf("alpha lost: %d", a)
	}
	if !isRed(dec.At(0, 0)) {
		t.Fatal("content lost when resizing")
	}
	// portrait downscale keeps aspect ratio
	tall, err := Process(bytes.NewReader(encJPEG(t, marked(1000, 4000))), Limits{})
	if err != nil || tall.Width != 512 || tall.Height != 2048 {
		t.Fatalf("portrait %v %dx%d", err, tall.Width, tall.Height)
	}
}

// A PNG header that claims 30000×30000 must be rejected before any pixel is decoded.
func TestDecompressionBombRejectedBeforeDecode(t *testing.T) {
	ihdr := binary.BigEndian.AppendUint32(nil, 30000)
	ihdr = binary.BigEndian.AppendUint32(ihdr, 30000)
	ihdr = append(ihdr, 8, 6, 0, 0, 0)
	b := []byte("\x89PNG\r\n\x1a\n")
	b = binary.BigEndian.AppendUint32(b, 13)
	b = append(b, "IHDR"...)
	b = append(b, ihdr...)
	b = binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(append([]byte("IHDR"), ihdr...)))
	b = append(b, make([]byte, 64)...)
	if _, err := Process(bytes.NewReader(b), Limits{}); !errors.Is(err, ErrDimensions) {
		t.Fatalf("bomb: %v", err)
	}
}

func TestRejections(t *testing.T) {
	var g bytes.Buffer
	_ = gif.Encode(&g, image.NewPaletted(image.Rect(0, 0, 20, 20), []color.Color{color.White, color.Black}), nil)
	jpg := encJPEG(t, marked(40, 40))
	cases := map[string]struct {
		data []byte
		lim  Limits
		want error
	}{
		"gif":           {g.Bytes(), Limits{}, ErrUnsupported},
		"html as .jpg":  {[]byte("<html><script>alert(1)</script></html>"), Limits{}, ErrUnsupported},
		"svg":           {[]byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`), Limits{}, ErrUnsupported},
		"empty":         {nil, Limits{}, ErrUnsupported},
		"truncated jpg": {jpg[:len(jpg)/2], Limits{}, ErrInvalid},
		"tiny 8x8":      {encJPEG(t, image.NewGray(image.Rect(0, 0, 8, 8))), Limits{}, ErrDimensions},
		"too big":       {jpg, Limits{MaxBytes: 100}, ErrTooLarge},
		"too many px":   {jpg, Limits{MaxPixels: 1000}, ErrDimensions},
	}
	for name, c := range cases {
		if _, err := Process(bytes.NewReader(c.data), c.lim); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v want %v", name, err, c.want)
		}
	}
}

// A JPEG with an HTML/script payload appended (polyglot) comes out clean.
func TestPolyglotNeutralised(t *testing.T) {
	src := append(encJPEG(t, marked(40, 40)), []byte("<script>alert(document.cookie)</script>")...)
	img, err := Process(bytes.NewReader(src), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(img.Data, []byte("<script>")) {
		t.Fatal("payload survived re-encoding")
	}
}

// ---------------------------------------------------------------- WebP

func chunk(id string, data []byte) []byte {
	b := append([]byte(id), binary.LittleEndian.AppendUint32(nil, uint32(len(data)))...)
	b = append(b, data...)
	if len(data)%2 == 1 {
		b = append(b, 0)
	}
	return b
}

func riff(chunks ...[]byte) []byte {
	body := []byte("WEBP")
	for _, c := range chunks {
		body = append(body, c...)
	}
	return append(append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...), body...)
}

func vp8l(w, h int) []byte {
	bits := uint32(w-1) | uint32(h-1)<<14
	return chunk("VP8L", append([]byte{0x2f}, binary.LittleEndian.AppendUint32(nil, bits)...))
}

func vp8x(flags byte, w, h int) []byte {
	d := []byte{flags, 0, 0, 0}
	d = append(d, byte(w-1), byte((w-1)>>8), byte((w-1)>>16), byte(h-1), byte((h-1)>>8), byte((h-1)>>16))
	return chunk("VP8X", d)
}

func TestWebP(t *testing.T) {
	exif := chunk("EXIF", []byte("GPSLatitude=13.75"))
	xmp := chunk("XMP ", []byte("<x:xmpmeta>owner</x:xmpmeta>"))
	src := riff(vp8x(0x08|0x04|0x10, 640, 480), exif, xmp, vp8l(640, 480))
	img, err := Process(bytes.NewReader(src), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if img.ContentType != "image/webp" || img.Width != 640 || img.Height != 480 {
		t.Fatalf("%+v", img)
	}
	if bytes.Contains(img.Data, []byte("GPSLatitude")) || bytes.Contains(img.Data, []byte("xmpmeta")) {
		t.Fatal("WebP metadata survived")
	}
	if img.Data[20]&0x0C != 0 || img.Data[20]&0x10 == 0 {
		t.Fatalf("VP8X flags not updated correctly: %08b", img.Data[20])
	}
	if got := int(binary.LittleEndian.Uint32(img.Data[4:])); got != len(img.Data)-8 {
		t.Fatal("RIFF size not rewritten")
	}
	// unknown chunks inside the container are dropped; ICC profile kept
	in := riff(vp8x(0x20, 64, 64), chunk("ICCP", []byte("icc-profile-bytes")), chunk("JUNK", []byte("<html>payload</html>")), vp8l(64, 64))
	if img, err := Process(bytes.NewReader(in), Limits{}); err != nil || bytes.Contains(img.Data, []byte("payload")) || !bytes.Contains(img.Data, []byte("icc-profile-bytes")) {
		t.Fatalf("whitelist: err=%v", err)
	}
	// simple lossless file without VP8X
	if img, err := Process(bytes.NewReader(riff(vp8l(100, 50))), Limits{}); err != nil || img.Width != 100 || img.Height != 50 {
		t.Fatalf("plain VP8L: %v", err)
	}
	bad := map[string]struct {
		data []byte
		want error
	}{
		"animated flag": {riff(vp8x(0x02, 100, 100), vp8l(100, 100)), ErrAnimated},
		"anim chunk":    {riff(vp8l(100, 100), chunk("ANIM", make([]byte, 6))), ErrAnimated},
		"no image":      {riff(vp8x(0, 100, 100)), ErrInvalid},
		"trailing data": {append(riff(vp8l(100, 100)), []byte("<script>")...), ErrInvalid},
		// a well-formed chunk smuggled after the RIFF payload (outside the declared size)
		"trailing chunk": {append(riff(vp8l(100, 100)), chunk("JUNK", []byte("<html><script>x</script>"))...), ErrInvalid},
		"chunk overflow": {riff([]byte("VP8L\xff\xff\x00\x00")), ErrInvalid},
		"bad signature":  {riff(chunk("VP8L", []byte{0x00, 1, 2, 3, 4})), ErrInvalid},
		"too wide":       {riff(vp8l(3000, 100)), ErrDimensions},
		"tiny":           {riff(vp8l(4, 4)), ErrDimensions},
	}
	for name, c := range bad {
		if _, err := Process(bytes.NewReader(c.data), Limits{}); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v want %v", name, err, c.want)
		}
	}
}

// Fuzz: arbitrary bytes must never panic or exceed limits. `go test` runs the seeds;
// `go test -fuzz=FuzzProcess ./internal/media/` explores further.
func FuzzProcess(f *testing.F) {
	var b bytes.Buffer
	_ = jpeg.Encode(&b, marked(32, 24), nil)
	f.Add(b.Bytes())
	f.Add(withExif(b.Bytes(), 6, true))
	f.Add(riff(vp8x(0x08, 64, 64), chunk("EXIF", []byte("x")), vp8l(64, 64)))
	b.Reset()
	_ = png.Encode(&b, marked(20, 20))
	f.Add(b.Bytes())
	f.Add([]byte(strings.Repeat("\xff", 64)))
	f.Fuzz(func(t *testing.T, data []byte) {
		img, err := Process(bytes.NewReader(data), Limits{MaxBytes: 1 << 20, MaxPixels: 4_000_000})
		if err == nil && (img.Width < MinSide || img.Height < MinSide || len(img.Data) == 0) {
			t.Fatalf("accepted invalid result %dx%d", img.Width, img.Height)
		}
	})
}
