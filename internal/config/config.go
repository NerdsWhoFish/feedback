package config

import (
	"encoding/base64"
	"errors"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	FeatureDelivery                                             FeatureDelivery
	BugDelivery                                                 BugDelivery
	Address, BaseURL, DatabaseURL, Environment                  string
	OIDCIssuer, OIDCClientID, OIDCClientSecret, OIDCRedirectURL string
	OIDCAuthURL, OIDCTokenURL, OIDCUserInfoURL, OIDCJWKSURL     string
	AdminEmails                                                 map[string]bool
	CookieSecure                                                bool
	SessionTTL                                                  time.Duration
	KeyRPM                                                      int
	WebhookKey                                                  []byte
	FaroURL                                                     string
	MetricsAddress, ResendAPIKey, EmailFrom                     string
	WebhookURL, WebhookSecret                                   string
	WebhookHeaders                                              map[string]string
	FeedbackCatalogKey                                          string
	FeedbackProducts                                            []FeedbackProduct
}

func Load() (Config, error) {
	c := Config{Address: env("HTTP_ADDR", ":8080"), BaseURL: env("BASE_URL", "http://localhost:8080"), DatabaseURL: os.Getenv("DATABASE_URL"), Environment: env("ENVIRONMENT", "local"),
		OIDCIssuer: os.Getenv("OIDC_ISSUER"), OIDCClientID: os.Getenv("OIDC_CLIENT_ID"), OIDCClientSecret: os.Getenv("OIDC_CLIENT_SECRET"), OIDCRedirectURL: os.Getenv("OIDC_REDIRECT_URL"),
		OIDCAuthURL: os.Getenv("OIDC_AUTH_URL"), OIDCTokenURL: os.Getenv("OIDC_TOKEN_URL"), OIDCUserInfoURL: os.Getenv("OIDC_USERINFO_URL"), OIDCJWKSURL: os.Getenv("OIDC_JWKS_URL"),
		AdminEmails: map[string]bool{}, SessionTTL: 12 * time.Hour, KeyRPM: 120, FaroURL: os.Getenv("FARO_COLLECTOR_URL")}
	c.MetricsAddress = os.Getenv("METRICS_ADDR")
	c.ResendAPIKey = os.Getenv("RESEND_API_KEY")
	c.EmailFrom = os.Getenv("EMAIL_FROM")
	c.WebhookURL = os.Getenv("WEBHOOK_URL")
	c.WebhookSecret = os.Getenv("WEBHOOK_SECRET")
	headers, err := ParseWebhookHeaders(os.Getenv("WEBHOOK_HEADERS"))
	if err != nil {
		return c, err
	}
	if authorization := os.Getenv("WEBHOOK_AUTHORIZATION"); authorization != "" {
		if _, exists := headers["Authorization"]; exists {
			return c, errors.New("WEBHOOK_AUTHORIZATION conflicts with WEBHOOK_HEADERS")
		}
		if headers == nil {
			headers = map[string]string{}
		}
		if err := addWebhookHeader(headers, "Authorization", authorization); err != nil {
			return c, errors.New("WEBHOOK_AUTHORIZATION has an invalid value or exceeds combined header limits")
		}
	}
	c.WebhookHeaders = headers
	c.FeedbackProducts, err = loadFeedbackProducts(env("FEEDBACK_PRODUCTS", defaultFeedbackProducts))
	if err != nil {
		return c, err
	}
	c.FeedbackCatalogKey = os.Getenv("FEEDBACK_CATALOG_KEY")
	if c.FeedbackCatalogKey != "" {
		key, err := base64.RawURLEncoding.DecodeString(c.FeedbackCatalogKey)
		if err != nil || len(key) < 32 {
			return c, errors.New("FEEDBACK_CATALOG_KEY must encode at least 32 bytes using unpadded URL-safe base64")
		}
	}
	c.BugDelivery, err = loadBugDelivery()
	if err != nil {
		return c, err
	}
	c.FeatureDelivery, err = loadFeatureDelivery()
	if err != nil {
		return c, err
	}
	if c.WebhookURL != "" {
		if !ValidWebhookEndpoint(c.WebhookURL) {
			return c, errors.New("WEBHOOK_URL must be HTTPS or HTTP on loopback or an in-cluster host, without credentials, query or fragment")
		}
		if strings.TrimSpace(c.WebhookSecret) == "" {
			return c, errors.New("WEBHOOK_SECRET is required when WEBHOOK_URL is configured")
		}
	}
	if c.MetricsAddress != "" {
		_, port, err := net.SplitHostPort(c.MetricsAddress)
		n, parseErr := strconv.Atoi(port)
		if err != nil || parseErr != nil || n < 1 || n > 65535 {
			return c, errors.New("METRICS_ADDR must be a host:port listener address")
		}
		if c.MetricsAddress == c.Address {
			return c, errors.New("METRICS_ADDR must be separate from HTTP_ADDR")
		}
	}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is required")
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return c, errors.New("BASE_URL must be an origin")
	}
	c.BaseURL = strings.TrimRight(c.BaseURL, "/")
	c.CookieSecure = u.Scheme == "https"
	if !c.CookieSecure && (u.Scheme != "http" || !loopback(u.Hostname()) || c.Environment != "local") {
		return c, errors.New("BASE_URL requires HTTPS outside local loopback development")
	}
	if c.Environment != "local" && c.Environment != "production" && c.Environment != "staging" && c.Environment != "test" {
		return c, errors.New("invalid ENVIRONMENT")
	}
	for _, s := range strings.Split(os.Getenv("ADMIN_EMAILS"), ",") {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" {
			c.AdminEmails[s] = true
		}
	}
	if c.OIDCRedirectURL == "" {
		c.OIDCRedirectURL = c.BaseURL + "/auth/callback"
	}
	if c.OIDCRedirectURL != c.BaseURL+"/auth/callback" {
		return c, errors.New("OIDC_REDIRECT_URL must equal BASE_URL/auth/callback")
	}
	enabled := c.OIDCIssuer != "" || c.OIDCClientID != "" || c.OIDCClientSecret != ""
	if enabled && (c.OIDCIssuer == "" || c.OIDCClientID == "" || c.OIDCClientSecret == "") {
		return c, errors.New("OIDC issuer, client ID and secret must be configured together")
	}
	if c.Environment != "local" && (!enabled || len(c.AdminEmails) == 0) {
		return c, errors.New("non-local environments require OIDC and ADMIN_EMAILS")
	}
	for _, value := range []string{c.OIDCIssuer, c.OIDCAuthURL, c.OIDCTokenURL, c.OIDCUserInfoURL, c.OIDCJWKSURL, c.FaroURL} {
		if value != "" && !ValidEndpoint(value, c.Environment == "local") {
			return c, errors.New("invalid HTTPS authentication or telemetry endpoint")
		}
	}
	if value := os.Getenv("SESSION_TTL"); value != "" {
		c.SessionTTL, err = time.ParseDuration(value)
		if err != nil || c.SessionTTL < time.Minute || c.SessionTTL > 7*24*time.Hour {
			return c, errors.New("SESSION_TTL must be between 1m and 168h")
		}
	}
	if value := os.Getenv("KEY_RATE_LIMIT_RPM"); value != "" {
		c.KeyRPM, err = strconv.Atoi(value)
		if err != nil || c.KeyRPM < 1 || c.KeyRPM > 10000 {
			return c, errors.New("KEY_RATE_LIMIT_RPM must be between 1 and 10000")
		}
	}
	if value := os.Getenv("WEBHOOK_ENCRYPTION_KEY"); value != "" {
		c.WebhookKey, err = base64.StdEncoding.DecodeString(value)
		if err != nil || len(c.WebhookKey) != 32 {
			return c, errors.New("WEBHOOK_ENCRYPTION_KEY must be base64 encoded 32 bytes")
		}
	}
	if c.Environment != "local" && len(c.WebhookKey) != 32 {
		return c, errors.New("WEBHOOK_ENCRYPTION_KEY is required outside local development")
	}
	return c, nil
}

func ValidEndpoint(raw string, local bool) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Host != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && (u.Scheme == "https" || (local && u.Scheme == "http" && loopback(u.Hostname())))
}
func loopback(host string) bool { return host == "localhost" || host == "127.0.0.1" || host == "::1" }
func env(name, fallback string) string {
	if s := os.Getenv(name); s != "" {
		return s
	}
	return fallback
}
