package ap515

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// MockClient is a demo/test double implementing the same APClient interface
// as RealClient. It keeps the desired configuration in memory and generates
// canned `show ...` output from it, so the UI works (and can be demoed and
// tested) without a real AP: no network access is ever attempted and secret
// values are never embedded in the generated output.
type MockClient struct {
	mu       sync.Mutex
	state    DesiredConfig
	FailMode string // "", "login", "config", "verify"
}

// NewMockClient returns a MockClient initialised with a deep copy of initial.
func NewMockClient(initial DesiredConfig) *MockClient {
	return &MockClient{state: copyDesired(initial)}
}

// State returns a deep copy of the currently held configuration.
func (m *MockClient) State() DesiredConfig {
	m.mu.Lock()
	defer m.mu.Unlock()
	return copyDesired(m.state)
}

// Reset replaces the held configuration with a deep copy of cfg.
func (m *MockClient) Reset(cfg DesiredConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state = copyDesired(cfg)
}

// copyDesired returns a deep copy of cfg: all slices are copied so later
// mutation of either value cannot affect the other. Nil slices stay nil.
func copyDesired(cfg DesiredConfig) DesiredConfig {
	out := cfg
	if cfg.SSIDs != nil {
		out.SSIDs = make([]SSID, len(cfg.SSIDs))
		copy(out.SSIDs, cfg.SSIDs)
	}
	if cfg.Radio.GChannels != nil {
		out.Radio.GChannels = make([]int, len(cfg.Radio.GChannels))
		copy(out.Radio.GChannels, cfg.Radio.GChannels)
	}
	if cfg.Radio.AChannels != nil {
		out.Radio.AChannels = make([]int, len(cfg.Radio.AChannels))
		copy(out.Radio.AChannels, cfg.Radio.AChannels)
	}
	if cfg.Radio.WideBands != nil {
		out.Radio.WideBands = make([]string, len(cfg.Radio.WideBands))
		copy(out.Radio.WideBands, cfg.Radio.WideBands)
	}
	return out
}

// Show returns canned output generated from the held configuration. sec is
// ignored: the mock never embeds secret values in its output.
func (m *MockClient) Show(ctx context.Context, cmd string, sec Secrets) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailMode == "login" {
		return "", errors.New("mock: login failed")
	}
	switch cmd {
	case "show network":
		return m.showNetworkText(m.state), nil
	case "show running-config":
		return m.runningConfigText(m.state), nil
	case "show version":
		return "ArubaOS 8.13.3.0 (mock)\nAP 515 (AP-515 mock)\n", nil
	case "show clients list":
		return m.clientsText(m.state), nil
	default:
		return "", fmt.Errorf("mock: unsupported command %q", cmd)
	}
}

// Apply records cfg as the new mock state and returns the CLI a real push
// would send (Render(cfg), placeholders only) together with the
// `show network` output generated from the new state. sec is ignored:
// secret values are never embedded in the result.
func (m *MockClient) Apply(ctx context.Context, cfg DesiredConfig, sec Secrets) (ApplyResult, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return ApplyResult{}, err
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailMode == "login" {
		return ApplyResult{}, errors.New("mock: login failed")
	}
	if m.FailMode == "config" {
		return ApplyResult{}, errors.New("mock: AP rejected the configuration push")
	}

	m.state = copyDesired(cfg)

	networkText := m.showNetworkText(m.state)
	if m.FailMode == "verify" {
		// Simulate a push whose last enabled SSID did not stick: drop it
		// from the generated `show network` output, then let the
		// verification loop below report it missing.
		trimmed := copyDesired(m.state)
		for i := len(trimmed.SSIDs) - 1; i >= 0; i-- {
			if trimmed.SSIDs[i].Enable {
				trimmed.SSIDs = append(trimmed.SSIDs[:i], trimmed.SSIDs[i+1:]...)
				break
			}
		}
		networkText = m.showNetworkText(trimmed)
	}
	for _, s := range cfg.SSIDs {
		if !s.Enable || s.ESSID == "" {
			continue
		}
		if !strings.Contains(networkText, s.ESSID) {
			return ApplyResult{}, fmt.Errorf("verification failed: ESSID %q missing after apply", s.ESSID)
		}
	}

	return ApplyResult{
		CLI:         Render(cfg),
		ShowNetwork: networkText,
		Message:     "mock: applied in-memory (no AP contacted)",
	}, nil
}

// showNetworkText renders fixture-like `show network` output for cfg: one
// block per enabled SSID plus a summary with a fake client count.
func (m *MockClient) showNetworkText(cfg DesiredConfig) string {
	quote := func(s string) string {
		if strings.Contains(s, " ") {
			return fmt.Sprintf("%q", s)
		}
		return s
	}

	var b strings.Builder
	b.WriteString("show network\n\nNetwork Configuration\n---------------------\n")

	enabled := 0
	totalClients := 0
	for _, s := range cfg.SSIDs {
		if !s.Enable {
			continue
		}
		enabled++
		clients := 0
		if enabled == 1 {
			clients = 2
		}
		totalClients += clients
		fmt.Fprintf(&b, "ESSID: %s\n", quote(s.ESSID))
		b.WriteString("  Network: 192.168.10.0/24\n")
		b.WriteString("  AP Name: ap515-lab\n")
		b.WriteString("  Regulatory Domain: US\n")
		fmt.Fprintf(&b, "  Clients: %d\n", clients)
		b.WriteString("  Channel: 6 (2.4 GHz)\n")
		b.WriteString("  Tx Power: 18 dBm\n\n")
	}

	b.WriteString("Network Summary\n---------------\n")
	fmt.Fprintf(&b, "  Total Networks: %d\n", enabled)
	fmt.Fprintf(&b, "  Total Clients: %d\n", totalClients)
	b.WriteString("  AP Uptime: 12 days, 04:17:33\n")
	return b.String()
}

