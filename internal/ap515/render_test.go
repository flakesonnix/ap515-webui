package ap515

import (
	"strings"
	"testing"
)

func renderTestHasLine(out, line string) bool {
	for _, l := range strings.Split(out, "\n") {
		if l == line {
			return true
		}
	}
	return false
}

func renderTestAssertLine(t *testing.T, out, line string) {
	t.Helper()
	if !renderTestHasLine(out, line) {
		t.Errorf("Render output missing line %q\noutput:\n%s", line, out)
	}
}

func renderTestAssertNoLine(t *testing.T, out, line string) {
	t.Helper()
	if renderTestHasLine(out, line) {
		t.Errorf("Render output unexpectedly contains line %q\noutput:\n%s", line, out)
	}
}

func TestRenderDefaultDesiredGolden(t *testing.T) {
	want := `wlan auth-server nix2twink-radius
ip 10.8.0.37
no radsec
port 1812
acctport 1813
timeout 5
retry-count 3
key __AP515_RADIUS_SECRET__
exit
wlan ssid-profile nix2twink
essid nix2twink
enable
type employee
opmode wpa2-aes
auth-server nix2twink-radius
rf-band all
dot11k
dot11v
no dot11r
no mdid
exit
wlan ssid-profile "AP-solut Vodka"
essid "AP-solut Vodka"
enable
type employee
opmode wpa2-psk-aes
rf-band all
dot11k
dot11v
no dot11r
no mdid
exit
arm
no g-channels
no a-channels
band-steering prefer-higher-band
min-tx-power 9
max-tx-power 127
air-time-fairness default-access
client-aware
scanning
wide-bands 5ghz
80mhz-support
no 160mhz-support
exit
`
	got := Render(DefaultDesired())
	if got != want {
		t.Fatalf("Render(DefaultDesired()) mismatch\ngot: %q\nwant: %q\n--- got ---\n%s--- want ---\n%s", got, want, got, want)
	}
}

func TestRenderPSKPlaceholder(t *testing.T) {
	cfg := DesiredConfig{
		RadiusServer: RadiusServer{
			Name:       "radius1",
			Host:       "10.0.0.1",
			Port:       1812,
			AcctPort:   1813,
			Timeout:    5,
			RetryCount: 3,
		},
		SSIDs: []SSID{
			{
				Profile:       "home",
				ESSID:         "home-net",
				Enable:        true,
				Type:          "encrypted",
				PassphraseSet: true,
				RFBand:        "all",
				Dot11k:        true,
				Dot11v:        true,
			},
		},
		Radio: Radio{
			WideBands:       []string{"5ghz"},
			Support80MHz:    true,
			BandSteering:    "prefer-higher-band",
			AirTimeFairness: "default-access",
			MinTxPower:      9,
			MaxTxPower:      127,
			ClientAware:     true,
			Scanning:        true,
		},
	}
	// Render takes no Secrets; output must carry placeholders, never real values.
	secrets := Secrets{
		RadiusSecret: "real-radius-secret-value",
		PSKs:         map[int]string{0: "real-psk-secret-value"},
	}
	out := Render(cfg)
	renderTestAssertLine(t, out, `wpa-passphrase "__AP515_PSK_0__"`)
	renderTestAssertLine(t, out, "key __AP515_RADIUS_SECRET__")
	renderTestAssertNoLine(t, out, `wpa-passphrase ""`)
	for _, secret := range []string{secrets.RadiusSecret, secrets.PSKs[0], "hunter2", "supersecret123"} {
		if secret != "" && strings.Contains(out, secret) {
			t.Errorf("Render output contains real secret %q\noutput:\n%s", secret, out)
		}
	}
}

func TestRenderWideBands(t *testing.T) {
	tests := []struct {
		name       string
		wideBands  []string
		support80  bool
		support160 bool
		wantWide   string
		want80     string
		want160    string
	}{
		{
			name:       "empty",
			wideBands:  []string{},
			support80:  true,
			support160: true,
			wantWide:   "wide-bands none",
			want80:     "no 80mhz-support",
			want160:    "no 160mhz-support",
		},
		{
			name:       "all bands unordered",
			wideBands:  []string{"6ghz", "24ghz", "5ghz"},
			support80:  true,
			support160: true,
			wantWide:   "wide-bands all",
			want80:     "80mhz-support",
			want160:    "160mhz-support",
		},
		{
			name:       "5ghz only",
			wideBands:  []string{"5ghz"},
			support80:  true,
			support160: false,
			wantWide:   "wide-bands 5ghz",
			want80:     "80mhz-support",
			want160:    "no 160mhz-support",
		},
		{
			name:       "24ghz only gates 80mhz",
			wideBands:  []string{"24ghz"},
			support80:  true,
			support160: true,
			wantWide:   "wide-bands 24ghz",
			want80:     "no 80mhz-support",
			want160:    "no 160mhz-support",
		},
		{
			name:       "sorted csv",
			wideBands:  []string{"6ghz", "24ghz"},
			support80:  true,
			support160: true,
			wantWide:   "wide-bands 24ghz,6ghz",
			want80:     "80mhz-support",
			want160:    "160mhz-support",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultDesired()
			cfg.Radio.WideBands = tc.wideBands
			cfg.Radio.Support80MHz = tc.support80
			cfg.Radio.Support160MHz = tc.support160
			out := Render(cfg)
			renderTestAssertLine(t, out, tc.wantWide)
			renderTestAssertLine(t, out, tc.want80)
			renderTestAssertLine(t, out, tc.want160)
		})
	}
}

func TestRenderChannelsAndDisabled(t *testing.T) {
	cfg := DesiredConfig{
		RadiusServer: RadiusServer{
			Name:       "radius1",
			Host:       "10.0.0.1",
			Port:       1812,
			AcctPort:   1813,
			Timeout:    5,
			RetryCount: 3,
		},
		SSIDs: []SSID{
			{
				Profile: "guest",
				ESSID:   "guest-net",
				Enable:  false,
				Type:    "encrypted",
				RFBand:  "all",
				Dot11r:  true,
				MDID:    7,
			},
		},
		Radio: Radio{
			GChannels:       []int{1, 6, 11},
			WideBands:       []string{"5ghz"},
			Support80MHz:    true,
			BandSteering:    "prefer-higher-band",
			AirTimeFairness: "default-access",
			MinTxPower:      9,
			MaxTxPower:      127,
			ClientAware:     true,
			Scanning:        true,
		},
	}
	out := Render(cfg)
	renderTestAssertLine(t, out, "g-channels 1,6,11")
	renderTestAssertLine(t, out, "no a-channels")
	renderTestAssertLine(t, out, "disable")
	renderTestAssertNoLine(t, out, "enable")
	renderTestAssertLine(t, out, "dot11r")
	renderTestAssertNoLine(t, out, "no dot11r")
	renderTestAssertLine(t, out, "mdid 7")
	renderTestAssertNoLine(t, out, "no mdid")
}
