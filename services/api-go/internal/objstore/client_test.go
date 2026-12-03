package objstore_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/Bas-travel/tep/services/api-go/internal/objstore"
	"github.com/Bas-travel/tep/services/api-go/internal/objstore/s3fake"
)

func TestClientRoundTripWithVerifiedSignatures(t *testing.T) {
	s3 := s3fake.New("tep-media")
	defer s3.Close()
	c := objstore.Client{Signer: s3.Signer(), HTTP: s3.Client()}
	ctx := context.Background()
	if err := c.Put(ctx, "post_image/1/a.jpg", "image/jpeg", []byte("jpeg-bytes")); err != nil {
		t.Fatal(err)
	}
	if _, ct, _ := s3.Object("post_image/1/a.jpg"); ct != "image/jpeg" {
		t.Fatalf("content-type %q", ct)
	}
	b, err := c.Get(ctx, "post_image/1/a.jpg", 100)
	if err != nil || string(b) != "jpeg-bytes" {
		t.Fatalf("get %q %v", b, err)
	}
	if _, err := c.Get(ctx, "post_image/1/a.jpg", 5); !errors.Is(err, objstore.ErrTooLarge) {
		t.Fatalf("size limit: %v", err)
	}
	if _, err := c.Get(ctx, "missing.jpg", 100); !errors.Is(err, objstore.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	if err := c.Delete(ctx, "post_image/1/a.jpg"); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(ctx, "post_image/1/a.jpg"); err != nil {
		t.Fatalf("deleting twice must be fine: %v", err)
	}
}

// The fake really checks signatures: wrong credentials and expired URLs are refused.
func TestFakeRejectsBadSignatures(t *testing.T) {
	s3 := s3fake.New("tep-media")
	defer s3.Close()
	bad := s3.Signer()
	bad.SecretKey = "wrong"
	if err := (objstore.Client{Signer: bad, HTTP: s3.Client()}).Put(context.Background(), "k.jpg", "image/jpeg", []byte("x")); err == nil {
		t.Fatal("forged signature accepted")
	}
	old := objstore.Client{Signer: s3.Signer(), HTTP: s3.Client(), Now: func() time.Time { return time.Now().Add(-time.Hour) }}
	if err := old.Put(context.Background(), "k.jpg", "image/jpeg", []byte("x")); err == nil {
		t.Fatal("expired URL accepted")
	}
	u, _ := s3.Signer().Presign("GET", "k.jpg", time.Minute, time.Now())
	res, _ := http.Post(u, "image/jpeg", nil) // method not covered by the signature
	if res.StatusCode != 403 {
		t.Fatalf("method swap accepted: %d", res.StatusCode)
	}
}
