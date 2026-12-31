package ap515

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func readRunningConfigFixture(t *testing.T) RunningConfig {
	t.Helper()
	data, err := os.ReadFile("testdata/running_config.txt")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return ParseRunningConfig(string(data))
}

func TestParseRunningConfigFixture(t *testing.T) {
	cfg := readRunningConfigFixture(t)

	if cfg.RadiusServer == nil {
		t.Fatal("RadiusServer is nil, want non-nil")
	}
	rs := cfg.RadiusServer
	if rs.Name != "nix2twink-radius" {
		t.Errorf("RadiusServer.Name = %q, want %q", rs.Name, "nix2twink-radius")
	}
	if rs.Host != "10.8.0.37" {
		t.Errorf("RadiusServer.Host = %q, want %q", rs.Host, "10.8.0.37")
	}
	if rs.Port != 1812 {
		t.Errorf("RadiusServer.Port = %d, want 1812", rs.Port)
	}
	if rs.AcctPort != 1813 {
		t.Errorf("RadiusServer.AcctPort = %d, want 1813", rs.AcctPort)
	}
	if rs.Timeout != 5 {
		t.Errorf("RadiusServer.Timeout = %d, want 5", rs.Timeout)
	}
	if rs.RetryCount != 3 {
		t.Errorf("RadiusServer.RetryCount = %d, want 3", rs.RetryCount)
	}

	if len(cfg.SSIDs) != 2 {
		t.Fatalf("len(SSIDs) = %d, want 2: %+v", len(cfg.SSIDs), cfg.SSIDs)
	}

	s0 := cfg.SSIDs[0]
	if s0.Type != "enterprise" {
		t.Errorf("SSIDs[0].Type = %q, want %q", s0.Type, "enterprise")
	}
	if s0.AuthServer != "nix2twink-radius" {
		t.Errorf("SSIDs[0].AuthServer = %q, want %q", s0.AuthServer, "nix2twink-radius")
	}
	if s0.ESSID != "nix2twink" {
		t.Errorf("SSIDs[0].ESSID = %q, want %q", s0.ESSID, "nix2twink")
	}

	s1 := cfg.SSIDs[1]
	if s1.ESSID != "AP-solut Vodka" {
		t.Errorf("SSIDs[1].ESSID = %q, want %q", s1.ESSID, "AP-solut Vodka")
	}
	if s1.Type != "encrypted" {
		t.Errorf("SSIDs[1].Type = %q, want %q", s1.Type, "encrypted")
	}
	if !s1.PassphraseSet {
		t.Error("SSIDs[1].PassphraseSet = false, want true")
	}

	if !cfg.HasRadio {
		t.Error("HasRadio = false, want true")
	}
	radio := cfg.Radio
	if radio.BandSteering != "prefer-higher-band" {
		t.Errorf("Radio.BandSteering = %q, want %q", radio.BandSteering, "prefer-higher-band")
	}
	if radio.MinTxPower != 9 {
		t.Errorf("Radio.MinTxPower = %d, want 9", radio.MinTxPower)
	}
	if radio.MaxTxPower != 127 {
		t.Errorf("Radio.MaxTxPower = %d, want 127", radio.MaxTxPower)
	}
	if radio.AirTimeFairness != "default-access" {
		t.Errorf("Radio.AirTimeFairness = %q, want %q", radio.AirTimeFairness, "default-access")
	}
	if len(radio.WideBands) != 1 || radio.WideBands[0] != "5ghz" {
		t.Errorf("Radio.WideBands = %v, want [5ghz]", radio.WideBands)
	}
	if !radio.Support80MHz {
		t.Error("Radio.Support80MHz = false, want true")
	}
	if radio.Support160MHz {
		t.Error("Radio.Support160MHz = true, want false")
	}
	if !radio.ClientAware {
		t.Error("Radio.ClientAware = false, want true")
	}
	if !radio.Scanning {
		t.Error("Radio.Scanning = false, want true")
	}

	wantESSIDs := []string{"nix2twink", "AP-solut Vodka"}
	gotESSIDs := cfg.ESSIDs()
	if len(gotESSIDs) != len(wantESSIDs) {
		t.Fatalf("ESSIDs() = %v, want %v", gotESSIDs, wantESSIDs)
	}
	for i := range wantESSIDs {
		if gotESSIDs[i] != wantESSIDs[i] {
			t.Errorf("ESSIDs()[%d] = %q, want %q", i, gotESSIDs[i], wantESSIDs[i])
		}
	}
}

func TestParseRunningConfigEmpty(t *testing.T) {
	cfg := ParseRunningConfig("")
	if cfg.RadiusServer != nil {
		t.Errorf("RadiusServer = %+v, want nil", cfg.RadiusServer)
	}
	if len(cfg.SSIDs) != 0 {
		t.Errorf("len(SSIDs) = %d, want 0", len(cfg.SSIDs))
	}
	if cfg.HasRadio {
		t.Error("HasRadio = true, want false")
	}
}

func TestParseRunningConfigNeverContainsSecrets(t *testing.T) {
	cfg := readRunningConfigFixture(t)

	if len(cfg.SSIDs) < 2 {
		t.Fatalf("len(SSIDs) = %d, want at least 2", len(cfg.SSIDs))
	}
	if !cfg.SSIDs[1].PassphraseSet {
		t.Error("SSIDs[1].PassphraseSet = false, want true")
	}

	// No string field may contain the redacted placeholder from the fixture.
	var stringFields []string
	if cfg.RadiusServer != nil {
		stringFields = append(stringFields, cfg.RadiusServer.Name, cfg.RadiusServer.Host)
	}
	for _, s := range cfg.SSIDs {
		stringFields = append(stringFields, s.Profile, s.ESSID, s.Type, s.AuthServer, s.RFBand)
	}
	stringFields = append(stringFields, cfg.Radio.BandSteering, cfg.Radio.AirTimeFairness)
	stringFields = append(stringFields, cfg.Radio.WideBands...)
	for _, f := range stringFields {
		if f == "<redacted>" {
			t.Errorf("string field equals %q, want no secret field", f)
		}
		if strings.Contains(f, "redacted") {
			t.Errorf("string field %q contains %q", f, "redacted")
		}
	}

	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal parsed fixture: %v", err)
	}
	js := string(data)
	if strings.Contains(js, "redacted") {
		t.Errorf("JSON contains %q: %s", "redacted", js)
	}
	if strings.Contains(js, `"key"`) {
		t.Errorf("JSON contains %q: %s", `"key"`, js)
	}

	// A plaintext RADIUS key must never be parsed into the result.
	text := `
wlan auth-server "test-radius"
 ip 10.0.0.1
 port 1812
 key supersecretvalue
 exit
wlan ssid-profile "test"
 essid test
 opmode wpa2-psk-aes
 wpa-passphrase supersecretvalue
 exit
`
	parsed := ParseRunningConfig(text)
	data, err = json.Marshal(parsed)
	if err != nil {
		t.Fatalf("marshal parsed inline config: %v", err)
	}
	if strings.Contains(string(data), "supersecretvalue") {
		t.Errorf("JSON contains plaintext secret: %s", data)
	}
}
