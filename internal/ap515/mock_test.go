package ap515

import (
	"context"
	"strings"
	"testing"
)

func TestMockShowNetworkAndRunning(t *testing.T) {
	ctx := context.Background()
	m := NewMockClient(DefaultDesired())

	network, err := m.Show(ctx, "show network", Secrets{})
	if err != nil {
		t.Fatalf("Show(show network) error: %v", err)
	}
	for _, want := range []string{"ESSID: nix2twink", "AP-solut Vodka"} {
		if !strings.Contains(network, want) {
			t.Errorf("show network = %q, want substring %q", network, want)
		}
	}

	running, err := m.Show(ctx, "show running-config", Secrets{})
	if err != nil {
		t.Fatalf("Show(show running-config) error: %v", err)
	}
	for _, want := range []string{"nix2twink-radius", "band-steering-mode prefer-higher-band", "wide-bands 5ghz"} {
		if !strings.Contains(running, want) {
			t.Errorf("show running-config = %q, want substring %q", running, want)
		}
	}

	version, err := m.Show(ctx, "show version", Secrets{})
	if err != nil {
		t.Fatalf("Show(show version) error: %v", err)
	}
	if !strings.Contains(version, "mock") {
		t.Errorf("show version = %q, want substring %q", version, "mock")
	}
}

func TestMockApplyUpdatesStateAndNeverLeaksSecrets(t *testing.T) {
	ctx := context.Background()
	sec := Secrets{
		RadiusSecret: "TOPSECRET-RADIUS-1",
		PSKs:         map[int]string{1: "TOPSECRET-PSK"},
	}

	cfg := DefaultDesired()
	if len(cfg.SSIDs) < 2 {
		t.Fatalf("DefaultDesired has %d SSIDs, want at least 2", len(cfg.SSIDs))
	}
	cfg.SSIDs[0].Profile = "neu2twink"
	cfg.SSIDs[0].ESSID = "neu2twink"
	cfg.SSIDs[1].PassphraseSet = true

	m := NewMockClient(DefaultDesired())
	res, err := m.Apply(ctx, cfg, sec)
	if err != nil {
		t.Fatalf("Apply error: %v", err)
	}

	st := m.State()
	if len(st.SSIDs) == 0 {
		t.Fatalf("State has no SSIDs")
	}
	if st.SSIDs[0].ESSID != "neu2twink" || st.SSIDs[0].Profile != "neu2twink" {
		t.Errorf("State SSIDs[0] = %+v, want Profile and ESSID %q", st.SSIDs[0], "neu2twink")
	}

	if !strings.Contains(res.CLI, redactedPlaceholder) && !strings.Contains(res.CLI, "__AP515_RADIUS_SECRET__") {
		t.Errorf("Apply CLI = %q, want secret placeholder", res.CLI)
	}
	for _, secret := range []string{sec.RadiusSecret, sec.PSKs[1]} {
		if strings.Contains(res.CLI, secret) {
			t.Errorf("Apply CLI leaks secret %q: %q", secret, res.CLI)
		}
	}

	if !strings.Contains(res.ShowNetwork, "neu2twink") {
		t.Errorf("Apply ShowNetwork = %q, want substring %q", res.ShowNetwork, "neu2twink")
	}

	running, err := m.Show(ctx, "show running-config", sec)
	if err != nil {
		t.Fatalf("Show(show running-config) after Apply error: %v", err)
	}
	for _, secret := range []string{sec.RadiusSecret, sec.PSKs[1]} {
		if strings.Contains(running, secret) {
			t.Errorf("show running-config after Apply leaks secret %q: %q", secret, running)
		}
	}
}

func TestMockFailModes(t *testing.T) {
	ctx := context.Background()

	for _, mode := range []string{"login", "config", "verify"} {
		t.Run(mode, func(t *testing.T) {
			m := NewMockClient(DefaultDesired())
			m.FailMode = mode
			if _, err := m.Apply(ctx, DefaultDesired(), Secrets{}); err == nil {
				t.Errorf("Apply with FailMode %q succeeded, want error", mode)
			}
		})
	}

	m := NewMockClient(DefaultDesired())
	if _, err := m.Show(ctx, "show blah", Secrets{}); err == nil {
		t.Error("Show(show blah) succeeded, want error")
	}
}

func TestMockStateIsCopy(t *testing.T) {
	m := NewMockClient(DefaultDesired())

	st := m.State()
	if len(st.SSIDs) == 0 {
		t.Fatalf("State has no SSIDs")
	}
	st.SSIDs[0].ESSID = "mutated"
	st.SSIDs[0].Profile = "mutated"

	again := m.State()
	if len(again.SSIDs) == 0 {
		t.Fatalf("State has no SSIDs")
	}
	if again.SSIDs[0].ESSID != "nix2twink" || again.SSIDs[0].Profile != "nix2twink" {
		t.Errorf("State after mutating returned copy = %+v, want ESSID/Profile %q", again.SSIDs[0], "nix2twink")
	}
}
