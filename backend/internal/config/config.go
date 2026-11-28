package config

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"slices"
	"strings"
)

const devSessionSecret = "dev-session-secret-change-me-in-production"

type Config struct {
	DatabaseURL      string
	ListenAddr       string
	AppURL           string
	OIDCIssuer       string
	OIDCClientID     string
	OIDCClientSecret string
	SessionSecret    string
	StaticDir        string
	AllowedEmails    []string // lower-cased; empty: everyone who can log in at the provider
}

func Load() (Config, error) {
	c := Config{
		DatabaseURL:      getenv("DATABASE_URL", "postgres://timetells:timetells@localhost:5432/timetells?sslmode=disable"),
		ListenAddr:       getenv("LISTEN_ADDR", ":8080"),
		AppURL:           strings.TrimRight(getenv("APP_URL", "http://localhost:8080"), "/"),
		OIDCIssuer:       getenv("OIDC_ISSUER", "http://localhost:5556/dex"),
		OIDCClientID:     getenv("OIDC_CLIENT_ID", "time-tells"),
		OIDCClientSecret: getenv("OIDC_CLIENT_SECRET", "dev-secret"),
		SessionSecret:    getenv("SESSION_SECRET", devSessionSecret),
		StaticDir:        os.Getenv("STATIC_DIR"),
	}
	for _, e := range strings.Split(os.Getenv("ALLOWED_EMAILS"), ",") {
		if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
			c.AllowedEmails = append(c.AllowedEmails, e)
		}
	}
	if u, err := url.Parse(c.AppURL); err != nil || u.Scheme == "" || u.Host == "" {
		return c, fmt.Errorf("APP_URL %q is not an absolute URL", c.AppURL)
	}
	if len(c.SessionSecret) < 32 {
		return c, fmt.Errorf("SESSION_SECRET must be at least 32 characters")
	}
	if c.SessionSecret == devSessionSecret {
		log.Printf("WARN SESSION_SECRET is the dev placeholder; set a real secret in production")
	}
	if len(c.AllowedEmails) == 0 && c.SecureCookies() {
		log.Printf("WARN ALLOWED_EMAILS is empty: every account of the OIDC provider can log in")
	}
	return c, nil
}

func (c Config) RedirectURL() string { return c.AppURL + "/auth/callback" }

// LoginAllowed reports whether a user with this ID token email may log in.
func (c Config) LoginAllowed(email string, emailVerified bool) bool {
	if len(c.AllowedEmails) == 0 {
		return true
	}
	return emailVerified && slices.Contains(c.AllowedEmails, strings.ToLower(strings.TrimSpace(email)))
}

func (c Config) SecureCookies() bool { return strings.HasPrefix(c.AppURL, "https://") }

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
