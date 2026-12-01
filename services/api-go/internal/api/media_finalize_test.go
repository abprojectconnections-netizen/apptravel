package api

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"strings"
	"testing"

	"github.com/Bas-travel/tep/services/api-go/internal/config"
	"github.com/Bas-travel/tep/services/api-go/internal/objstore/s3fake"
)

// gpsJPEG returns a w×h JPEG with an EXIF block holding GPS-like text.
func gpsJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.Set(x, y, color.RGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, nil); err != nil {
		t.Fatal(err)
	}
	seg := append([]byte("Exif\x00\x00"), []byte("MM\x00\x2a\x00\x00\x00\x08\x00\x00GPSLatitude=13.7563N;Owner=Somchai")...)
	app1 := binary.BigEndian.AppendUint16([]byte{0xFF, 0xE1}, uint16(len(seg)+2))
	raw := b.Bytes()
	out := append(append(append(append([]byte{}, raw[:2]...), app1...), seg...), raw[2:]...)
	return out
}

// newStorageEnv wires the API to a signature-verifying fake S3. The public endpoint (what
// phones use) deliberately differs from the internal one (what the API uses).
func newStorageEnv(t *testing.T) (*env, *s3fake.Server) {
	s3 := s3fake.New("tep-media")
	t.Cleanup(s3.Close)
	e := newEnvCfg(t, nil, func(c *config.Config) {
		c.S3Endpoint, c.S3InternalEndpoint = "http://media.example.test:9000", s3.URL
		c.S3Bucket, c.S3Region, c.S3AccessKey, c.S3SecretKey = s3.Bucket, s3.Region, s3.AccessKey, s3.SecretKey
	})
	return e, s3
}

// upload simulates the phone: presign, then PUT the bytes to the (internal) store.
func (e *env) uploadRaw(s3 *s3fake.Server, tok, purpose, declaredType string, data []byte) string {
	e.t.Helper()
	code, m, _ := e.do("POST", "/v1/media/presign", tok, map[string]any{"contentType": declaredType, "purpose": purpose})
	if code != 200 {
		e.t.Fatalf("presign %d %v", code, m)
	}
	// the URL is signed for the public host; send it to the fake through the same path
	u := strings.Replace(m["uploadUrl"].(string), "http://media.example.test:9000", s3.URL, 1)
	req, _ := http.NewRequest("PUT", u, bytes.NewReader(data))
	req.Header.Set("Content-Type", declaredType)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	res.Body.Close()
	// signed for a different host, so the fake must refuse it unless we sign for its host:
	if res.StatusCode != 403 {
		e.t.Fatalf("a URL signed for another host was accepted: %d", res.StatusCode)
	}
	key := m["objectKey"].(string)
	s3.Put(key, data, declaredType) // what the real store would hold after the phone's PUT
	return key
}

func TestFinalizeStripsMetadataAndPublishes(t *testing.T) {
	e, s3 := newStorageEnv(t)
	tok := e.login()
	raw := e.uploadRaw(s3, tok, "post_image", "image/png", gpsJPEG(t, 3000, 2000)) // declared PNG, really JPEG

	code, f, _ := e.do("POST", "/v1/media/finalize", tok, map[string]any{"objectKey": raw})
	if code != 200 {
		t.Fatalf("finalize %d %v", code, f)
	}
	key := f["objectKey"].(string)
	if !strings.HasPrefix(key, "post_image/") || !strings.HasSuffix(key, ".jpg") || f["contentType"] != "image/jpeg" {
		t.Fatalf("extension/type must follow the real content: %v", f)
	}
	if f["width"].(float64) != 2048 || f["height"].(float64) != 1365 {
		t.Fatalf("not resized: %v", f)
	}
	if f["publicUrl"] != "http://media.example.test:9000/tep-media/"+key {
		t.Fatalf("publicUrl must use the public endpoint: %v", f["publicUrl"])
	}
	data, ct, ok := s3.Object(key)
	if !ok || ct != "image/jpeg" {
		t.Fatalf("processed object missing (%v, %q)", ok, ct)
	}
	if bytes.Contains(data, []byte("GPSLatitude")) || bytes.Contains(data, []byte("Somchai")) || bytes.Contains(data, []byte("Exif")) {
		t.Fatal("EXIF/GPS metadata published")
	}
	if _, _, ok := s3.Object(raw); ok {
		t.Fatal("raw upload not deleted")
	}
	// the finalized key works for a post; the raw one does not
	if c, _, _ := e.do("POST", "/v1/community/posts", tok, map[string]any{"type": "story", "text": "รูปจากดอยสุเทพสวยมาก", "imageObjectKey": raw}); c != 422 {
		t.Fatalf("raw key accepted: %d", c)
	}
	if c, _, _ := e.do("POST", "/v1/community/posts", tok, map[string]any{"type": "story", "text": "รูปจากดอยสุเทพสวยมาก", "imageObjectKey": key}); c != 201 {
		t.Fatalf("finalized key rejected: %d", c)
	}
	// finalizing twice: nothing left to process
	if c, _, _ := e.do("POST", "/v1/media/finalize", tok, map[string]any{"objectKey": raw}); c != 422 {
		t.Fatalf("second finalize: %d", c)
	}
}