// runningConfigText renders fixture-like `show running-config` output for
// cfg. Secret values are always replaced by the literal <redacted>.
func (m *MockClient) runningConfigText(cfg DesiredConfig) string {
	var b strings.Builder
	b.WriteString("! Aruba Instant AP515 show running-config (mock)\n")

	r := cfg.RadiusServer
	fmt.Fprintf(&b, "wlan auth-server %s\n", enquote(r.Name))
	fmt.Fprintf(&b, " ip %s\n", r.Host)
	b.WriteString(" no radsec\n")
	fmt.Fprintf(&b, " port %d\n", r.Port)
	fmt.Fprintf(&b, " acctport %d\n", r.AcctPort)
	fmt.Fprintf(&b, " timeout %d\n", r.Timeout)
	fmt.Fprintf(&b, " retry-count %d\n", r.RetryCount)
	b.WriteString(" key <redacted>\n")
	b.WriteString(" exit\n")

	for _, s := range cfg.SSIDs {
		enterprise := s.Type == "enterprise"
		fmt.Fprintf(&b, "wlan ssid-profile %s\n", enquote(s.Profile))
		fmt.Fprintf(&b, " essid %s\n", enquote(s.ESSID))
		if s.Enable {
			b.WriteString(" enable\n")
		} else {
			b.WriteString(" disable\n")
		}
		b.WriteString(" type employee\n")
		if enterprise {
			b.WriteString(" opmode wpa2-aes\n")
		} else {
			b.WriteString(" opmode wpa2-psk-aes\n")
		}
		if enterprise && s.AuthServer != "" {
			fmt.Fprintf(&b, " auth-server %s\n", enquote(s.AuthServer))
		}
		if s.PassphraseSet {
			b.WriteString(" wpa-passphrase \"<redacted>\"\n")
		}
		fmt.Fprintf(&b, " rf-band %s\n", s.RFBand)
		fmt.Fprintf(&b, " %s\n", boolCmd("dot11k", s.Dot11k))
		fmt.Fprintf(&b, " %s\n", boolCmd("dot11v", s.Dot11v))
		fmt.Fprintf(&b, " %s\n", boolCmd("dot11r", s.Dot11r))
		// Omit mdid when it equals the parser default (1) without dot11r,
		// mirroring fixture output; otherwise emit it so it round-trips.
		if s.Dot11r || s.MDID != 1 {
			fmt.Fprintf(&b, " mdid %d\n", s.MDID)
		}
		b.WriteString(" exit\n")
	}

	rad := cfg.Radio
	var wideBands string
	switch {
	case len(rad.WideBands) == 0:
		wideBands = "none"
	case len(rad.WideBands) == 3 && containsString(rad.WideBands, "24ghz") && containsString(rad.WideBands, "5ghz") && containsString(rad.WideBands, "6ghz"):
		wideBands = "all"
	default:
		wideBands = strings.Join(rad.WideBands, ",")
	}

	b.WriteString("arm\n")
	if rad.GChannels != nil {
		fmt.Fprintf(&b, " g-channels %s\n", joinInts(rad.GChannels))
	} else {
		b.WriteString(" no g-channels\n")
	}
	if rad.AChannels != nil {
		fmt.Fprintf(&b, " a-channels %s\n", joinInts(rad.AChannels))
	} else {
		b.WriteString(" no a-channels\n")
	}
	fmt.Fprintf(&b, " band-steering-mode %s\n", rad.BandSteering)
	fmt.Fprintf(&b, " min-tx-power %d\n", rad.MinTxPower)
	fmt.Fprintf(&b, " max-tx-power %d\n", rad.MaxTxPower)
	fmt.Fprintf(&b, " air-time-fairness %s\n", rad.AirTimeFairness)
	fmt.Fprintf(&b, " %s\n", boolCmd("client-aware", rad.ClientAware))
	fmt.Fprintf(&b, " %s\n", boolCmd("scanning", rad.Scanning))
	fmt.Fprintf(&b, " wide-bands %s\n", wideBands)
	fmt.Fprintf(&b, " %s\n", boolCmd("80mhz-support", rad.Support80MHz))
	fmt.Fprintf(&b, " %s\n", boolCmd("160mhz-support", rad.Support160MHz))
	b.WriteString(" exit\n")
	return b.String()
}

// clientsText renders two canned client rows on the first SSID's ESSID.
func (m *MockClient) clientsText(cfg DesiredConfig) string {
	essid := "-"
	if len(cfg.SSIDs) > 0 && cfg.SSIDs[0].ESSID != "" {
		essid = cfg.SSIDs[0].ESSID
	}
	var b strings.Builder
	b.WriteString("MAC IP ESSID Radio Signal\n")
	fmt.Fprintf(&b, "aa:bb:cc:dd:ee:01 10.8.0.50 %s a -55dBm\n", essid)
	fmt.Fprintf(&b, "aa:bb:cc:dd:ee:02 10.8.0.51 %s a -62dBm\n", essid)
	return b.String()
}
