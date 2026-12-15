package config

import (
	"strings"
	"testing"
)

func valid() Config {
	return Config{AppEnv: "dev", APIMode: "mock", JWTSecret: PlaceholderJWTSecret, MockPayment: true}
}

func TestDevDefaultsValid(t *testing.T) {
	if err := valid().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPlaceholderSecretRejectedOutsideDev(t *testing.T) {
	c := valid()
	c.AppEnv = "beta"
	if c.Validate() == nil {
		t.Fatal("expected error for placeholder secret in beta")
	}
}

func TestProductionRules(t *testing.T) {
	c := Config{AppEnv: "production", APIMode: "db", JWTSecret: "0123456789abcdef0123456789abcdef", MockPayment: true, MySQLDSN: "u:p@tcp(h)/db"}
	if c.Validate() == nil {
		t.Fatal("expected errors: mock payment + no TLS")
	}
	c.MockPayment = false
	c.MySQLDSN += "?tls=true"
	if c.Validate() == nil {
		t.Fatal("expected error: real payments need WEBHOOK_SECRET")
	}
	c.WebhookSecret = "0123456789abcdef0123456789abcdef"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestDBModeNeedsDSN(t *testing.T) {
	c := valid()
	c.APIMode = "db"
	if c.Validate() == nil {
		t.Fatal("expected error: API_MODE=db without MYSQL_DSN")
	}
}

func TestWebhookSecretRules(t *testing.T) {
	c := valid()
	c.WebhookSecret = "short"
	if c.Validate() == nil {
		t.Fatal("expected error: secret shorter than 32")
	}
	c = valid()
	c.AppEnv, c.JWTSecret, c.WebhookSecret = "beta", "0123456789abcdef0123456789abcdef", PlaceholderWebhookSecret
	if c.Validate() == nil {
		t.Fatal("expected error: placeholder webhook secret outside dev")
	}
}

func TestShortSecret(t *testing.T) {
	c := valid()
	c.JWTSecret = "short"
	if c.Validate() == nil {
		t.Fatal("expected error")
	}
}

func TestTemplatePlaceholderIsRejectedWithHint(t *testing.T) {
	c := valid()
	c.JWTSecret = "__GENERATE__"
	err := c.Validate()
	if err == nil || !strings.Contains(err.Error(), "setup-env") {
		t.Fatalf("expected hint to run setup-env, got %v", err)
	}
}

func TestStripeKeysAreTestModeOnly(t *testing.T) {
	c := valid()
	c.StripeSecretKey, c.StripeWebhookSecret = "sk_live_abc", "whsec_x"
	if c.Validate() == nil {
		t.Fatal("live key must be rejected")
	}
	c.StripeSecretKey, c.StripeWebhookSecret = "sk_test_abc", ""
	if c.Validate() == nil {
		t.Fatal("webhook secret required with a key")
	}
	c.StripeWebhookSecret = "whsec_x"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestRateLimitDefaults(t *testing.T) {
	t.Setenv("APP_ENV", "dev")
	if c := Load(); c.RateLimitPerMin != 0 || c.AuthRateLimitPerMin != 0 {
		t.Fatal("dev must default to no rate limiting", c.RateLimitPerMin, c.AuthRateLimitPerMin)
	}
	t.Setenv("APP_ENV", "beta")
	if c := Load(); c.RateLimitPerMin != 600 || c.AuthRateLimitPerMin != 20 {
		t.Fatal("non-dev defaults", c.RateLimitPerMin, c.AuthRateLimitPerMin)
	}
	t.Setenv("AUTH_RATE_LIMIT_PER_MIN", "5")
	if Load().AuthRateLimitPerMin != 5 {
		t.Fatal("override")
	}
}

func TestCORSAllowedOrigins(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", " https://staging.example.com , https://web.example.com:8443,")
	c := Load()
	if len(c.CORSAllowedOrigins) != 2 || c.CORSAllowedOrigins[0] != "https://staging.example.com" || c.CORSAllowedOrigins[1] != "https://web.example.com:8443" {
		t.Fatalf("parsed %q", c.CORSAllowedOrigins)
	}
	base := Load()
	base.JWTSecret = "0123456789abcdef0123456789abcdef-staging"
	base.AppEnv = "beta"
	for _, bad := range []string{"*", "https://*.example.com", "https://staging.example.com/", "https://staging.example.com/app", "staging.example.com", "http://staging.example.com", "https://u:p@staging.example.com"} {
		c := base
		c.CORSAllowedOrigins = []string{bad}
		if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "CORS_ALLOWED_ORIGINS") {
			t.Errorf("%q accepted in beta: %v", bad, err)
		}
	}
	c = base
	c.CORSAllowedOrigins = []string{"https://staging.example.com"}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	c.AppEnv = "dev"
	c.CORSAllowedOrigins = []string{"http://localhost:5000"}
	if err := c.Validate(); err != nil {
		t.Fatal("http origin should be fine in dev:", err)
	}
}
