// Package config loads runtime configuration from the environment.
//
// Secrets (admin password, RADIUS secret, and per-SSID PSKs) are read
// from the environment at call time — in deployment via a systemd
// EnvironmentFile or systemd credentials — and are never stored in the
// state directory or returned by the API.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/flakesonnix/ap515-webui/internal/ap515"
)

// Config holds non-secret runtime configuration. Secrets are obtained
// separately via Secrets.
type Config struct {
	Listen   string
	APURL    string
	APUser   string
	Mock     bool
	Token    string
	StateDir string
	Timeout  time.Duration
}

// FromEnv builds a Config from environment variables, falling back to
// defaults when a variable is unset or empty.
func FromEnv() Config {
	return Config{
		Listen:   envOr("AP515_LISTEN", "127.0.0.1:8915"), // loopback by default; deployment puts Caddy+ldap-guard in front
		APURL:    envOr("AP515_AP_URL", "https://10.8.0.141:4343"),
		APUser:   envOr("AP515_AP_USER", "admin"),
		Mock:     envBool("AP515_MOCK", false),
		Token:    envOr("AP515_TOKEN", ""), // empty = no auth; only safe behind a trusted reverse proxy
		StateDir: envOr("AP515_STATE_DIR", "."),
		Timeout:  envTimeout("AP515_TIMEOUT", 20*time.Second),
	}
}

// Secrets reads sensitive credentials from the environment at call time:
// AP515_ADMIN_PASSWORD, AP515_RADIUS_SECRET, and AP515_PSK_<i> for
// i=0..15 when non-empty. In deployment these come from a systemd
// EnvironmentFile or systemd credentials. They are never stored in the
// state directory or returned by the API.
func (c Config) Secrets() ap515.Secrets {
	psks := make(map[int]string)
	for i := 0; i <= 15; i++ {
		if v := os.Getenv(fmt.Sprintf("AP515_PSK_%d", i)); v != "" {
			psks[i] = v
		}
	}
	return ap515.Secrets{
		AdminPassword: os.Getenv("AP515_ADMIN_PASSWORD"),
		RadiusSecret:  os.Getenv("AP515_RADIUS_SECRET"),
		PSKs:          psks,
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if v == "" {
		return def
	}
	switch v {
	case "1", "true", "yes", "on":
		return true
	default:
		return def
	}
}

func envTimeout(key string, def time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	if d, err := time.ParseDuration(v); err == nil {
		if d > 0 {
			return d
		}
		return def
	}
	if secs, err := strconv.Atoi(v); err == nil {
		if d := time.Duration(secs) * time.Second; d > 0 {
			return d
		}
		return def
	}
	return def
}
