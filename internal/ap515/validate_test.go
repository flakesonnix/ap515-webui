package ap515

import (
	"strings"
	"testing"
)

func TestValidateDefaultOK(t *testing.T) {
	if err := Validate(DefaultDesired()); err != nil {
		t.Fatalf("Validate(DefaultDesired()) error = %v, want nil", err)
	}
}

func TestValidateErrors(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(cfg *DesiredConfig)
		want   string
		// foldCase matches want case-insensitively. Needed for
		// "160mhz": validate.go spells the field "support160MHz".
		foldCase bool
	}{
		{
			name: "bad radius host",
			mutate: func(cfg *DesiredConfig) {
				cfg.RadiusServer.Host = "999.1.1.1"
			},
			want: "radiusServer.host",
		},
		{
			name: "radius port zero",
			mutate: func(cfg *DesiredConfig) {
				cfg.RadiusServer.Port = 0
			},
			want: "radiusServer.port",
		},
		{
			name: "empty ssids",
			mutate: func(cfg *DesiredConfig) {
				cfg.SSIDs = nil
			},
			want: "ssids",
		},
		{
			name: "empty essid",
			mutate: func(cfg *DesiredConfig) {
				cfg.SSIDs[0].ESSID = ""
			},
			want: "ssids[0].essid",
		},
		{
			name: "essid too long",
			mutate: func(cfg *DesiredConfig) {
				cfg.SSIDs[0].ESSID = strings.Repeat("a", 33)
			},
			want: "essid",
		},
		{
			name: "enterprise without authServer",
			mutate: func(cfg *DesiredConfig) {
				cfg.SSIDs[0].AuthServer = ""
			},
			want: "ssids[0].authServer",
		},
		{
			name: "encrypted with authServer set",
			mutate: func(cfg *DesiredConfig) {
				cfg.SSIDs[1].AuthServer = "nix2twink-radius"
			},
			want: "ssids[1].authServer",
		},
		{
			name: "bad ssid type",
			mutate: func(cfg *DesiredConfig) {
				cfg.SSIDs[0].Type = "open"
			},
			want: "ssids[0].type",
		},
		{
			name: "duplicate essid",
			mutate: func(cfg *DesiredConfig) {
				cfg.SSIDs[1].ESSID = cfg.SSIDs[0].ESSID
			},
			want: "duplicate",
		},
		{
			name: "dot11r with mdid zero",
			mutate: func(cfg *DesiredConfig) {
				cfg.SSIDs[0].Dot11r = true
				cfg.SSIDs[0].MDID = 0
			},
			want: "mdid",
		},
		{
			name: "bad wideBand",
			mutate: func(cfg *DesiredConfig) {
				cfg.Radio.WideBands = []string{"7ghz"}
			},
			want: "wideBands",
		},
		{
			name: "bad bandSteering",
			mutate: func(cfg *DesiredConfig) {
				cfg.Radio.BandSteering = "bogus"
			},
			want: "bandSteering",
		},
		{
			name: "minTxPower greater than maxTxPower",
			mutate: func(cfg *DesiredConfig) {
				cfg.Radio.MinTxPower = 100
				cfg.Radio.MaxTxPower = 9
			},
			want: "TxPower",
		},
		{
			name: "support160mhz without support80mhz",
			mutate: func(cfg *DesiredConfig) {
				cfg.Radio.Support160MHz = true
				cfg.Radio.Support80MHz = false
			},
			want:     "160mhz",
			foldCase: true,
		},
		{
			name: "bad gChannel",
			mutate: func(cfg *DesiredConfig) {
				cfg.Radio.GChannels = []int{15}
			},
			want: "gChannels",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultDesired()
			tc.mutate(&cfg)

			err := Validate(cfg)
			if err == nil {
				t.Fatalf("Validate() error = nil, want error containing %q", tc.want)
			}

			haystack := err.Error()
			want := tc.want
			if tc.foldCase {
				haystack = strings.ToLower(haystack)
				want = strings.ToLower(want)
			}
			if !strings.Contains(haystack, want) {
				t.Errorf("Validate() error = %q, want containing %q", err.Error(), tc.want)
			}
		})
	}
}

func TestValidateCollectsMultiple(t *testing.T) {
	cfg := DefaultDesired()
	cfg.RadiusServer.Host = "999.1.1.1"
	cfg.SSIDs[0].ESSID = ""
	cfg.Radio.BandSteering = "bogus"

	err := Validate(cfg)
	if err == nil {
		t.Fatal("Validate() error = nil, want error containing radiusServer.host, ssids[0].essid and radio.bandSteering")
	}

	for _, want := range []string{"radiusServer.host", "ssids[0].essid", "radio.bandSteering"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Validate() error = %q, want containing %q", err.Error(), want)
		}
	}
}
