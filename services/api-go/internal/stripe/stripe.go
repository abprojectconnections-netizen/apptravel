// Package stripe is a minimal, dependency-free Stripe client for SANDBOX (test mode) payments:
// PaymentIntent creation and webhook signature verification. Live keys are rejected by design.
package stripe

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const DefaultBaseURL = "https://api.stripe.com"

// ValidateKeys enforces test-mode only. Empty key means "Stripe disabled".
func ValidateKeys(secretKey, webhookSecret string) error {
	if secretKey == "" {
		return nil
	}
	if !strings.HasPrefix(secretKey, "sk_test_") {
		return errors.New("STRIPE_SECRET_KEY must be a test-mode key (sk_test_...); live keys are disabled until production is explicitly authorised")
	}
	if !strings.HasPrefix(webhookSecret, "whsec_") {
		return errors.New("STRIPE_WEBHOOK_SECRET (whsec_...) is required when STRIPE_SECRET_KEY is set")
	}
	return nil
}

type Client struct {
	key, base string
	http      *http.Client
}

func New(secretKey, baseURL string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{key: secretKey, base: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: 15 * time.Second}}
}

type Intent struct {
	ID           string
	ClientSecret string
}

// CreatePaymentIntent creates a PaymentIntent. amount is in the smallest currency unit (satang for THB).
// idemKey makes retries safe (Stripe Idempotency-Key).
func (c *Client) CreatePaymentIntent(ctx context.Context, amount int64, currency, method, idemKey string, meta map[string]string) (Intent, error) {
	if amount <= 0 {
		return Intent{}, errors.New("stripe: amount must be positive")
	}
	f := url.Values{}
	f.Set("amount", strconv.FormatInt(amount, 10))
	f.Set("currency", strings.ToLower(currency))
	f.Add("payment_method_types[]", method)
	for k, v := range meta {
		f.Set("metadata["+k+"]", v)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/payment_intents", strings.NewReader(f.Encode()))
	if err != nil {
		return Intent{}, err
	}
	req.SetBasicAuth(c.key, "")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Idempotency-Key", idemKey)
	resp, err := c.http.Do(req)
	if err != nil {
		return Intent{}, fmt.Errorf("stripe: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		ID           string `json:"id"`
		ClientSecret string `json:"client_secret"`
		Livemode     bool   `json:"livemode"`
		Error        struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode/100 != 2 {
		return Intent{}, fmt.Errorf("stripe: status %d: %s", resp.StatusCode, out.Error.Message)
	}
	if out.Livemode {
		return Intent{}, errors.New("stripe: refusing live-mode object")
	}
	if out.ID == "" || out.ClientSecret == "" {
		return Intent{}, errors.New("stripe: malformed response")
	}
	return Intent{ID: out.ID, ClientSecret: out.ClientSecret}, nil
}

// VerifySignature checks a Stripe-Signature header ("t=...,v1=...") over "<t>.<payload>" with HMAC-SHA256.
// Any v1 may match (secret rotation); timestamps older/newer than tolerance are rejected (replay protection).
func VerifySignature(payload []byte, header, secret string, now time.Time, tolerance time.Duration) error {
	var ts int64
	var sigs []string
	for _, part := range strings.Split(header, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch k {
		case "t":
			ts, _ = strconv.ParseInt(v, 10, 64)
		case "v1":
			sigs = append(sigs, v)
		}
	}
	if ts == 0 || len(sigs) == 0 {
		return errors.New("malformed signature header")
	}
	if d := now.Sub(time.Unix(ts, 0)); d > tolerance || d < -tolerance {
		return errors.New("timestamp outside tolerance")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(ts, 10) + "."))
	mac.Write(payload)
	want := mac.Sum(nil)
	for _, s := range sigs {
		if got, err := hex.DecodeString(s); err == nil && hmac.Equal(got, want) {
			return nil
		}
	}
	return errors.New("signature mismatch")
}

// Sign builds a valid header for tests and local tooling.
func Sign(payload []byte, secret string, at time.Time) string {
	mac := hmac.New(sha256.New, []byte(secret))
	ts := strconv.FormatInt(at.Unix(), 10)
	mac.Write([]byte(ts + "."))
	mac.Write(payload)
	return "t=" + ts + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

// Remote is the provider-side view of a PaymentIntent used for reconciliation.
type Remote struct {
	ID       string
	Status   string // requires_payment_method, requires_confirmation, requires_action, processing, requires_capture, canceled, succeeded
	Amount   int64
	Currency string
	Metadata map[string]string
}

type remoteJSON struct {
	ID       string            `json:"id"`
	Status   string            `json:"status"`
	Amount   int64             `json:"amount"`
	Currency string            `json:"currency"`
	Livemode bool              `json:"livemode"`
	Metadata map[string]string `json:"metadata"`
}

func (r remoteJSON) toRemote() Remote {
	return Remote{ID: r.ID, Status: r.Status, Amount: r.Amount, Currency: r.Currency, Metadata: r.Metadata}
}

// ErrAmbiguous means more than one provider intent carries the same TEP intent id (should never happen
// because the TEP id is the Idempotency-Key); reconciliation must not guess.
var ErrAmbiguous = errors.New("stripe: more than one PaymentIntent for this intent_id")

// FindByIntentID looks a PaymentIntent up by metadata["intent_id"] (Search API). Search is eventually
// consistent (about a minute), so only call it for intents older than that. found=false when none exists.
func (c *Client) FindByIntentID(ctx context.Context, intentID string) (Remote, bool, error) {
	if intentID == "" || strings.ContainsAny(intentID, `'\`) {
		return Remote{}, false, errors.New("stripe: invalid intent id")
	}
	q := url.Values{}
	q.Set("query", "metadata['intent_id']:'"+intentID+"'")
	q.Set("limit", "2")
	var out struct {
		Data []remoteJSON `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/payment_intents/search?"+q.Encode(), nil, "", &out); err != nil {
		return Remote{}, false, err
	}
	switch len(out.Data) {
	case 0:
		return Remote{}, false, nil
	case 1:
		if out.Data[0].Livemode {
			return Remote{}, false, errors.New("stripe: refusing live-mode object")
		}
		if out.Data[0].Metadata["intent_id"] != intentID {
			return Remote{}, false, errors.New("stripe: search returned a different intent")
		}
		return out.Data[0].toRemote(), true, nil
	default:
		return Remote{}, false, ErrAmbiguous
	}
}

// Cancel cancels a PaymentIntent that can no longer be paid (abandoned). Idempotent via idemKey.
func (c *Client) Cancel(ctx context.Context, id, reason, idemKey string) (Remote, error) {
	if !validPIID(id) {
		return Remote{}, errors.New("stripe: invalid PaymentIntent id")
	}
	f := url.Values{}
	if reason != "" {
		f.Set("cancellation_reason", reason)
	}
	var out remoteJSON
	if err := c.do(ctx, http.MethodPost, "/v1/payment_intents/"+url.PathEscape(id)+"/cancel", strings.NewReader(f.Encode()), idemKey, &out); err != nil {
		return Remote{}, err
	}
	if out.Livemode {
		return Remote{}, errors.New("stripe: refusing live-mode object")
	}
	return out.toRemote(), nil
}

func (c *Client) do(ctx context.Context, method, path string, body io.Reader, idemKey string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.key, "")
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("stripe: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		return &StatusError{Code: resp.StatusCode, Message: e.Error.Message}
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("stripe: malformed response: %w", err)
	}
	return nil
}

// ErrNotFound is returned by Retrieve when Stripe has no such PaymentIntent.
var ErrNotFound = errors.New("stripe: PaymentIntent not found")

// Retrieve reads a PaymentIntent by its Stripe id (strongly consistent, unlike Search).
func (c *Client) Retrieve(ctx context.Context, id string) (Remote, error) {
	if !validPIID(id) {
		return Remote{}, errors.New("stripe: invalid PaymentIntent id")
	}
	var out remoteJSON
	if err := c.do(ctx, http.MethodGet, "/v1/payment_intents/"+id, nil, "", &out); err != nil {
		var se *StatusError
		if errors.As(err, &se) && se.Code == http.StatusNotFound {
			return Remote{}, ErrNotFound
		}
		return Remote{}, err
	}
	if out.Livemode {
		return Remote{}, errors.New("stripe: refusing live-mode object")
	}
	return out.toRemote(), nil
}

// validPIID accepts Stripe object ids only (letters, digits, underscore), so an id can never alter the URL path.
func validPIID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !(r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return true
}

// StatusError is a non-2xx answer from Stripe.
type StatusError struct {
	Code    int
	Message string
}

func (e *StatusError) Error() string { return fmt.Sprintf("stripe: status %d: %s", e.Code, e.Message) }
