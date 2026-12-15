package httpx

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func problemOf(t *testing.T, w *httptest.ResponseRecorder) Problem {
	t.Helper()
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("content type %q", ct)
	}
	var p Problem
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestWriteJSON(t *testing.T) {
	w := httptest.NewRecorder()
	WriteJSON(w, 201, map[string]any{"ok": true})
	if w.Code != 201 || w.Header().Get("Content-Type") != "application/json; charset=utf-8" || strings.TrimSpace(w.Body.String()) != `{"ok":true}` {
		t.Fatal(w.Code, w.Header(), w.Body.String())
	}
	w = httptest.NewRecorder()
	WriteJSON(w, 204, nil)
	if w.Code != 204 || w.Body.Len() != 0 {
		t.Fatal("nil body must write nothing", w.Body.String())
	}
}

func TestProblemHelpersCarryRequestID(t *testing.T) {
	var got []Problem
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/401":
			Unauthorized(w, r, "token expired")
		case "/404":
			NotFound(w, r)
		case "/422":
			Invalid(w, r, FieldError{Field: "email", Message: "required"})
		}
	}), slog.New(slog.NewTextHandler(io.Discard, nil)), false)
	for _, tc := range []struct {
		path   string
		status int
		code   string
	}{{"/401", 401, CodeUnauthenticated}, {"/404", 404, CodeNotFound}, {"/422", 422, CodeValidation}} {
		w := hit(h, tc.path, "1.1.1.1:1", "X-Request-Id", "req-abc")
		p := problemOf(t, w)
		if w.Code != tc.status || p.Status != tc.status || p.Code != tc.code || p.RequestID != "req-abc" || p.Type != "about:blank" {
			t.Fatalf("%s: %d %+v", tc.path, w.Code, p)
		}
		got = append(got, p)
	}
	if len(got[2].Errors) != 1 || got[2].Errors[0].Field != "email" {
		t.Fatalf("field errors lost: %+v", got[2])
	}
	if got[0].Detail != "token expired" {
		t.Fatal(got[0].Detail)
	}
}

