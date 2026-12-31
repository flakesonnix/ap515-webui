package ap515

import (
	"strconv"
	"strings"
)

// RunningConfig is the parsed subset of `show running-config`.
type RunningConfig struct {
	RadiusServer *RadiusServer `json:"radiusServer"`
	SSIDs        []SSID        `json:"ssids"`
	Radio        Radio         `json:"radio"`
	HasRadio     bool          `json:"hasRadio"`
}

const (
	stateNone = iota
	stateAuthServer
	stateSSIDProfile
	stateARM
)

// ParseRunningConfig parses Aruba Instant running-config text tolerantly:
// unknown lines are ignored and missing values keep their defaults.
func ParseRunningConfig(text string) RunningConfig {
	var cfg RunningConfig
	state := stateNone
	var currentSSID SSID
	mdidSeen := false

	finalizeSSID := func() {
		if state != stateSSIDProfile {
			return
		}
		if currentSSID.Dot11r && !mdidSeen {
			currentSSID.MDID = 1
		}
		cfg.SSIDs = append(cfg.SSIDs, currentSSID)
		currentSSID = SSID{}
		mdidSeen = false
	}

	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if line == "exit" {
			finalizeSSID()
			state = stateNone
			continue
		}
		if rest, ok := restAfter(line, "wlan auth-server"); ok {
			finalizeSSID()
			cfg.RadiusServer = &RadiusServer{Name: unquote(rest)}
			state = stateAuthServer
			continue
		}
		if rest, ok := restAfter(line, "wlan ssid-profile"); ok {
			finalizeSSID()
			currentSSID = SSID{
				Profile: unquote(rest),
				RFBand:  "all",
				MDID:    1,
			}
			mdidSeen = false
			state = stateSSIDProfile
			continue
		}
		if line == "arm" {
			finalizeSSID()
			cfg.HasRadio = true
			state = stateARM
			continue
		}

		switch state {
		case stateAuthServer:
			if cfg.RadiusServer == nil {
				continue
			}
			// Never parse the shared secret.
			if _, ok := restAfter(line, "key"); ok {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			switch fields[0] {
			case "ip":
				cfg.RadiusServer.Host = unquote(fields[1])
			case "port":
				if n, ok := parseFirstInt(fields[1]); ok {
					cfg.RadiusServer.Port = n
				}
			case "acctport":
				if n, ok := parseFirstInt(fields[1]); ok {
					cfg.RadiusServer.AcctPort = n
				}
			case "timeout":
				if n, ok := parseFirstInt(fields[1]); ok {
					cfg.RadiusServer.Timeout = n
				}
			case "retry-count":
				if n, ok := parseFirstInt(fields[1]); ok {
					cfg.RadiusServer.RetryCount = n
				}
			}

		case stateSSIDProfile:
			fields := strings.Fields(line)
			if rest, ok := restAfter(line, "essid"); ok {
				currentSSID.ESSID = unquote(rest)
			} else if rest, ok := restAfter(line, "opmode"); ok {
				switch firstToken(rest) {
				case "wpa2-aes":
					currentSSID.Type = "enterprise"
				case "wpa2-psk-aes":
					currentSSID.Type = "encrypted"
				}
			} else if rest, ok := restAfter(line, "auth-server"); ok {
				currentSSID.AuthServer = unquote(rest)
			} else if _, ok := restAfter(line, "wpa-passphrase"); ok {
				currentSSID.PassphraseSet = true
			} else if rest, ok := restAfter(line, "rf-band"); ok {
				currentSSID.RFBand = unquote(firstToken(rest))
			} else if rest, ok := restAfter(line, "mdid"); ok {
				if n, ok := parseFirstInt(rest); ok {
					currentSSID.MDID = n
					mdidSeen = true
				}
			} else if len(fields) >= 2 && fields[0] == "no" {
				switch fields[1] {
				case "dot11k":
					currentSSID.Dot11k = false
				case "dot11v":
					currentSSID.Dot11v = false
				case "dot11r":
					currentSSID.Dot11r = false
				case "mdid":
					currentSSID.Dot11r = false
					currentSSID.MDID = 0
					mdidSeen = true
				}
			} else if len(fields) >= 1 {
				switch fields[0] {
				case "enable":
					currentSSID.Enable = true
				case "disable":
					currentSSID.Enable = false
				case "dot11k":
					currentSSID.Dot11k = true
				case "dot11v":
					currentSSID.Dot11v = true
				case "dot11r":
					currentSSID.Dot11r = true
				}
			}

		case stateARM:
			fields := strings.Fields(line)
			if rest, ok := restAfter(line, "band-steering-mode"); ok {
				cfg.Radio.BandSteering = unquote(firstToken(rest))
			} else if rest, ok := restAfter(line, "band-steering"); ok {
				cfg.Radio.BandSteering = unquote(firstToken(rest))
			} else if rest, ok := restAfter(line, "air-time-fairness"); ok {
				cfg.Radio.AirTimeFairness = unquote(firstToken(rest))
			} else if rest, ok := restAfter(line, "min-tx-power"); ok {
				if n, ok := parseFirstInt(rest); ok {
					cfg.Radio.MinTxPower = n
				}
			} else if rest, ok := restAfter(line, "max-tx-power"); ok {
				if n, ok := parseFirstInt(rest); ok {
					cfg.Radio.MaxTxPower = n
				}
			} else if rest, ok := restAfter(line, "wide-bands"); ok {
				cfg.Radio.WideBands = parseWideBands(rest)
			} else if len(fields) >= 2 && fields[0] == "no" {
				switch fields[1] {
				case "client-aware":
					cfg.Radio.ClientAware = false
				case "scanning":
					cfg.Radio.Scanning = false
				case "80mhz-support":
					cfg.Radio.Support80MHz = false
				case "160mhz-support":
					cfg.Radio.Support160MHz = false
				case "g-channels":
					cfg.Radio.GChannels = nil
				case "a-channels":
					cfg.Radio.AChannels = nil
				}
			} else if rest, ok := restAfter(line, "g-channels"); ok {
				cfg.Radio.GChannels = parseIntList(rest)
			} else if rest, ok := restAfter(line, "a-channels"); ok {
				cfg.Radio.AChannels = parseIntList(rest)
			} else if len(fields) >= 1 {
				switch fields[0] {
				case "client-aware":
					cfg.Radio.ClientAware = true
				case "scanning":
					cfg.Radio.Scanning = true
				case "80mhz-support":
					cfg.Radio.Support80MHz = true
				case "160mhz-support":
					cfg.Radio.Support160MHz = true
				}
			}
		}
	}
	finalizeSSID()
	return cfg
}

