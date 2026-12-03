package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bas-travel/tep/services/api-go/internal/config"
)

// fakeStripe is a stateful test-mode Stripe: create, search by metadata.intent_id, cancel.
type fakeStripe struct {
	mu      sync.Mutex
	byTEP   map[string]map[string]any // TEP intent id -> PaymentIntent object
	n       int
	cancels []string
	failAll bool
	// cancelStatus overrides the status a successful cancel reports (defensive check in the reconciler).
	cancelStatus        string
	searches, retrieves int
	// afterLookup runs after a search/retrieve response is written (simulates the customer acting in between).
	afterLookup func(o map[string]any)
}

func newFakeStripe(t *testing.T) (*fakeStripe, *httptest.Server) {
	f := &fakeStripe{byTEP: map[string]map[string]any{}}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fakeStripe) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, _, ok := r.BasicAuth(); !ok || !strings.HasPrefix(u, "sk_test_") {
		w.WriteHeader(401)
		return
	}
	if f.failAll {
		w.WriteHeader(500)
		_, _ = w.Write([]byte(`{"error":{"message":"boom"}}`))
		return
	}
	switch {
	case r.Method == "POST" && r.URL.Path == "/v1/payment_intents":
		_ = r.ParseForm()
		f.n++
		id := "pi_" + strconv.Itoa(f.n)
		amt, _ := strconv.ParseInt(r.PostForm.Get("amount"), 10, 64)
		tep := r.PostForm.Get("metadata[intent_id]")
		f.byTEP[tep] = map[string]any{"id": id, "status": "requires_payment_method", "amount": amt, "currency": r.PostForm.Get("currency"),
			"livemode": false, "metadata": map[string]string{"intent_id": tep}, "client_secret": id + "_secret"}
		_ = json.NewEncoder(w).Encode(f.byTEP[tep])
	case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/v1/payment_intents/") && r.URL.Path != "/v1/payment_intents/search":
		f.retrieves++
		id := strings.TrimPrefix(r.URL.Path, "/v1/payment_intents/")
		for _, o := range f.byTEP {
			if o["id"] == id {
				_ = json.NewEncoder(w).Encode(o)
				if f.afterLookup != nil {
					f.afterLookup(o)
				}
				return
			}
		}
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"error":{"message":"No such payment_intent"}}`))
	case r.Method == "GET" && r.URL.Path == "/v1/payment_intents/search":
		f.searches++
		q := r.URL.Query().Get("query") // metadata['intent_id']:'<id>'
		tep := strings.TrimSuffix(strings.TrimPrefix(q, "metadata['intent_id']:'"), "'")
		data := []any{}
		o, ok := f.byTEP[tep]
		if ok {
			data = append(data, o)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
		if ok && f.afterLookup != nil {
			f.afterLookup(o)
		}
	case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/cancel"):
		id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/payment_intents/"), "/cancel")
		for _, o := range f.byTEP {
			if o["id"] == id {
				if st := o["status"].(string); st == "succeeded" || st == "processing" {
					w.WriteHeader(400)
					_, _ = w.Write([]byte(`{"error":{"message":"You cannot cancel this PaymentIntent because it has a status of ` + st + `."}}`))
					return
				}
				o["status"] = "canceled"
				if f.cancelStatus != "" {
					o["status"] = f.cancelStatus
				}
				f.cancels = append(f.cancels, id)
				_ = json.NewEncoder(w).Encode(o)
				return
			}
		}
		w.WriteHeader(404)
	default:
		w.WriteHeader(404)
	}
}

func (f *fakeStripe) set(tep string, fn func(o map[string]any)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f.byTEP[tep])
}

func newStripeEnv(t *testing.T) (*env, *fakeStripe) {
	f, srv := newFakeStripe(t)
	e := newEnvCfg(t, nil, func(c *config.Config) {
		c.MockPayment, c.StripeSecretKey, c.StripeWebhookSecret, c.StripeAPIBase = true, "sk_test_abc", stripeWH, srv.URL
	})
	return e, f
}

// intentKeySeq makes every test Idempotency-Key unique. time.Now().UnixNano() is not: on Windows the clock is
// coarse, two intents opened back to back got the same key and the server (correctly) replayed the first one.
var intentKeySeq atomic.Int64

// newPaidIntent books listing 6 and opens a card intent; returns booking id and intent id.
func (e *env) newCardIntent(tok string) (float64, string) {
	e.t.Helper()
	_, b, _ := e.do("POST", "/v1/bookings", tok, map[string]any{"lines": []any{map[string]any{"listingId": 6, "quantity": 1}}})
	code, pi, _ := e.do("POST", "/v1/payments/intents", tok, map[string]any{"bookingId": b["id"], "method": "card"}, "Idempotency-Key", "k-"+strconv.FormatInt(intentKeySeq.Add(1), 10))
	if code != 201 {
		e.t.Fatalf("intent %d %v", code, pi)
	}
	return b["id"].(float64), pi["id"].(string)
}

func (e *env) intentStatus(tok, id string) string {
	_, m, _ := e.do("GET", "/v1/payments/intents/"+id, tok, nil)
	s, _ := m["status"].(string)
	return s
}

func (e *env) bookingStatus(tok string, id float64) string {
	_, m, _ := e.do("GET", "/v1/bookings/"+itoa(id), tok, nil)
	s, _ := m["status"].(string)
	return s
}

func issueKinds(r PSPReconcileReport) map[string]string {
	out := map[string]string{}
	for _, i := range r.Issues {
		out[i.IntentID] = i.Kind
	}
	return out
}

func TestPSPReconcileRepairsMissedWebhooks(t *testing.T) {
	e, f := newStripeEnv(t)
	tok := e.login()
	paidB, paid := e.newCardIntent(tok)
	_, wrongAmt := e.newCardIntent(tok)
	_, canceled := e.newCardIntent(tok)
	_, open := e.newCardIntent(tok)
	_, missing := e.newCardIntent(tok)
	_, racing := e.newCardIntent(tok)

	// what happened at Stripe while every webhook was lost
	f.set(paid, func(o map[string]any) { o["status"] = "succeeded" })
	f.set(wrongAmt, func(o map[string]any) { o["status"] = "succeeded"; o["amount"] = o["amount"].(int64) - 100 })
	f.set(canceled, func(o map[string]any) { o["status"] = "canceled" })
	f.set(racing, func(o map[string]any) { o["status"] = "processing" })
	f.mu.Lock()
	delete(f.byTEP, missing)
	f.mu.Unlock()

	// too young (5 min, webhook may still come): nothing is checked yet
	e.now = e.now.Add(5 * time.Minute)
	if r, err := e.s.ReconcilePSP(context.Background()); err != nil || r.Checked != 0 {
		t.Fatalf("young intents checked: %+v %v", r, err)
	}

	e.now = e.now.Add(6 * time.Minute)
	_, fresh := e.newCardIntent(tok) // created "now": must be skipped
	r, err := e.s.ReconcilePSP(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Checked != 6 || r.Succeeded != 1 || r.Failed != 1 || r.Abandoned != 0 || r.StillOpen != 2 {
		t.Fatalf("report %+v", r)
	}
	k := issueKinds(r)
	if k[wrongAmt] != "amount_mismatch" || k[missing] != "missing_at_provider" || len(k) != 2 {
		t.Fatalf("issues %v", r.Issues)
	}
	if e.intentStatus(tok, paid) != "succeeded" || e.bookingStatus(tok, paidB) != "confirmed" {
		t.Fatal("paid intent not applied")
	}
	if e.intentStatus(tok, canceled) != "failed" {
		t.Fatal("canceled intent not failed")
	}
	for _, id := range []string{wrongAmt, open, missing, racing, fresh} {
		if s := e.intentStatus(tok, id); s != "pending" {
			t.Fatalf("%s must stay pending, is %s", id, s)
		}
	}

	// the late webhook for the already-repaired intent is harmless
	if c, m := e.stripeEvent("evt_late", "payment_intent.succeeded", f.byTEP[paid]["amount"].(int64), paid, false, true); c != 200 || m["duplicate"] != false {
		t.Fatal(c, m)
	}
	if e.bookingStatus(tok, paidB) != "confirmed" {
		t.Fatal("late webhook changed the booking")
	}

	// a second run changes nothing that was already settled
	r2, _ := e.s.ReconcilePSP(context.Background())
	if r2.Succeeded != 0 || r2.Failed != 0 {
		t.Fatalf("second run re-applied: %+v", r2)
	}

	// after 24h: the unpaid one is cancelled at Stripe; the processing one cannot be and stays pending
	e.now = e.now.Add(25 * time.Hour)
	f.set(racing, func(o map[string]any) { o["status"] = "requires_action" })
	tok = e.login() // the access token from 25h ago has expired
	r3, _ := e.s.ReconcilePSP(context.Background())
	if r3.Abandoned != 3 { // open, fresh, racing (requires_action)
		t.Fatalf("abandon run %+v", r3)
	}
	if e.intentStatus(tok, open) != "failed" || len(f.cancels) != 3 {
		t.Fatalf("abandoned intent not cancelled: %v", f.cancels)
	}
}

func TestPSPReconcileNeverCancelsAPaymentInFlight(t *testing.T) {
	e, f := newStripeEnv(t)
	tok := e.login()
	_, id := e.newCardIntent(tok)
	f.set(id, func(o map[string]any) { o["status"] = "requires_action" })
	e.now = e.now.Add(25 * time.Hour)
	// the customer completes 3-D Secure between our search and our cancel: Stripe refuses the cancel
	f.afterLookup = func(o map[string]any) { o["status"] = "processing" }
	tok = e.login() // the access token from 25h ago has expired
	r, _ := e.s.ReconcilePSP(context.Background())
	if r.Abandoned != 0 || issueKinds(r)[id] != "provider_error" || e.intentStatus(tok, id) != "pending" || len(f.cancels) != 0 {
		t.Fatalf("in-flight payment cancelled: %+v cancels=%v", r, f.cancels)
	}
	// it then succeeds; the next run confirms it
	f.afterLookup = nil
	f.set(id, func(o map[string]any) { o["status"] = "succeeded" })
	if r, _ := e.s.ReconcilePSP(context.Background()); r.Succeeded != 1 || e.intentStatus(tok, id) != "succeeded" {
		t.Fatalf("follow-up run: %+v", r)
	}
}

func TestPSPReconcileProviderDownAndDisabled(t *testing.T) {
	e, f := newStripeEnv(t)
	tok := e.login()
	_, id := e.newCardIntent(tok)
	f.failAll = true
	e.now = e.now.Add(11 * time.Minute)
	r, err := e.s.ReconcilePSP(context.Background())
	if err != nil || issueKinds(r)[id] != "provider_error" || e.intentStatus(tok, id) != "pending" {
		t.Fatalf("provider down: %+v %v", r, err)
	}

	off := newEnv(t, nil) // no Stripe configured
	if _, err := off.s.ReconcilePSP(context.Background()); err == nil {
		t.Fatal("reconcile without Stripe must fail")
	}
	done := make(chan struct{})
	go func() { off.s.RunPSPReconciler(context.Background(), time.Millisecond); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker must not start without Stripe")
	}
	admin := off.loginAs("admin@tep.dev")
	if c, _, _ := off.do("POST", "/admin/v1/payments/psp-reconcile", admin, nil); c != 409 {
		t.Fatalf("disabled endpoint: %d", c)
	}
}

func TestPSPReconcileAdminEndpoint(t *testing.T) {
	e, f := newStripeEnv(t)
	tok := e.login()
	_, id := e.newCardIntent(tok)
	f.set(id, func(o map[string]any) { o["status"] = "succeeded" })
	e.now = e.now.Add(11 * time.Minute)
	for _, who := range []string{"", tok, e.loginAs("staff@tep.dev")} {
		if c, _, _ := e.do("POST", "/admin/v1/payments/psp-reconcile", who, nil); c != 401 && c != 403 {
			t.Fatalf("non-admin allowed: %d", c)
		}
	}
	if e.intentStatus(tok, id) != "pending" {
		t.Fatal("rejected call had an effect")
	}
	admin := e.loginAs("admin@tep.dev")
	c, m, _ := e.do("POST", "/admin/v1/payments/psp-reconcile", admin, nil)
	if c != 200 || m["checked"].(float64) != 1 || m["succeeded"].(float64) != 1 {
		t.Fatalf("admin run %d %v", c, m)
	}
	_, a, _ := e.do("GET", "/admin/v1/audit-logs?action=admin.payment.psp_reconcile", admin, nil)
	if !strings.Contains(toJSONStr(a), "admin.payment.psp_reconcile") {
		t.Fatalf("not audited: %v", a)
	}
}

func toJSONStr(v any) string { b, _ := json.Marshal(v); return string(b) }

// A webhook that lands between the Stripe lookup and our update wins; nothing is applied or counted twice.
func TestPSPReconcileLosesRaceToWebhook(t *testing.T) {
	e, f := newStripeEnv(t)
	tok := e.login()
	b, id := e.newCardIntent(tok)
	f.set(id, func(o map[string]any) { o["status"] = "succeeded" })
	e.now = e.now.Add(11 * time.Minute)
	amount := f.byTEP[id]["amount"].(int64)
	f.afterLookup = func(map[string]any) {
		f.mu.Unlock() // stripeEvent does not touch the fake, but release while the API works
		defer f.mu.Lock()
		if c, _ := e.stripeEvent("evt_race", "payment_intent.succeeded", amount, id, false, true); c != 200 {
			t.Errorf("webhook %d", c)
		}
	}
	r, _ := e.s.ReconcilePSP(context.Background())
	if r.Succeeded != 0 || len(r.Issues) != 0 {
		t.Fatalf("reconciler re-applied a webhook outcome: %+v", r)
	}
	if e.bookingStatus(tok, b) != "confirmed" {
		t.Fatal("booking not confirmed")
	}
}

// If Stripe ever answered a cancel with anything but "canceled", the intent must stay pending.
func TestPSPReconcileRequiresConfirmedCancel(t *testing.T) {
	e, f := newStripeEnv(t)
	tok := e.login()
	_, id := e.newCardIntent(tok)
	f.cancelStatus = "requires_action"
	e.now = e.now.Add(25 * time.Hour)
	tok = e.login()
	r, _ := e.s.ReconcilePSP(context.Background())
	if r.Abandoned != 0 || e.intentStatus(tok, id) != "pending" {
		t.Fatalf("unconfirmed cancel applied: %+v", r)
	}
}

// New intents carry the Stripe id (0008) and are read directly; rows without it fall back to Search.
func TestPSPReconcileUsesStoredProviderID(t *testing.T) {
	e, f := newStripeEnv(t)
	tok := e.login()
	_, id := e.newCardIntent(tok)
	var stored *intentRec
	_ = e.s.repo.Tx(context.Background(), func(tx Tx) (err error) { stored, err = tx.GetIntent(id, false); return })
	if stored.ProviderRef != f.byTEP[id]["id"] {
		t.Fatalf("provider id not stored: %q", stored.ProviderRef)
	}
	f.set(id, func(o map[string]any) { o["status"] = "succeeded" })
	e.now = e.now.Add(11 * time.Minute)
	if r, _ := e.s.ReconcilePSP(context.Background()); r.Succeeded != 1 || f.retrieves != 1 || f.searches != 0 {
		t.Fatalf("direct read expected: %+v retrieves=%d searches=%d", r, f.retrieves, f.searches)
	}

	// legacy row (no provider id) -> search
	legacy := *stored
	legacy.ProviderRef, legacy.Status = "", "pending"
	if _, ok, err := e.s.lookup(context.Background(), &legacy); !ok || err != nil || f.searches != 1 {
		t.Fatalf("legacy fallback: ok=%v err=%v searches=%d", ok, err, f.searches)
	}
	// stored id that points at another intent's object -> ambiguous, never applied
	other := legacy
	other.ID, other.ProviderRef = "pi_someone_else", stored.ProviderRef
	if _, _, err := e.s.lookup(context.Background(), &other); err == nil {
		t.Fatal("object of another intent accepted")
	}
	// stored id unknown to Stripe -> missing
	gone := legacy
	gone.ProviderRef = "pi_404"
	if _, ok, err := e.s.lookup(context.Background(), &gone); ok || err != nil {
		t.Fatalf("missing object: ok=%v err=%v", ok, err)
	}
}
