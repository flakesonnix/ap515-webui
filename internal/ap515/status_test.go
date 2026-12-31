package ap515

import (
	"os"
	"reflect"
	"testing"
)

func TestParseShowNetworkFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/show_network.txt")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	got := ParseShowNetwork(string(data))

	wantESSIDs := []string{"nix2twink", "AP-solut Vodka"}
	if len(got) != len(wantESSIDs) {
		t.Fatalf("ParseShowNetwork(fixture) returned %d entries, want %d: %+v", len(got), len(wantESSIDs), got)
	}
	for i, want := range wantESSIDs {
		if got[i].ESSID != want {
			t.Errorf("entries[%d].ESSID = %q, want %q (entries: %+v)", i, got[i].ESSID, want, got)
		}
	}
}

func TestParseShowNetworkEmpty(t *testing.T) {
	cases := map[string]string{
		"empty":   "",
		"garbage": "not show network output\nrandom lines here\nnothing parseable at all\n",
	}
	for name, text := range cases {
		if got := ParseShowNetwork(text); len(got) != 0 {
			t.Errorf("%s: ParseShowNetwork(%q) returned %d entries, want 0: %+v", name, text, len(got), got)
		}
	}
}

func TestParseShowClients(t *testing.T) {
	const sample = "aa:bb:cc:dd:ee:ff 10.8.0.50 nix2twink a -62dBm\n" +
		"11:22:33:44:55:66 10.8.0.51 nix2twink a\n"

	got := ParseShowClients(sample)
	if len(got) != 2 {
		t.Fatalf("ParseShowClients(sample) returned %d stations, want 2: %+v", len(got), got)
	}

	wantMACs := []string{"aa:bb:cc:dd:ee:ff", "11:22:33:44:55:66"}
	wantIPs := []string{"10.8.0.50", "10.8.0.51"}
	for i := range wantMACs {
		if got[i].MAC != wantMACs[i] {
			t.Errorf("stations[%d].MAC = %q, want %q", i, got[i].MAC, wantMACs[i])
		}
		if got[i].IP != wantIPs[i] {
			t.Errorf("stations[%d].IP = %q, want %q", i, got[i].IP, wantIPs[i])
		}
		if got[i].ESSID != "nix2twink" {
			t.Errorf("stations[%d].ESSID = %q, want %q", i, got[i].ESSID, "nix2twink")
		}
	}
	if got[0].Signal != -62 {
		t.Errorf("stations[0].Signal = %d, want -62", got[0].Signal)
	}
	if got[1].Signal != 0 {
		t.Errorf("stations[1].Signal = %d, want 0 (no signal token)", got[1].Signal)
	}

	wantSummary := map[string]int{"nix2twink": 2}
	if summary := SummarizeClients(got); !reflect.DeepEqual(summary, wantSummary) {
		t.Errorf("SummarizeClients(got) = %v, want %v", summary, wantSummary)
	}
}

func TestParseShowClientsNoMACs(t *testing.T) {
	const sample = "MAC IP ESSID Radio Signal\n" +
		"-- nix2twink a -62dBm\n" +
		"no clients connected\n"

	if got := ParseShowClients(sample); len(got) != 0 {
		t.Errorf("ParseShowClients(sample without MACs) returned %d stations, want 0: %+v", len(got), got)
	}
}
