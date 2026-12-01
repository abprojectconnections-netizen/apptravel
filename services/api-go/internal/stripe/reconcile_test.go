package stripe

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serve(t *testing.T, h http.HandlerFunc) *Client {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return New("sk_test_x", srv.URL)
}

func TestFindByIntentID(t *testing.T) {
	var gotQuery string
	calls := 0
	body := `{"data":[{"id":"pi_1","status":"succeeded","amount":150000,"currency":"thb","livemode":false,"metadata":{"intent_id":"tep_1"}}]}`
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotQuery = r.URL.Query().Get("query")
		if r.Method != "GET" || r.URL.Path != "/v1/payment_intents/search" {
			w.WriteHeader(404)
			return
		}
		_, _ = w.Write([]byte(body))
	})
	rm, ok, err := c.FindByIntentID(context.Background(), "tep_1")
	if err != nil || !ok || rm.ID != "pi_1" || rm.Status != "succeeded" || rm.Amount != 150000 || rm.Currency != "thb" {
		t.Fatal(rm, ok, err)
	}
	if gotQuery != "metadata['intent_id']:'tep_1'" {
		t.Fatalf("query %q", gotQuery)
	}

	body = `{"data":[]}`
	if _, ok, err := c.FindByIntentID(context.Background(), "tep_1"); ok || err != nil {
		t.Fatal("empty result", ok, err)
	}
	body = `{"data":[{"id":"a","metadata":{"intent_id":"tep_1"}},{"id":"b","metadata":{"intent_id":"tep_1"}}]}`
	if _, _, err := c.FindByIntentID(context.Background(), "tep_1"); !errors.Is(err, ErrAmbiguous) {
		t.Fatal("two results must be ambiguous", err)
	}
	body = `{"data":[{"id":"a","livemode":true,"metadata":{"intent_id":"tep_1"}}]}`
	if _, _, err := c.FindByIntentID(context.Background(), "tep_1"); err == nil {
		t.Fatal("live object accepted")
	}
	body = `{"data":[{"id":"a","metadata":{"intent_id":"tep_2"}}]}`
	if _, _, err := c.FindByIntentID(context.Background(), "tep_1"); err == nil {
		t.Fatal("foreign object accepted")
	}
	// no query injection through the id: rejected before any request is sent
	before := calls
	for _, bad := range []string{"", "x' OR status:'succeeded", `x\`} {
		if _, _, err := c.FindByIntentID(context.Background(), bad); err == nil {
			t.Errorf("id %q accepted", bad)
		}
	}
	if calls != before {
		t.Fatal("an unsafe id reached Stripe")
	}
}

func TestCancel(t *testing.T) {
	var path, idem, form string
	status := 200
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		path, idem = r.URL.Path, r.Header.Get("Idempotency-Key")
		_ = r.ParseForm()
		form = r.PostForm.Encode()
		w.WriteHeader(status)
		if status != 200 {
			_, _ = w.Write([]byte(`{"error":{"message":"cannot cancel: processing"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"pi_9","status":"canceled","amount":1,"currency":"thb","livemode":false}`))
	})
	rm, err := c.Cancel(context.Background(), "pi_9", "abandoned", "k1")
	if err != nil || rm.Status != "canceled" || path != "/v1/payment_intents/pi_9/cancel" || idem != "k1" || form != "cancellation_reason=abandoned" {
		t.Fatal(rm, err, path, idem, form)
	}
	status = 400
	if _, err := c.Cancel(context.Background(), "pi_9", "abandoned", "k2"); err == nil || !strings.Contains(err.Error(), "processing") {
		t.Fatal("refused cancel must surface", err)
	}
	for _, bad := range []string{"", "pi_1/../../v1/customers", "pi?x=1"} {
		if _, err := c.Cancel(context.Background(), bad, "", ""); err == nil {
			t.Errorf("id %q accepted", bad)
		}
	}
}

func TestRetrieve(t *testing.T) {
	calls, code := 0, 200
	body := `{"id":"pi_7","status":"processing","amount":5,"currency":"thb","livemode":false,"metadata":{"intent_id":"tep_7"}}`
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "GET" || r.URL.Path != "/v1/payment_intents/pi_7" {
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"error":{"message":"No such payment_intent"}}`))
			return
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	})
	rm, err := c.Retrieve(context.Background(), "pi_7")
	if err != nil || rm.Status != "processing" || rm.Metadata["intent_id"] != "tep_7" {
		t.Fatal(rm, err)
	}
	if _, err := c.Retrieve(context.Background(), "pi_missing"); !errors.Is(err, ErrNotFound) {
		t.Fatal("404 must be ErrNotFound", err)
	}
	code = 500
	var se *StatusError
	if _, err := c.Retrieve(context.Background(), "pi_7"); !errors.As(err, &se) || se.Code != 500 || errors.Is(err, ErrNotFound) {
		t.Fatal("500 must be a StatusError, not not-found", err)
	}
	code, body = 200, `{"id":"pi_7","livemode":true}`
	if _, err := c.Retrieve(context.Background(), "pi_7"); err == nil {
		t.Fatal("live object accepted")
	}
	before := calls
	for _, bad := range []string{"", "pi_1/../../v1/customers", "pi_1?expand=x", "pi_1#", strings.Repeat("a", 65)} {
		if _, err := c.Retrieve(context.Background(), bad); err == nil {
			t.Errorf("id %q accepted", bad)
		}
	}
	if calls != before {
		t.Fatal("an unsafe id reached Stripe")
	}
}
