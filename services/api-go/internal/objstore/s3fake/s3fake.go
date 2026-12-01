// Package s3fake is an in-memory S3 path-style endpoint for tests. Unlike a stub it
// re-computes and checks the SigV4 query signature of every request, so tests prove the
// API signs correctly (and cannot pass with forged or expired URLs).
package s3fake

import (
	"crypto/hmac"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"github.com/Bas-travel/tep/services/api-go/internal/objstore"
)

type Server struct {
	*httptest.Server
	Bucket, Region, AccessKey, SecretKey string
	mu                                   sync.Mutex
	objects                              map[string]object
	Requests                             []string // "METHOD key"
}

type object struct {
	data        []byte
	contentType string
}

func New(bucket string) *Server {
	s := &Server{Bucket: bucket, Region: "us-east-1", AccessKey: "test-ak", SecretKey: "test-sk", objects: map[string]object{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.handle))
	return s
}

// Signer returns a signer for this endpoint with the server's credentials.
func (s *Server) Signer() objstore.Signer {
	return objstore.Signer{Endpoint: s.URL, Bucket: s.Bucket, Region: s.Region, AccessKey: s.AccessKey, SecretKey: s.SecretKey}
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	prefix := "/" + s.Bucket + "/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		http.Error(w, "NoSuchBucket", 404)
		return
	}
	key := strings.TrimPrefix(r.URL.Path, prefix)
	if !s.validSignature(r, key) {
		http.Error(w, "SignatureDoesNotMatch", 403)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Requests = append(s.Requests, r.Method+" "+key)
	switch r.Method {
	case http.MethodPut:
		b, _ := io.ReadAll(r.Body)
		s.objects[key] = object{b, r.Header.Get("Content-Type")}
		w.WriteHeader(200)
	case http.MethodGet:
		o, ok := s.objects[key]
		if !ok {
			http.Error(w, "NoSuchKey", 404)
			return
		}
		w.Header().Set("Content-Type", o.contentType)
		_, _ = w.Write(o.data)
	case http.MethodDelete:
		delete(s.objects, key)
		w.WriteHeader(204)
	default:
		w.WriteHeader(405)
	}
}

// validSignature re-signs the request with the same date and expiry and compares.
func (s *Server) validSignature(r *http.Request, key string) bool {
	q := r.URL.Query()
	stamp, err := time.Parse("20060102T150405Z", q.Get("X-Amz-Date"))
	if err != nil || q.Get("X-Amz-SignedHeaders") != "host" {
		return false
	}
	exp, err := time.ParseDuration(q.Get("X-Amz-Expires") + "s")
	if err != nil || time.Now().After(stamp.Add(exp)) {
		return false
	}
	want, err := s.Signer().Presign(r.Method, key, exp, stamp)
	if err != nil {
		return false
	}
	i := strings.Index(want, "X-Amz-Signature=")
	return i >= 0 && hmac.Equal([]byte(want[i+len("X-Amz-Signature="):]), []byte(q.Get("X-Amz-Signature")))
}

// Put stores an object directly (simulates a client upload through a presigned URL).
func (s *Server) Put(key string, data []byte, contentType string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[key] = object{append([]byte(nil), data...), contentType}
}

// Object returns a stored object.
func (s *Server) Object(key string) ([]byte, string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objects[key]
	return o.data, o.contentType, ok
}
