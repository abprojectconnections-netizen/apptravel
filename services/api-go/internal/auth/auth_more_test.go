package auth

import (
	"encoding/base64"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// forge builds a correctly signed token from an arbitrary header/body (as an attacker holding the secret
// could not, but useful to prove that each later check stands on its own).
func forge(hdr, body string) string {
	data := b64.EncodeToString([]byte(hdr)) + "." + b64.EncodeToString([]byte(body))
	return data + "." + sign(secret, data)
}

func TestParseJWTRejectsMalformed(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	exp := now.Add(time.Minute).Unix()
	good := forge(`{"alg":"HS256","typ":"JWT"}`, `{"sub":1,"role":"admin","exp":`+strconv.FormatInt(exp, 10)+`}`)
	if c, err := ParseJWT(secret, good, now); err != nil || c.Sub != 1 || c.Role != "admin" {
		t.Fatal("control token rejected", err)
	}
	cases := map[string]string{
		"empty":          "",
		"two parts":      "a.b",
		"four parts":     good + ".x",
		"header not b64": "%%%." + strings.SplitN(good, ".", 2)[1],
		"alg none":       forge(`{"alg":"none"}`, `{"sub":1,"role":"admin","exp":`+strconv.FormatInt(exp, 10)+`}`),
		"body not json":  forge(`{"alg":"HS256"}`, `not-json`),
		"body not b64":   func() string { p := strings.Split(good, "."); d := p[0] + ".%%%"; return d + "." + sign(secret, d) }(),
		"unsigned":       strings.Join(strings.Split(good, ".")[:2], ".") + ".",
		"expires now":    forge(`{"alg":"HS256"}`, `{"sub":1,"exp":`+strconv.FormatInt(now.Unix(), 10)+`}`),
		"signature swapped": func() string {
			other := forge(`{"alg":"HS256"}`, `{"sub":2,"role":"traveler","exp":`+strconv.FormatInt(exp, 10)+`}`)
			return strings.Join(strings.Split(good, ".")[:2], ".") + "." + strings.Split(other, ".")[2]
		}(),
	}
	for name, tok := range cases {
		if _, err := ParseJWT(secret, tok, now); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestIssueJWTClaims(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	tok, err := IssueJWT(secret, 42, "partner", now)
	if err != nil {
		t.Fatal(err)
	}
	c, err := ParseJWT(secret, tok, now)
	if err != nil || c.Iat != now.Unix() || c.Exp != now.Add(AccessTTL).Unix() {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := ParseJWT(secret, tok, now.Add(AccessTTL-time.Second)); err != nil {
		t.Fatal("valid until just before expiry", err)
	}
}

func TestPasswordHashFormat(t *testing.T) {
	a, _ := HashPassword("same")
	b, _ := HashPassword("same")
	if a == b {
		t.Fatal("salt must make hashes differ")
	}
	if !regexp.MustCompile(`^pbkdf2\$120000\$[0-9a-f]{32}\$[0-9a-f]{64}$`).MatchString(a) {
		t.Fatal("unexpected format", a)
	}
	if strings.Contains(a, "same") {
		t.Fatal("plaintext in hash")
	}
}

func TestCheckPasswordRejectsMalformed(t *testing.T) {
	h, _ := HashPassword("pw")
	p := strings.Split(h, "$")
	for name, enc := range map[string]string{
		"empty":        "",
		"wrong scheme": "bcrypt$" + strings.Join(p[1:], "$"),
		"missing part": strings.Join(p[:3], "$"),
		"iter not int": "pbkdf2$abc$" + p[2] + "$" + p[3],
		"salt not hex": "pbkdf2$" + p[1] + "$zz$" + p[3],
		"key not hex":  "pbkdf2$" + p[1] + "$" + p[2] + "$zz",
		"zero iter":    "pbkdf2$0$" + p[2] + "$" + p[3],
		"other key":    "pbkdf2$" + p[1] + "$" + p[2] + "$" + strings.Repeat("0", 64),
	} {
		if CheckPassword("pw", enc) {
			t.Errorf("%s: accepted", name)
		}
	}
	if !CheckPassword("pw", h) {
		t.Fatal("control failed")
	}
}

func TestNewOpaqueToken(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		tok := NewOpaqueToken()
		raw, err := base64.RawURLEncoding.DecodeString(tok)
		if err != nil || len(raw) != 32 || strings.ContainsAny(tok, "+/=") {
			t.Fatalf("not a 256-bit URL-safe token: %q", tok)
		}
		if seen[tok] {
			t.Fatal("duplicate token")
		}
		seen[tok] = true
	}
}
