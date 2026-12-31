package ap515

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestMockRunningConfigRoundTrip(t *testing.T) {
	def := DefaultDesired()
	m := NewMockClient(def)
	out, err := m.Show(context.Background(), "show running-config", Secrets{})
	if err != nil {
		t.Fatalf("Show(show running-config) error: %v", err)
	}

	if strings.Contains(out, "__AP515") {
		t.Errorf("show running-config contains __AP515 placeholder, want concrete config: %q", out)
	}
	if !strings.Contains(out, "band-steering-mode") {
		t.Errorf("show running-config = %q, want substring %q", out, "band-steering-mode")
	}

	rc := ParseRunningConfig(out)

	if rc.RadiusServer == nil {
		t.Fatalf("ParseRunningConfig RadiusServer is nil, want %+v", def.RadiusServer)
	}
	if *rc.RadiusServer != def.RadiusServer {
		t.Errorf("RadiusServer = %+v, want %+v", *rc.RadiusServer, def.RadiusServer)
	}

	if len(rc.SSIDs) != 2 {
		t.Fatalf("len(SSIDs) = %d, want 2: %+v", len(rc.SSIDs), rc.SSIDs)
	}
	if got, want := rc.SSIDs[0], def.SSIDs[0]; got.Profile != want.Profile || got.ESSID != want.ESSID || got.Type != want.Type || got.AuthServer != want.AuthServer {
		t.Errorf("SSIDs[0] Profile/ESSID/Type/AuthServer = %q/%q/%q/%q, want %q/%q/%q/%q",
			got.Profile, got.ESSID, got.Type, got.AuthServer, want.Profile, want.ESSID, want.Type, want.AuthServer)
	}
	if rc.SSIDs[1].ESSID != "AP-solut Vodka" {
		t.Errorf("SSIDs[1].ESSID = %q, want %q", rc.SSIDs[1].ESSID, "AP-solut Vodka")
	}
	if rc.SSIDs[1].Type != "encrypted" {
		t.Errorf("SSIDs[1].Type = %q, want %q", rc.SSIDs[1].Type, "encrypted")
	}

	if !rc.HasRadio {
		t.Errorf("HasRadio = false, want true")
	}
	if rc.Radio.BandSteering != def.Radio.BandSteering {
		t.Errorf("Radio.BandSteering = %q, want %q", rc.Radio.BandSteering, def.Radio.BandSteering)
	}
	if rc.Radio.AirTimeFairness != def.Radio.AirTimeFairness {
		t.Errorf("Radio.AirTimeFairness = %q, want %q", rc.Radio.AirTimeFairness, def.Radio.AirTimeFairness)
	}
	if rc.Radio.MinTxPower != def.Radio.MinTxPower {
		t.Errorf("Radio.MinTxPower = %d, want %d", rc.Radio.MinTxPower, def.Radio.MinTxPower)
	}
	if rc.Radio.MaxTxPower != def.Radio.MaxTxPower {
		t.Errorf("Radio.MaxTxPower = %d, want %d", rc.Radio.MaxTxPower, def.Radio.MaxTxPower)
	}
	if rc.Radio.Support80MHz != def.Radio.Support80MHz {
		t.Errorf("Radio.Support80MHz = %v, want %v", rc.Radio.Support80MHz, def.Radio.Support80MHz)
	}
	if rc.Radio.Support160MHz != def.Radio.Support160MHz {
		t.Errorf("Radio.Support160MHz = %v, want %v", rc.Radio.Support160MHz, def.Radio.Support160MHz)
	}
	if rc.Radio.ClientAware != def.Radio.ClientAware {
		t.Errorf("Radio.ClientAware = %v, want %v", rc.Radio.ClientAware, def.Radio.ClientAware)
	}
	if rc.Radio.Scanning != def.Radio.Scanning {
		t.Errorf("Radio.Scanning = %v, want %v", rc.Radio.Scanning, def.Radio.Scanning)
	}
	if want := []string{"5ghz"}; !reflect.DeepEqual(rc.Radio.WideBands, want) {
		t.Errorf("Radio.WideBands = %#v, want %#v", rc.Radio.WideBands, want)
	}
}
