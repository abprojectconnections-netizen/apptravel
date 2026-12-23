// Package config loads and validates process configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/Bas-travel/tep/services/api-go/internal/stripe"
)

const PlaceholderJWTSecret = "change-me-dev-only-secret-change-me"
const PlaceholderWebhookSecret = "change-me-dev-webhook-secret-change-me"

type Config struct {
	AppEnv      string // dev | beta | production
	HTTPAddr    string
	APIMode     string // mock | db
	JWTSecret   string
	MySQLDSN    string
	RedisAddr   string
	MockPayment bool
	// DemoDataset loads the full DEV/BETA demo dataset (20-30 rows per module) on top of the base demo accounts. Dev only.
	DemoDataset bool
	Version     string

	// WebhookSecret authenticates PSP callbacks (HMAC-SHA256). Empty disables the webhook endpoint.
	WebhookSecret string

	// Rate limiting (per client IP, per minute). 0 disables. TrustProxy reads X-Forwarded-For (only behind your own proxy).
	RateLimitPerMin, AuthRateLimitPerMin int
	TrustProxy                           bool

	// Stripe SANDBOX (test mode only). Empty StripeSecretKey disables Stripe; sk_live_ keys are rejected.
	StripeSecretKey, StripeWebhookSecret, StripeAPIBase string
	// PSPReconcileMinutes: how often pending Stripe intents are checked against Stripe (missed webhooks). 0 disables.
	PSPReconcileMinutes int

	// S3-compatible object storage (MinIO in DEV) for presigned uploads. S3Endpoint is the URL clients can reach.
	S3Endpoint, S3Bucket, S3Region, S3AccessKey, S3SecretKey string
	// S3InternalEndpoint is how the API itself reaches the store (Docker: http://minio:9000).
	// Defaults to S3Endpoint. Used to process uploads server-side (see /v1/media/finalize).
	S3InternalEndpoint string

	// CORSAllowedOrigins lists the browser origins (scheme://host[:port]) that may call the API outside dev,
	// e.g. the staging web build. Dev always answers CORS with "*". Comma-separated in CORS_ALLOWED_ORIGINS.
	CORSAllowedOrigins []string
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// validOrigin accepts exactly scheme://host[:port] (no path, query, wildcard or trailing slash).
func validOrigin(o string, requireHTTPS bool) bool {
	u, err := url.Parse(o)
	if err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || strings.Contains(o, "*") {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	return u.Scheme == "http" && !requireHTTPS
}

func getenv(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && v != "" {
		return v
	}
	return def
}

// devOff keeps rate limits off in dev (E2E/contract runs share one IP) unless explicitly configured.
func devOff(v string) string {
	if getenv("APP_ENV", "dev") == "dev" {
		return "0"
	}
	return v
}

func atoiDef(v string, def int) int {
	if n, err := strconv.Atoi(v); err == nil && n >= 0 {
		return n
	}
	return def
}

// Load reads configuration from environment variables with DEV-friendly defaults.
func Load() Config {
	return Config{
		AppEnv:      getenv("APP_ENV", "dev"),
		HTTPAddr:    getenv("HTTP_ADDR", ":8080"),
		APIMode:     getenv("API_MODE", "mock"),
		JWTSecret:   getenv("JWT_SECRET", PlaceholderJWTSecret),
		MySQLDSN:    getenv("MYSQL_DSN", ""),
		RedisAddr:   getenv("REDIS_ADDR", ""),
		MockPayment: getenv("MOCK_PAYMENT", "true") == "true",
		DemoDataset: getenv("DEMO_DATASET", "true") == "true",
		Version:     getenv("APP_VERSION", "0.1.0-sprint1"),

		WebhookSecret: getenv("WEBHOOK_SECRET", ""),

		PSPReconcileMinutes: atoiDef(getenv("PSP_RECONCILE_MINUTES", "5"), 5),
		RateLimitPerMin:     atoiDef(getenv("RATE_LIMIT_PER_MIN", devOff("600")), 600),
		AuthRateLimitPerMin: atoiDef(getenv("AUTH_RATE_LIMIT_PER_MIN", devOff("20")), 20),
		TrustProxy:          getenv("TRUST_PROXY", "false") == "true",
		StripeSecretKey:     getenv("STRIPE_SECRET_KEY", ""),
		StripeWebhookSecret: getenv("STRIPE_WEBHOOK_SECRET", ""),
		StripeAPIBase:       getenv("STRIPE_API_BASE", ""),
		S3Endpoint:          getenv("S3_ENDPOINT", ""),
		S3Bucket:            getenv("S3_BUCKET", "tep-media"),
		S3Region:            getenv("S3_REGION", "us-east-1"),
		S3AccessKey:         getenv("S3_ACCESS_KEY", ""),
		S3SecretKey:         getenv("S3_SECRET_KEY", ""),
		S3InternalEndpoint:  getenv("S3_INTERNAL_ENDPOINT", getenv("S3_ENDPOINT", "")),
		CORSAllowedOrigins:  splitList(getenv("CORS_ALLOWED_ORIGINS", "")),
	}
}

// Validate implements the startup rules in docs/architecture/environment-strategy.md.
func (c Config) Validate() error {
	var errs []error
	switch c.AppEnv {
	case "dev", "beta", "production":
	default:
		errs = append(errs, fmt.Errorf("APP_ENV must be dev|beta|production, got %q", c.AppEnv))
	}
	if c.APIMode == "db" && c.MySQLDSN == "" {
		errs = append(errs, errors.New("API_MODE=db requires MYSQL_DSN"))
	}
	if c.APIMode != "mock" && c.APIMode != "db" {
		errs = append(errs, fmt.Errorf("API_MODE must be mock|db, got %q", c.APIMode))
	}
	if strings.Contains(c.JWTSecret, "__GENERATE__") {
		errs = append(errs, errors.New("JWT_SECRET is still the template value __GENERATE__; run scripts/setup-env.ps1 (or .sh) to create .env"))
	} else if len(c.JWTSecret) < 32 {
		errs = append(errs, errors.New("JWT_SECRET must be at least 32 characters"))
	}
	if c.AppEnv != "dev" && c.JWTSecret == PlaceholderJWTSecret {
		errs = append(errs, errors.New("JWT_SECRET is the default placeholder; set a real secret outside dev"))
	}
	if c.WebhookSecret != "" && len(c.WebhookSecret) < 32 {
		errs = append(errs, errors.New("WEBHOOK_SECRET must be at least 32 characters"))
	}
	if c.AppEnv != "dev" && c.WebhookSecret == PlaceholderWebhookSecret {
		errs = append(errs, errors.New("WEBHOOK_SECRET is the default placeholder; set a real secret outside dev"))
	}
	if err := stripe.ValidateKeys(c.StripeSecretKey, c.StripeWebhookSecret); err != nil {
		errs = append(errs, err)
	}
	if (c.S3AccessKey == "") != (c.S3SecretKey == "") {
		errs = append(errs, errors.New("S3_ACCESS_KEY and S3_SECRET_KEY must be set together"))
	}
	for _, o := range c.CORSAllowedOrigins {
		if !validOrigin(o, c.AppEnv != "dev") {
			errs = append(errs, fmt.Errorf("CORS_ALLOWED_ORIGINS entry %q must be scheme://host[:port] (https outside dev, no path or wildcard)", o))
		}
	}
	if c.AppEnv == "production" {
		if !c.MockPayment && c.WebhookSecret == "" {
			errs = append(errs, errors.New("WEBHOOK_SECRET is required in production (payment confirmations arrive by webhook)"))
		}
		if c.MockPayment {
			errs = append(errs, errors.New("MOCK_PAYMENT must be false in production"))
		}
		if c.APIMode == "mock" {
			errs = append(errs, errors.New("API_MODE=mock is not allowed in production"))
		}
		if !strings.Contains(c.MySQLDSN, "tls=") {
			errs = append(errs, errors.New("MYSQL_DSN must enable TLS (tls=true) in production"))
		}
	}
	return errors.Join(errs...)
}
