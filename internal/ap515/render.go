package ap515

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var bareTokenRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

func enquote(s string) string {
	if bareTokenRe.MatchString(s) {
		return s
	}
	return "\"" + s + "\""
}

func boolCmd(name string, enabled bool) string {
	if enabled {
		return name
	}
	return "no " + name
}

func joinInts(xs []int) string {
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = strconv.Itoa(x)
	}
	return strings.Join(parts, ",")
}

func containsString(xs []string, target string) bool {
	for _, x := range xs {
		if x == target {
			return true
		}
	}
	return false
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func Render(cfg DesiredConfig) string {
	var lines []string

	r := cfg.RadiusServer
	lines = append(lines,
		"wlan auth-server "+enquote(r.Name),
		"ip "+r.Host,
		"no radsec",
		fmt.Sprintf("port %d", r.Port),
		fmt.Sprintf("acctport %d", r.AcctPort),
		fmt.Sprintf("timeout %d", r.Timeout),
		fmt.Sprintf("retry-count %d", r.RetryCount),
		"key __AP515_RADIUS_SECRET__",
		"exit",
	)

	for i, s := range cfg.SSIDs {
		enterprise := s.Type == "enterprise"
		encrypted := s.Type == "encrypted"

		enable := "disable"
		if s.Enable {
			enable = "enable"
		}
		opmode := "opmode wpa2-psk-aes"
		if enterprise {
			opmode = "opmode wpa2-aes"
		}
		mdid := "no mdid"
		if s.Dot11r {
			mdid = fmt.Sprintf("mdid %d", s.MDID)
		}

		lines = append(lines,
			"wlan ssid-profile "+enquote(s.Profile),
			"essid "+enquote(s.ESSID),
			enable,
			"type employee",
			opmode,
		)
		if enterprise && s.AuthServer != "" {
			lines = append(lines, "auth-server "+enquote(s.AuthServer))
		}
		if encrypted && s.PassphraseSet {
			lines = append(lines, fmt.Sprintf("wpa-passphrase \"__AP515_PSK_%d__\"", i))
		}
		lines = append(lines,
			"rf-band "+s.RFBand,
			boolCmd("dot11k", s.Dot11k),
			boolCmd("dot11v", s.Dot11v),
			boolCmd("dot11r", s.Dot11r),
			mdid,
			"exit",
		)
	}

	rad := cfg.Radio
	wide := append([]string(nil), rad.WideBands...)
	sort.Strings(wide)
	var wideBands string
	switch {
	case len(wide) == 0:
		wideBands = "none"
	case equalStrings(wide, []string{"24ghz", "5ghz", "6ghz"}):
		wideBands = "all"
	default:
		wideBands = strings.Join(wide, ",")
	}
	support80 := rad.Support80MHz && (containsString(rad.WideBands, "5ghz") || containsString(rad.WideBands, "6ghz"))
	support160 := rad.Support160MHz && support80

	gChannels := "no g-channels"
	if rad.GChannels != nil {
		gChannels = "g-channels " + joinInts(rad.GChannels)
	}
	aChannels := "no a-channels"
	if rad.AChannels != nil {
		aChannels = "a-channels " + joinInts(rad.AChannels)
	}

	lines = append(lines,
		"arm",
		gChannels,
		aChannels,
		"band-steering "+rad.BandSteering,
		fmt.Sprintf("min-tx-power %d", rad.MinTxPower),
		fmt.Sprintf("max-tx-power %d", rad.MaxTxPower),
		"air-time-fairness "+rad.AirTimeFairness,
		boolCmd("client-aware", rad.ClientAware),
		boolCmd("scanning", rad.Scanning),
		"wide-bands "+wideBands,
		boolCmd("80mhz-support", support80),
		boolCmd("160mhz-support", support160),
		"exit",
	)

	return strings.Join(lines, "\n") + "\n"
}
