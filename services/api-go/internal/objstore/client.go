package objstore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

var (
	ErrNotFound = errors.New("object not found")
	ErrTooLarge = errors.New("object exceeds the size limit")
)

// Client performs server-side object operations (read an upload, write the processed
// image, delete the raw one) through short-lived presigned URLs, so the package needs no
// second, header-based SigV4 implementation. Signer.Endpoint must be reachable from the
// API process (in Docker that is the internal MinIO address, not the one phones use).
type Client struct {
	Signer Signer
	HTTP   *http.Client
	Now    func() time.Time
}

const opTTL = 2 * time.Minute

func (c Client) do(ctx context.Context, method, key string, body []byte, contentType string) (*http.Response, error) {
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	u, err := c.Signer.Presign(method, key, opTTL, now())
	if err != nil {
		return nil, err
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	return hc.Do(req)
}

// Get reads an object, refusing anything larger than maxBytes without buffering it.
func (c Client) Get(ctx context.Context, key string, maxBytes int64) ([]byte, error) {
	res, err := c.do(ctx, http.MethodGet, key, nil, "")
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return nil, ErrNotFound
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("objstore GET %s: status %d", key, res.StatusCode)
	case res.ContentLength > maxBytes:
		return nil, ErrTooLarge
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > maxBytes {
		return nil, ErrTooLarge
	}
	return b, nil
}

func (c Client) Put(ctx context.Context, key, contentType string, data []byte) error {
	res, err := c.do(ctx, http.MethodPut, key, data, contentType)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("objstore PUT %s: status %d", key, res.StatusCode)
	}
	return nil
}

// Delete removes an object; a missing object is not an error (S3 returns 204 for both).
func (c Client) Delete(ctx context.Context, key string) error {
	res, err := c.do(ctx, http.MethodDelete, key, nil, "")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent && res.StatusCode != http.StatusOK && res.StatusCode != http.StatusNotFound {
		return fmt.Errorf("objstore DELETE %s: status %d", key, res.StatusCode)
	}
	return nil
}