func TestFinalizeRejectsAndCleansUp(t *testing.T) {
	e, s3 := newStorageEnv(t)
	tok := e.login()
	other := e.loginAs("partner@tep.dev")

	html := e.uploadRaw(s3, tok, "post_image", "image/jpeg", []byte("<html><script>alert(document.cookie)</script></html>"))
	if c, m, _ := e.do("POST", "/v1/media/finalize", tok, map[string]any{"objectKey": html}); c != 422 || !strings.Contains(strings.ToLower(toJSON(m)), "jpeg") {
		t.Fatalf("html: %d %v", c, m)
	}
	if _, _, ok := s3.Object(html); ok {
		t.Fatal("rejected upload left in storage")
	}

	big := make([]byte, 11<<20)
	_, _ = rand.Read(big)
	bigKey := e.uploadRaw(s3, tok, "post_image", "image/jpeg", big)
	if c, _, _ := e.do("POST", "/v1/media/finalize", tok, map[string]any{"objectKey": bigKey}); c != 422 {
		t.Fatalf("11 MB: %d", c)
	}
	if _, _, ok := s3.Object(bigKey); ok {
		t.Fatal("oversized upload left in storage")
	}

	// another user's upload: 404 and untouched
	mine := e.uploadRaw(s3, tok, "post_image", "image/jpeg", gpsJPEG(t, 64, 64))
	if c, _, _ := e.do("POST", "/v1/media/finalize", other, map[string]any{"objectKey": mine}); c != 404 {
		t.Fatalf("cross-user finalize: %d", c)
	}
	if _, _, ok := s3.Object(mine); !ok {
		t.Fatal("another user deleted my upload")
	}

	for _, k := range []string{"post_image/1/abcdef12.jpg", "incoming/post_image/1/../../x.jpg", "incoming/evil/1/abcdef12.jpg", "incoming/post_image/1/abcdef12.exe", ""} {
		if c, _, _ := e.do("POST", "/v1/media/finalize", tok, map[string]any{"objectKey": k}); c != 422 {
			t.Errorf("key %q -> %d", k, c)
		}
	}
	if c, _, _ := e.do("POST", "/v1/media/finalize", tok, map[string]any{"objectKey": "incoming/post_image/1/0123456789abcdef.jpg"}); c != 422 {
		t.Fatalf("never uploaded: %d", c)
	}
	if c, _, _ := e.do("POST", "/v1/media/finalize", "", map[string]any{"objectKey": mine}); c != 401 {
		t.Fatalf("anonymous finalize: %d", c)
	}
}

func TestFinalizeAvatarIsSmall(t *testing.T) {
	e, s3 := newStorageEnv(t)
	tok := e.login()
	raw := e.uploadRaw(s3, tok, "avatar", "image/jpeg", gpsJPEG(t, 1200, 900))
	code, f, _ := e.do("POST", "/v1/media/finalize", tok, map[string]any{"objectKey": raw})
	if code != 200 || f["width"].(float64) != 512 || f["height"].(float64) != 384 || !strings.HasPrefix(f["objectKey"].(string), "avatar/") {
		t.Fatalf("avatar %d %v", code, f)
	}
}

// Posts may only reference the caller's own finalized images.
func TestPostImageMustBeOwn(t *testing.T) {
	e := newEnv(t, nil)
	tok := e.login()
	other := e.loginAs("partner@tep.dev")
	_, m, _ := e.do("POST", "/v1/media/presign", other, map[string]any{"contentType": "image/jpeg", "purpose": "post_image"})
	_, f, _ := e.do("POST", "/v1/media/finalize", other, map[string]any{"objectKey": m["objectKey"]})
	if c, _, _ := e.do("POST", "/v1/community/posts", tok, map[string]any{"type": "story", "text": "ขอยืมรูปคนอื่นมาโพสต์", "imageObjectKey": f["objectKey"]}); c != 422 {
		t.Fatalf("someone else's image accepted: %d", c)
	}
}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
