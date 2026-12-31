package ap515

import (
	"encoding/json"
	"math/rand"
	"strings"
	"testing"
)

// FuzzParseRunningConfig property-checks the tolerant parsers: no input
// may panic them, and the marshalled RunningConfig must never leak the
// token that follows a "key " in the input (the RADIUS shared secret).
func FuzzParseRunningConfig(f *testing.F) {
	f.Add("")
	f.Add("wlan auth-server x\n ip 1.2.3.4\n exit\n")
	// Fixture-like minimal arm block (see testdata/running_config.txt).
	f.Add("arm\n band-steering-mode prefer-higher-band\n min-tx-power 9\n max-tx-power 127\n air-time-fairness default-access\n client-aware\n scanning\n wide-bands 5ghz\n exit\n")
	f.Add("\x00\xff arm\nband-steering-mode bogus\n")
	longESSID := strings.Repeat("long-essid-", 64)
	f.Add("wlan ssid-profile \"long\"\n essid \"" + longESSID + "\"\n exit\n")
	// Exercises the key-token invariant on the seed corpus itself.
	f.Add("wlan auth-server x\n ip 1.2.3.4\n key supersecret\n exit\n")

	f.Fuzz(func(t *testing.T, s string) {
		rc := ParseRunningConfig(s)
		b, _ := json.Marshal(rc)

		if idx := strings.Index(s, "key "); idx >= 0 {
			rest := s[idx+len("key "):]
			if fields := strings.Fields(rest); len(fields) > 0 {
				raw := fields[0]
				token := strings.Trim(raw, "\"'")
				if token != "" && token != "<redacted>" && strings.Count(s, token) == 1 {
					// Re-parse with the token spliced out: if it still
					// shows up (JSON key names, defaults such as rf-band
					// "all", a value parsed from elsewhere), its presence
					// in b is not a leak of the key token.
					off := idx + len("key ") + strings.Index(rest, raw)
					baseline, _ := json.Marshal(ParseRunningConfig(s[:off] + s[off+len(raw):]))
					if !strings.Contains(string(baseline), token) && strings.Contains(string(b), token) {
						t.Errorf("marshalled config contains key token %q: %s (input %q)", token, b, s)
					}
				}
			}
		}

		// No-panic property for the other parsers; results discarded.
		_ = ParseShowNetwork(s)
		_ = ParseShowClients(s)
	})
}

// TestParsersNoPanicOnGarbage feeds deterministic pseudo-random garbage
// (printable + control mix, plus explicit invalid UTF-8) to all three
// parsers and fails if any of them panics.
func TestParsersNoPanicOnGarbage(t *testing.T) {
	runAll := func(input string) (panicked any) {
		defer func() { panicked = recover() }()
		_ = ParseRunningConfig(input)
		_ = ParseShowNetwork(input)
		_ = ParseShowClients(input)
		return nil
	}

	rng := rand.New(rand.NewSource(42))
	for i := 0; i < 200; i++ {
		buf := make([]byte, rng.Intn(4097)) // lengths 0..4096
		for j := range buf {
			if rng.Intn(4) == 0 {
				buf[j] = byte(rng.Intn(32)) // control bytes (incl. \n, \t, \0)
			} else {
				buf[j] = byte(32 + rng.Intn(95)) // printable ASCII
			}
		}
		input := string(buf)
		if p := runAll(input); p != nil {
			t.Fatalf("iteration %d: parser panicked (%v) on input %q", i, p, input)
		}
	}

	for _, input := range []string{
		string([]byte{0xff, 0xfe}),
		"\xff\xfe arm\nband-steering-mode bogus\n",
	} {
		if p := runAll(input); p != nil {
			t.Fatalf("parser panicked (%v) on invalid UTF-8 input %q", p, input)
		}
	}
}