func TestDecode(t *testing.T) {
	var v struct{ Name string }
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"name":"ok"}`))
	if err := Decode(r, &v); err != nil || v.Name != "ok" {
		t.Fatal(err, v)
	}
	r = httptest.NewRequest("POST", "/", strings.NewReader(`{"name":`))
	if err := Decode(r, &v); err == nil || err.Error() != "invalid JSON body" {
		t.Fatal("broken JSON accepted", err)
	}
	r = httptest.NewRequest("POST", "/", nil)
	r.Body = nil
	if err := Decode(r, &v); err == nil {
		t.Fatal("nil body accepted")
	}
	// bodies over 1 MiB are refused instead of being read into memory
	big := `{"name":"` + strings.Repeat("a", 1<<20) + `"}`
	r = httptest.NewRequest("POST", "/", strings.NewReader(big))
	if err := Decode(r, &v); err == nil {
		t.Fatal("oversized body accepted")
	}
}

func TestChainRequestID(t *testing.T) {
	var seen string
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = RequestID(r) }), slog.New(slog.NewTextHandler(io.Discard, nil)), false)

	w := hit(h, "/", "1.1.1.1:1", "X-Request-Id", "from-gateway-1")
	if seen != "from-gateway-1" || w.Header().Get("X-Request-Id") != "from-gateway-1" {
		t.Fatal("incoming id not propagated", seen)
	}
	hex16 := regexp.MustCompile(`^[0-9a-f]{16}$`)
	w = hit(h, "/", "1.1.1.1:1")
	if !hex16.MatchString(seen) || w.Header().Get("X-Request-Id") != seen {
		t.Fatal("no id generated", seen)
	}
	first := seen
	hit(h, "/", "1.1.1.1:1")
	if seen == first {
		t.Fatal("generated ids must differ")
	}
	// over-long ids (log injection / bloat) are replaced, not echoed
	hit(h, "/", "1.1.1.1:1", "X-Request-Id", strings.Repeat("x", 65))
	if !hex16.MatchString(seen) {
		t.Fatal("over-long id accepted", len(seen))
	}
	if RequestID(httptest.NewRequest("GET", "/", nil)) != "" {
		t.Fatal("request without middleware must have no id")
	}
}

func TestRecovererHidesPanicDetails(t *testing.T) {
	var logs bytes.Buffer
	h := Chain(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("db password=hunter2") }),
		slog.New(slog.NewTextHandler(&logs, nil)), false)
	w := hit(h, "/boom", "1.1.1.1:1", "X-Request-Id", "rid-9")
	p := problemOf(t, w)
	if w.Code != 500 || p.Code != CodeInternal || p.RequestID != "rid-9" {
		t.Fatalf("%d %+v", w.Code, p)
	}
	if strings.Contains(w.Body.String(), "hunter2") {
		t.Fatal("panic value leaked to the client")
	}
	if !strings.Contains(logs.String(), "panic") || !strings.Contains(logs.String(), "rid-9") {
		t.Fatal("panic not logged with request id:", logs.String())
	}
}

func TestAccessLogRecordsStatus(t *testing.T) {
	var logs bytes.Buffer
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(418) }),
		slog.New(slog.NewTextHandler(&logs, nil)), false)
	hit(h, "/teapot", "1.1.1.1:1", "X-Request-Id", "rid-1")
	for _, want := range []string{"method=GET", "path=/teapot", "status=418", "request_id=rid-1"} {
		if !strings.Contains(logs.String(), want) {
			t.Fatalf("access log missing %q: %s", want, logs.String())
		}
	}
	logs.Reset()
	h = Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("x")) }),
		slog.New(slog.NewTextHandler(&logs, nil)), false)
	hit(h, "/", "1.1.1.1:1")
	if !strings.Contains(logs.String(), "status=200") {
		t.Fatal("implicit 200 not logged:", logs.String())
	}
}

func TestCORSOnlyInDev(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true })
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))

	prod := Chain(next, quiet, false)
	if w := hit(prod, "/", "1.1.1.1:1"); w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("CORS enabled outside dev")
	}

	dev := Chain(next, quiet, true)
	called = false
	w := hit(dev, "/", "1.1.1.1:1")
	if w.Header().Get("Access-Control-Allow-Origin") != "*" || !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "Idempotency-Key") || !called {
		t.Fatal("dev CORS headers missing", w.Header())
	}
	called = false
	r := httptest.NewRequest(http.MethodOptions, "/v1/bookings", nil)
	rec := httptest.NewRecorder()
	dev.ServeHTTP(rec, r)
	if rec.Code != 204 || called {
		t.Fatal("preflight must be answered without calling the handler", rec.Code, called)
	}
}

func TestRateLimitPublicWrapper(t *testing.T) {
	h := RateLimit(http.HandlerFunc(ok), Limits{PerMinute: 1})
	if hit(h, "/v1/x", "9.9.9.9:1").Code != 200 || hit(h, "/v1/x", "9.9.9.9:1").Code != 429 {
		t.Fatal("RateLimit must enforce the per-minute limit")
	}
}

func TestClientIPFallbacks(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "unix-socket" // no port
	if ClientIP(r, false) != "unix-socket" {
		t.Fatal(ClientIP(r, false))
	}
	r.RemoteAddr = "10.0.0.1:5"
	r.Header.Set("X-Forwarded-For", "not-an-ip, 1.2.3.4")
	if ClientIP(r, true) != "10.0.0.1" {
		t.Fatal("invalid forwarded address must be ignored")
	}
}

func TestCORSAllowlist(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true })
	off := CORSAllowlist(next, nil)
	r0 := httptest.NewRequest(http.MethodGet, "/", nil)
	r0.Header.Set("Origin", "https://staging.example.com")
	w0 := httptest.NewRecorder()
	off.ServeHTTP(w0, r0)
	if w0.Header().Get("Access-Control-Allow-Origin") != "" || w0.Header().Get("Vary") != "" {
		t.Fatal("empty allowlist must leave responses unchanged")
	}
	h := CORSAllowlist(next, []string{"https://staging.example.com"})

	req := func(method, origin string, preflight bool) *httptest.ResponseRecorder {
		called = false
		r := httptest.NewRequest(method, "/v1/catalog/listings", nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if preflight {
			r.Header.Set("Access-Control-Request-Method", "POST")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	w := req(http.MethodGet, "https://staging.example.com", false)
	if w.Header().Get("Access-Control-Allow-Origin") != "https://staging.example.com" || !called {
		t.Fatal("allowed origin not echoed", w.Header())
	}
	if w.Header().Get("Vary") != "Origin" {
		t.Fatal("Vary: Origin missing (caches would mix origins)")
	}
	w = req(http.MethodGet, "https://evil.example", false)
	if w.Header().Get("Access-Control-Allow-Origin") != "" || !called {
		t.Fatal("unknown origin must get no CORS headers but still reach the handler", w.Header())
	}
	w = req(http.MethodGet, "", false)
	if w.Header().Get("Access-Control-Allow-Origin") != "" || !called {
		t.Fatal("same-origin / non-browser request changed")
	}
	w = req(http.MethodOptions, "https://staging.example.com", true)
	if w.Code != 204 || called {
		t.Fatal("preflight from allowed origin must be answered here", w.Code, called)
	}
	w = req(http.MethodOptions, "https://evil.example", true)
	if w.Header().Get("Access-Control-Allow-Origin") != "" || !called {
		t.Fatal("preflight from unknown origin must not be approved")
	}
}