// ESSIDs returns the ESSIDs of all SSID profiles in order.
func (r RunningConfig) ESSIDs() []string {
	var out []string
	for _, s := range r.SSIDs {
		if s.ESSID != "" {
			out = append(out, s.ESSID)
		}
	}
	return out
}

// unquote removes surrounding double (or single) quotes, handling quoted
// values containing spaces. Unquoted values are returned whole (trimmed),
// so bare multi-word values survive as a single string.
func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) < 2 || (s[0] != '"' && s[0] != '\'') {
		return s
	}
	quote := s[0]
	var b strings.Builder
	b.Grow(len(s))
	for i := 1; i < len(s); i++ {
		c := s[i]
		if quote == '"' && c == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			default:
				b.WriteByte(s[i])
			}
			continue
		}
		if c == quote {
			return b.String()
		}
		b.WriteByte(c)
	}
	// Unterminated quote: return content gathered so far.
	return b.String()
}

// restAfter returns the trimmed remainder of line after keyword, requiring
// keyword to be the whole line or be followed by whitespace.
func restAfter(line, keyword string) (string, bool) {
	if line == keyword {
		return "", true
	}
	if strings.HasPrefix(line, keyword+" ") || strings.HasPrefix(line, keyword+"\t") {
		return strings.TrimSpace(line[len(keyword):]), true
	}
	return "", false
}

func firstToken(s string) string {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// parseFirstInt parses the first integer found in s.
func parseFirstInt(s string) (int, bool) {
	for _, tok := range strings.Fields(s) {
		if n, err := strconv.Atoi(strings.Trim(tok, ",;")); err == nil {
			return n, true
		}
	}
	// Fallback: extract the first digit run (with optional leading '-').
	start := -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		if isDigit || (c == '-' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9' && start < 0) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			if n, err := strconv.Atoi(s[start:i]); err == nil {
				return n, true
			}
			start = -1
		}
	}
	if start >= 0 {
		if n, err := strconv.Atoi(s[start:]); err == nil {
			return n, true
		}
	}
	return 0, false
}

func parseIntList(s string) []int {
	var out []int
	normalized := strings.ReplaceAll(s, ",", " ")
	for _, tok := range strings.Fields(normalized) {
		if n, err := strconv.Atoi(strings.Trim(tok, ",;")); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func parseWideBands(s string) []string {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil
	}
	switch strings.ToLower(t) {
	case "all":
		return []string{"24ghz", "5ghz", "6ghz"}
	case "none":
		return []string{}
	}
	out := make([]string, 0)
	normalized := strings.ReplaceAll(t, ",", " ")
	for _, p := range strings.Fields(normalized) {
		switch strings.ToLower(p) {
		case "all":
			out = append(out, "24ghz", "5ghz", "6ghz")
		case "none":
			// skip
		default:
			out = append(out, p)
		}
	}
	return out
}
