package config

import (
	"fmt"
	"testing"
	"time"
)

// setEmptyEnv sets each key to "" (which must behave as unset) so tests are
// hermetic against the ambient environment. It does not call t.Parallel:
// t.SetEnv forbids parallel tests.
func setEmptyEnv(t *testing.T, keys ...string) {
	t.Helper()
	for _, k := range keys {
		t.Setenv(k, "")
	}
}

var configEnvKeys = []string{
	"AP515_LISTEN",
	"AP515_AP_URL",
	"AP515_AP_USER",
	"AP515_MOCK",
	"AP515_TOKEN",
	"AP515_STATE_DIR",
	"AP515_TIMEOUT",
}

func TestFromEnvDefaults(t *testing.T) {
	setEmptyEnv(t, configEnvKeys...)

	cfg := FromEnv()

	if cfg.Listen != "127.0.0.1:8915" {
		t.Errorf("Listen = %q, want %q", cfg.Listen, "127.0.0.1:8915")
	}
	if cfg.APURL != "https://10.8.0.141:4343" {
		t.Errorf("APURL = %q, want %q", cfg.APURL, "https://10.8.0.141:4343")
	}
	if cfg.APUser != "admin" {
		t.Errorf("APUser = %q, want %q", cfg.APUser, "admin")
	}
	if cfg.Mock {
		t.Errorf("Mock = %v, want false", cfg.Mock)
	}
	if cfg.Token != "" {
		t.Errorf("Token = %q, want %q", cfg.Token, "")
	}
	if cfg.StateDir != "." {
		t.Errorf("StateDir = %q, want %q", cfg.StateDir, ".")
	}
	if cfg.Timeout != 20*time.Second {
		t.Errorf("Timeout = %v, want %v", cfg.Timeout, 20*time.Second)
	}
}

func TestFromEnvOverrides(t *testing.T) {
	t.Setenv("AP515_LISTEN", "127.0.0.1:19090")
	t.Setenv("AP515_AP_URL", "https://192.168.1.1:4343")
	t.Setenv("AP515_AP_USER", "operator")
	t.Setenv("AP515_MOCK", "1")
	t.Setenv("AP515_TOKEN", "test-token")
	t.Setenv("AP515_STATE_DIR", "/tmp/ap515-state")
	t.Setenv("AP515_TIMEOUT", "45s")

	cfg := FromEnv()

	if cfg.Listen != "127.0.0.1:19090" {
		t.Errorf("Listen = %q, want %q", cfg.Listen, "127.0.0.1:19090")
	}
	if cfg.APURL != "https://192.168.1.1:4343" {
		t.Errorf("APURL = %q, want %q", cfg.APURL, "https://192.168.1.1:4343")
	}
	if cfg.APUser != "operator" {
		t.Errorf("APUser = %q, want %q", cfg.APUser, "operator")
	}
	if !cfg.Mock {
		t.Errorf("Mock = %v, want true", cfg.Mock)
	}
	if cfg.Token != "test-token" {
		t.Errorf("Token = %q, want %q", cfg.Token, "test-token")
	}
	if cfg.StateDir != "/tmp/ap515-state" {
		t.Errorf("StateDir = %q, want %q", cfg.StateDir, "/tmp/ap515-state")
	}
	if cfg.Timeout != 45*time.Second {
		t.Errorf("Timeout = %v, want %v", cfg.Timeout, 45*time.Second)
	}

	t.Run("timeout as bare seconds", func(t *testing.T) {
		t.Setenv("AP515_TIMEOUT", "30")

		cfg := FromEnv()
		if cfg.Timeout != 30*time.Second {
			t.Errorf("Timeout = %v, want %v", cfg.Timeout, 30*time.Second)
		}
	})
}

func TestSecretsFromEnv(t *testing.T) {
	// Clear AP515_PSK_0..15 first so ambient values cannot leak in; then set
	// only PSK_0 and PSK_2, leaving PSK_1 (and the rest) empty.
	for i := 0; i < 16; i++ {
		t.Setenv(fmt.Sprintf("AP515_PSK_%d", i), "")
	}
	t.Setenv("AP515_ADMIN_PASSWORD", "admin-pass")
	t.Setenv("AP515_RADIUS_SECRET", "radius-secret")
	t.Setenv("AP515_PSK_0", "psk-zero")
	t.Setenv("AP515_PSK_2", "psk-two")

	secrets := FromEnv().Secrets()

	if secrets.AdminPassword != "admin-pass" {
		t.Errorf("AdminPassword = %q, want %q", secrets.AdminPassword, "admin-pass")
	}
	if secrets.RadiusSecret != "radius-secret" {
		t.Errorf("RadiusSecret = %q, want %q", secrets.RadiusSecret, "radius-secret")
	}
	if len(secrets.PSKs) != 2 {
		t.Fatalf("len(PSKs) = %d, want 2 (PSKs = %v)", len(secrets.PSKs), secrets.PSKs)
	}
	if got := secrets.PSKs[0]; got != "psk-zero" {
		t.Errorf("PSKs[0] = %q, want %q", got, "psk-zero")
	}
	if got := secrets.PSKs[2]; got != "psk-two" {
		t.Errorf("PSKs[2] = %q, want %q", got, "psk-two")
	}
	if _, ok := secrets.PSKs[1]; ok {
		t.Errorf("PSKs[1] present (%q), want absent for empty AP515_PSK_1", secrets.PSKs[1])
	}
}
