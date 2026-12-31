package ap515

import (
	"errors"
	"fmt"
	"net"
	"strings"
)

// Validate checks cfg against the ap515 apply-safety rules. It collects all
// problems and returns them joined with errors.Join; each message is prefixed
// with the field path (e.g. "radiusServer.port: ..."). It returns nil when
// cfg is valid.
func Validate(cfg DesiredConfig) error {
	var errs []error

	// RadiusServer
	rs := cfg.RadiusServer
	if rs.Name == "" {
		errs = append(errs, fmt.Errorf("radiusServer.name: must not be empty"))
	} else {
		if runeCount(rs.Name) > 63 {
			errs = append(errs, fmt.Errorf("radiusServer.name: must be at most 63 characters, got %d", runeCount(rs.Name)))
		}
		if hasQuoteOrControl(rs.Name) {
			errs = append(errs, fmt.Errorf("radiusServer.name: must not contain '\"' or newline/control characters"))
		}
	}
	if ip := net.ParseIP(rs.Host); ip == nil || ip.To4() == nil {
		errs = append(errs, fmt.Errorf("radiusServer.host: must be a valid IPv4 address, got %q", rs.Host))
	}
	if rs.Port < 1 || rs.Port > 65535 {
		errs = append(errs, fmt.Errorf("radiusServer.port: must be in 1..65535, got %d", rs.Port))
	}
	if rs.AcctPort < 1 || rs.AcctPort > 65535 {
		errs = append(errs, fmt.Errorf("radiusServer.acctPort: must be in 1..65535, got %d", rs.AcctPort))
	}
	if rs.Timeout < 1 || rs.Timeout > 30 {
		errs = append(errs, fmt.Errorf("radiusServer.timeout: must be in 1..30, got %d", rs.Timeout))
	}
	if rs.RetryCount < 0 || rs.RetryCount > 10 {
		errs = append(errs, fmt.Errorf("radiusServer.retryCount: must be in 0..10, got %d", rs.RetryCount))
	}

	// SSIDs
	if len(cfg.SSIDs) < 1 {
		errs = append(errs, fmt.Errorf("ssids: must contain at least 1 ssid, got %d", len(cfg.SSIDs)))
	}
	if len(cfg.SSIDs) > 16 {
		errs = append(errs, fmt.Errorf("ssids: must contain at most 16 ssids, got %d", len(cfg.SSIDs)))
	}

	seenProfiles := make(map[string]int)
	seenESSIDs := make(map[string]int)

	for i, s := range cfg.SSIDs {
		if s.Profile == "" {
			errs = append(errs, fmt.Errorf("ssids[%d].profile: must not be empty", i))
		} else {
			if runeCount(s.Profile) > 63 {
				errs = append(errs, fmt.Errorf("ssids[%d].profile: must be at most 63 characters, got %d", i, runeCount(s.Profile)))
			}
			if hasQuoteOrControl(s.Profile) {
				errs = append(errs, fmt.Errorf("ssids[%d].profile: must not contain '\"' or newline/control characters", i))
			}
			if prev, ok := seenProfiles[s.Profile]; ok {
				errs = append(errs, fmt.Errorf("ssids[%d].profile: duplicate profile %q of ssids[%d].profile", i, s.Profile, prev))
			} else {
				seenProfiles[s.Profile] = i
			}
		}

		if s.ESSID == "" {
			errs = append(errs, fmt.Errorf("ssids[%d].essid: must not be empty", i))
		} else {
			if len(s.ESSID) > 32 {
				errs = append(errs, fmt.Errorf("ssids[%d].essid: must be at most 32 bytes, got %d", i, len(s.ESSID)))
			}
			if hasQuoteOrControl(s.ESSID) {
				errs = append(errs, fmt.Errorf("ssids[%d].essid: must not contain '\"' or newline/control characters", i))
			}
			if prev, ok := seenESSIDs[s.ESSID]; ok {
				errs = append(errs, fmt.Errorf("ssids[%d].essid: duplicate essid %q of ssids[%d].essid", i, s.ESSID, prev))
			} else {
				seenESSIDs[s.ESSID] = i
			}
		}

		switch s.Type {
		case "enterprise":
			if s.AuthServer == "" {
				errs = append(errs, fmt.Errorf("ssids[%d].authServer: must not be empty for enterprise ssids", i))
			}
		case "encrypted":
			if s.AuthServer != "" {
				errs = append(errs, fmt.Errorf("ssids[%d].authServer: must be empty for encrypted ssids (AuthServer must be cleared for encrypted type), got %q", i, s.AuthServer))
			}
		default:
			errs = append(errs, fmt.Errorf("ssids[%d].type: must be one of \"enterprise\" or \"encrypted\", got %q", i, s.Type))
		}

		switch s.RFBand {
		case "all", "a", "g":
		default:
			errs = append(errs, fmt.Errorf("ssids[%d].rfBand: must be one of \"all\", \"a\" or \"g\", got %q", i, s.RFBand))
		}

		if s.Dot11r && (s.MDID < 1 || s.MDID > 65535) {
			errs = append(errs, fmt.Errorf("ssids[%d].mdid: must be in 1..65535 when dot11r is enabled, got %d", i, s.MDID))
		}
	}

	// Radio
	r := cfg.Radio

	seenBands := make(map[string]int)
	for i, b := range r.WideBands {
		switch b {
		case "24ghz", "5ghz", "6ghz":
		default:
			errs = append(errs, fmt.Errorf("radio.wideBands[%d]: must be one of \"24ghz\", \"5ghz\" or \"6ghz\", got %q", i, b))
		}
		if prev, ok := seenBands[b]; ok {
			errs = append(errs, fmt.Errorf("radio.wideBands[%d]: duplicate band %q of radio.wideBands[%d]", i, b, prev))
		} else {
			seenBands[b] = i
		}
	}

	switch r.BandSteering {
	case "disable", "prefer-5ghz", "force-5ghz", "prefer-higher-band", "force-6ghz", "balance-bands":
	default:
		errs = append(errs, fmt.Errorf("radio.bandSteering: must be one of \"disable\", \"prefer-5ghz\", \"force-5ghz\", \"prefer-higher-band\", \"force-6ghz\" or \"balance-bands\", got %q", r.BandSteering))
	}

	switch r.AirTimeFairness {
	case "default-access", "fair-access", "preferred-access":
	default:
		errs = append(errs, fmt.Errorf("radio.airTimeFairness: must be one of \"default-access\", \"fair-access\" or \"preferred-access\", got %q", r.AirTimeFairness))
	}

	minTxOK := r.MinTxPower >= 0 && r.MinTxPower <= 127
	maxTxOK := r.MaxTxPower >= 0 && r.MaxTxPower <= 127
	if !minTxOK {
		errs = append(errs, fmt.Errorf("radio.minTxPower: must be in 0..127, got %d", r.MinTxPower))
	}
	if !maxTxOK {
		errs = append(errs, fmt.Errorf("radio.maxTxPower: must be in 0..127, got %d", r.MaxTxPower))
	}
	if minTxOK && maxTxOK && r.MinTxPower > r.MaxTxPower {
		errs = append(errs, fmt.Errorf("radio.minTxPower: must be <= radio.maxTxPower, got minTxPower %d > maxTxPower %d", r.MinTxPower, r.MaxTxPower))
	}

	seenG := make(map[int]int)
	for i, ch := range r.GChannels {
		if ch < 1 || ch > 14 {
			errs = append(errs, fmt.Errorf("radio.gChannels[%d]: must be in 1..14, got %d", i, ch))
		}
		if prev, ok := seenG[ch]; ok {
			errs = append(errs, fmt.Errorf("radio.gChannels[%d]: duplicate channel %d of radio.gChannels[%d]", i, ch, prev))
		} else {
			seenG[ch] = i
		}
	}

	seenA := make(map[int]int)
	for i, ch := range r.AChannels {
		if ch < 32 || ch > 233 {
			errs = append(errs, fmt.Errorf("radio.aChannels[%d]: must be in 32..233, got %d", i, ch))
		}
		if prev, ok := seenA[ch]; ok {
			errs = append(errs, fmt.Errorf("radio.aChannels[%d]: duplicate channel %d of radio.aChannels[%d]", i, ch, prev))
		} else {
			seenA[ch] = i
		}
	}

	if r.Support160MHz && !r.Support80MHz {
		errs = append(errs, fmt.Errorf("radio.support160MHz: requires radio.support80MHz to be enabled, but support80MHz is false"))
	}

	return errors.Join(errs...)
}

func runeCount(s string) int {
	n := 0
	for range s {
		n++
	}
	return n
}

func hasQuoteOrControl(s string) bool {
	if strings.ContainsRune(s, '"') {
		return true
	}
	for _, c := range s {
		if c < 0x20 || c == 0x7f {
			return true
		}
	}
	return false
}
