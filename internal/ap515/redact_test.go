package ap515

import (
	"strings"
	"testing"
)

func TestRedactExplicitSecrets(t *testing.T) {
	got := Redact("pw is hunter2 and key is s3cr3t-value ok", "hunter2", "s3cr3t-value")
	if strings.Contains(got, "hunter2") {
		t.Errorf("Redact output still contains explicit secret %q: %q", "hunter2", got)
	}
	if strings.Contains(got, "s3cr3t-value") {
		t.Errorf("Redact output still contains explicit secret %q: %q", "s3cr3t-value", got)
	}
	if !strings.Contains(got, "<redacted>") {
		t.Errorf("Redact output = %q, want it to contain %q", got, "<redacted>")
	}
}

func TestRedactPatternFallback(t *testing.T) {
	got := Redact(" key supersecretline\nwpa-passphrase \"another-secret\"\n")
	if strings.Contains(got, "supersecretline") {
		t.Errorf("Redact output still contains %q after pattern redaction: %q", "supersecretline", got)
	}
	if strings.Contains(got, "another-secret") {
		t.Errorf("Redact output still contains %q after pattern redaction: %q", "another-secret", got)
	}
}

func TestRedactSecretsWrapper(t *testing.T) {
	sec := Secrets{
		AdminPassword: "admin-s3cret-pw",
		RadiusSecret:  "radius-s3cret-value",
		PSKs: map[int]string{
			1: "psk-s3cret-value",
		},
	}
	text := "admin=admin-s3cret-pw radius=radius-s3cret-value psk=psk-s3cret-value done"
	got := RedactSecrets(text, sec)
	for _, secret := range []string{"admin-s3cret-pw", "radius-s3cret-value", "psk-s3cret-value"} {
		if strings.Contains(got, secret) {
			t.Errorf("RedactSecrets output still contains secret %q: %q", secret, got)
		}
	}
	if !strings.Contains(got, "<redacted>") {
		t.Errorf("RedactSecrets output = %q, want it to contain %q", got, "<redacted>")
	}
}

func TestRedactOverlappingAndEmpty(t *testing.T) {
	got := Redact("token abc123XYZ-long end", "abc123", "abc123XYZ-long")
	if strings.Contains(got, "abc123XYZ-long") {
		t.Errorf("Redact output still contains longer overlapping secret: %q", got)
	}
	if strings.Contains(got, "abc123") {
		t.Errorf("Redact output still contains shorter overlapping secret: %q", got)
	}
	if !strings.Contains(got, "<redacted>") {
		t.Errorf("Redact output = %q, want it to contain %q", got, "<redacted>")
	}

	const unchanged = "unchanged text"
	if got := Redact(unchanged, ""); got != unchanged {
		t.Errorf("Redact(%q, %q) = %q, want unchanged text", unchanged, "", got)
	}
}

func TestDefaultDesiredMatchesMireo(t *testing.T) {
	got := DefaultDesired()

	// Radius server.
	wantRadius := RadiusServer{
		Name:       "nix2twink-radius",
		Host:       "10.8.0.37",
		Port:       1812,
		AcctPort:   1813,
		Timeout:    5,
		RetryCount: 3,
	}
	if got.RadiusServer != wantRadius {
		t.Errorf("RadiusServer = %+v, want %+v", got.RadiusServer, wantRadius)
	}

	// SSIDs.
	if len(got.SSIDs) != 2 {
		t.Fatalf("len(SSIDs) = %d, want 2 (SSIDs=%+v)", len(got.SSIDs), got.SSIDs)
	}
	wantFirst := SSID{
		Profile:       "nix2twink",
		ESSID:         "nix2twink",
		Enable:        true,
		Type:          "enterprise",
		AuthServer:    "nix2twink-radius",
		PassphraseSet: false,
		RFBand:        "all",
		Dot11k:        true,
		Dot11v:        true,
		Dot11r:        false,
		MDID:          1,
	}
	if got.SSIDs[0] != wantFirst {
		t.Errorf("SSIDs[0] = %+v, want %+v", got.SSIDs[0], wantFirst)
	}
	wantSecond := SSID{
		Profile:       "AP-solut Vodka",
		ESSID:         "AP-solut Vodka",
		Enable:        true,
		Type:          "encrypted",
		AuthServer:    "",
		PassphraseSet: false,
		RFBand:        "all",
		Dot11k:        true,
		Dot11v:        true,
		Dot11r:        false,
		MDID:          1,
	}
	if got.SSIDs[1] != wantSecond {
		t.Errorf("SSIDs[1] = %+v, want %+v", got.SSIDs[1], wantSecond)
	}

	// Radio.
	if got.Radio.GChannels != nil {
		t.Errorf("Radio.GChannels = %v, want nil", got.Radio.GChannels)
	}
	if got.Radio.AChannels != nil {
		t.Errorf("Radio.AChannels = %v, want nil", got.Radio.AChannels)
	}
	if len(got.Radio.WideBands) != 1 || got.Radio.WideBands[0] != "5ghz" {
		t.Errorf("Radio.WideBands = %v, want [5ghz]", got.Radio.WideBands)
	}
	if !got.Radio.Support80MHz {
		t.Errorf("Radio.Support80MHz = false, want true")
	}
	if got.Radio.Support160MHz {
		t.Errorf("Radio.Support160MHz = true, want false")
	}
	if got.Radio.BandSteering != "prefer-higher-band" {
		t.Errorf("Radio.BandSteering = %q, want %q", got.Radio.BandSteering, "prefer-higher-band")
	}
	if got.Radio.AirTimeFairness != "default-access" {
		t.Errorf("Radio.AirTimeFairness = %q, want %q", got.Radio.AirTimeFairness, "default-access")
	}
	if got.Radio.MinTxPower != 9 {
		t.Errorf("Radio.MinTxPower = %d, want 9", got.Radio.MinTxPower)
	}
	if got.Radio.MaxTxPower != 127 {
		t.Errorf("Radio.MaxTxPower = %d, want 127", got.Radio.MaxTxPower)
	}
	if !got.Radio.ClientAware {
		t.Errorf("Radio.ClientAware = false, want true")
	}
	if !got.Radio.Scanning {
		t.Errorf("Radio.Scanning = false, want true")
	}
}
