package ap515

import (
	"net"
	"regexp"
	"strconv"
	"strings"
)

// SSIDStatus describes one SSID reported by `show network`.
// Profile is left empty: firmware layouts for profile names vary too much
// for a tolerant parser to guess reliably.
type SSIDStatus struct {
	ESSID     string `json:"essid"`
	Profile   string `json:"profile"`
	RadioBand string `json:"radioBand"`
	Clients   int    `json:"clients"`
}

// ClientStation describes one row of `show clients list`.
type ClientStation struct {
	MAC    string `json:"mac"`
	IP     string `json:"ip"`
	ESSID  string `json:"essid"`
	Radio  string `json:"radio"`
	Signal int    `json:"signalDbm"`
	Type   string `json:"type"`
}

var (
	essidLineRE         = regexp.MustCompile(`(?i)\bessid\s*:\s*(.+)$`)
	quotedESSIDMarkerRE = regexp.MustCompile(`(?i)\b(?:essid|ssid)\s*[:=]\s*"([^"]+)"`)
	essidMarkerRE       = regexp.MustCompile(`(?i)\b(?:essid|ssid)\s*[:=]\s*([^\s,;]+)`)
	macTokenRE          = regexp.MustCompile(`^([0-9a-fA-F]{2}:){5}[0-9a-fA-F]{2}$`)
	ipv4RE              = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	signalDbmRE         = regexp.MustCompile(`(?i)^(-?\d+)dbm$`)
	signalLabelRE       = regexp.MustCompile(`(?i)^(?:rssi|signal)[:=]?(-?\d+)(?:dbm)?$`)
	intTokenRE          = regexp.MustCompile(`^-?\d+$`)
	dot11RE             = regexp.MustCompile(`(?i)^802\.11[0-9a-z/-]*$`)
	bandGHzRE           = regexp.MustCompile(`(?i)^\d+(?:\.\d+)?ghz$`)
	dateLikeRE          = regexp.MustCompile(`^\d{1,4}[-/]\d{1,2}[-/]\d{1,4}$`)
	timeLikeRE          = regexp.MustCompile(`^\d{1,2}:\d{2}(?::\d{2})?$`)
)

// bareTypeTokens are type tokens that may appear without an 802.11 prefix.
var bareTypeTokens = map[string]bool{
	"n": true, "ac": true, "ax": true, "be": true,
	"ht": true, "vht": true, "he": true,
}

// nonESSIDWords are header/role words that must never be mistaken for an
// ESSID by the longest-token fallback in ParseShowClients.
var nonESSIDWords = map[string]bool{
	"mac": true, "address": true, "ip": true, "ipv4": true, "ipv6": true,
	"essid": true, "ssid": true, "band": true, "radio": true, "rssi": true,
	"signal": true, "type": true, "client": true, "clients": true,
	"profile": true, "role": true, "state": true, "status": true,
	"up": true, "down": true, "online": true, "offline": true,
	"connected": true, "hostname": true, "host": true, "user": true,
	"username": true, "encryption": true, "auth": true, "mode": true,
	"channel": true, "vlan": true,
}

// ParseShowNetwork parses Aruba Instant `show network` output.
//
// The parser is deliberately tolerant: firmware revisions render this
// command differently (labelled lines, plain tables, multi-word column
// headers), so unknown layouts simply yield no results rather than errors.
//
// Strategies, in order:
//  1. Lines of the form `ESSID: <value>` / `essid: <v>` — the rest of the
//     line, trimmed, with surrounding quotes stripped.
//  2. Fallback, only used when no ESSID: lines were found: whitespace-split
//     table rows under a header line containing "ESSID". The ESSID column
//     index is taken from the header split; Band/Radio and Clients columns
//     are used when present and parseable.
//
// The table is also parsed when strategy 1 succeeds, but then only to fill
// RadioBand/Clients on matching ESSIDs (case-insensitive match); no extra
// SSIDs are added. Results are de-duplicated by ESSID, first-seen order is
// preserved. Profile is always left empty.
func ParseShowNetwork(text string) []SSIDStatus {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	table := parseNetworkTable(lines)
	tableByESSID := make(map[string]SSIDStatus, len(table))
	for _, st := range table {
		key := strings.ToLower(st.ESSID)
		if _, ok := tableByESSID[key]; !ok {
			tableByESSID[key] = st
		}
	}

	var out []SSIDStatus
	seen := make(map[string]bool)
	for _, line := range lines {
		m := essidLineRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		essid := stripQuotes(m[1])
		if essid == "" || isDashesOnly(essid) || strings.EqualFold(essid, "ESSID") {
			continue
		}
		if seen[essid] {
			continue
		}
		seen[essid] = true
		st := SSIDStatus{ESSID: essid}
		if t, ok := tableByESSID[strings.ToLower(essid)]; ok {
			st.RadioBand = t.RadioBand
			st.Clients = t.Clients
		}
		out = append(out, st)
	}
	if len(out) > 0 {
		return out
	}
	if len(table) > 0 {
		return table
	}
	return nil
}

// parseNetworkTable extracts SSID rows from whitespace tables headed by a
// line containing an ESSID column. It returns nil when no parseable table
// is present.
func parseNetworkTable(lines []string) []SSIDStatus {
	var out []SSIDStatus
	seen := make(map[string]bool)

	for i, line := range lines {
		header := tokenizeLine(line)
		essidIdx := tokenIndexContaining(header, "ESSID")
		if essidIdx < 0 || len(header) < 2 {
			continue
		}
		bandIdx := tokenIndexContaining(header, "BAND")
		if bandIdx < 0 {
			bandIdx = tokenIndexContaining(header, "RADIO")
		}
		clientsIdx := tokenIndexContaining(header, "CLIENT")
		hasProfile := tokenIndexContaining(header, "PROFILE") >= 0
		// Distinguish a real table header from a stray "ESSID: value" line:
		// require a plain ESSID token or at least one other known column.
		if !hasPlainESSIDToken(header) && bandIdx < 0 && clientsIdx < 0 && !hasProfile {
			continue
		}

		collected := 0
		for j := i + 1; j < len(lines); j++ {
			row := strings.TrimSpace(lines[j])
			if row == "" {
				if collected > 0 {
					break
				}
				continue
			}
			if isSeparatorLine(row) {
				continue
			}
			fields := tokenizeLine(row)
			if len(fields) == 0 {
				continue
			}
			if hasPlainESSIDToken(fields) {
				break // next header; the outer loop will handle it
			}
			if len(header) > 1 && len(fields) == 1 {
				continue // lone footer/heading word, not a table row
			}
			if len(fields) <= essidIdx {
				continue
			}
			essid := stripQuotes(fields[essidIdx])
			if essid == "" || isDashesOnly(essid) || strings.EqualFold(essid, "ESSID") {
				continue
			}
			if seen[essid] {
				continue
			}

			st := SSIDStatus{ESSID: essid}
			if bandIdx >= 0 && bandIdx < len(fields) {
				st.RadioBand = stripQuotes(fields[bandIdx])
			}
			if clientsIdx >= 0 && clientsIdx < len(fields) {
				if n, err := strconv.Atoi(stripQuotes(fields[clientsIdx])); err == nil {
					st.Clients = n
				}
			}
			// Heuristic fill only when a Band/Clients column exists but a
			// short row (e.g. under a multi-word header like
			// "Profile Name") leaves it out of range: look for a band-like
			// token, else the last integer token.
			if st.RadioBand == "" && bandIdx >= len(fields) {
				for k := essidIdx + 1; k < len(fields); k++ {
					if bandGHzRE.MatchString(fields[k]) || dot11RE.MatchString(fields[k]) {
						st.RadioBand = fields[k]
						break
					}
				}
			}
			if clientsIdx >= len(fields) {
				for k := len(fields) - 1; k > essidIdx; k-- {
					if n, err := strconv.Atoi(fields[k]); err == nil && n >= 0 {
						st.Clients = n
						break
					}
				}
			}

			seen[essid] = true
			out = append(out, st)
			collected++
		}
	}
	return out
}

// ParseShowClients parses Aruba Instant `show clients list` output.
//
// The parser is tolerant of firmware layout differences and never fails:
// unrecognised layouts simply yield no (or partial) rows.
//
// A row is anchored by a MAC-address token anywhere in the line. From the
// remaining tokens, best effort:
//   - IP: first token containing a valid IPv4 address.
//   - Signal: first token matching `<int>dBm`, a labelled `RSSI`/`signal`
//     value, or a plain integer in [-100, 0].
//   - Radio: a lone `g`/`a`/`b` token, or a `<x>GHz` token. An exact
//     `802.11a`/`802.11b`/`802.11g` token also derives Radio.
//   - Type: an `802.11...` token, or a bare `n`/`ac`/`ax`/`be`/... token.
//   - ESSID: value after an `essid`/`ssid` marker (`ESSID: foo`,
//     `ssid=foo`, or a following token); else the ESSID column of a
//     MAC+ESSID header when row and header token counts align; else the
//     longest remaining token that is not numeric, an IP/MAC, a signal,
//     a band/type token, a date/time, or a known header word.
//
// If no MAC-anchored rows are found, nil is returned.
func ParseShowClients(text string) []ClientStation {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	lines := strings.Split(text, "\n")

	// Optional header column for ESSID (only used when token counts align).
	headerFields, headerESSIDIdx := clientHeader(lines)

	var out []ClientStation
	for _, line := range lines {
		fields := tokenizeLine(line)
		macIdx := -1
		mac := ""
		for i, tok := range fields {
			if macTokenRE.MatchString(tok) {
				macIdx, mac = i, tok
				break
			}
		}
		if macIdx < 0 {
			continue
		}

		st := ClientStation{MAC: mac}
		if v := essidFromMarker(line, fields); v != "" {
			st.ESSID = v
		}

		signalSet := false
		for i, tok := range fields {
			if i == macIdx {
				continue
			}
			lower := strings.ToLower(tok)

			if st.IP == "" {
				if ip := ipv4RE.FindString(tok); ip != "" && isValidIPv4(ip) {
					st.IP = ip
					continue
				}
			}
			if m := signalDbmRE.FindStringSubmatch(tok); m != nil {
				if !signalSet {
					if n, err := strconv.Atoi(m[1]); err == nil {
						st.Signal, signalSet = n, true
					}
				}
				continue
			}
			if m := signalLabelRE.FindStringSubmatch(tok); m != nil {
				if !signalSet {
					if n, err := strconv.Atoi(m[1]); err == nil {
						st.Signal, signalSet = n, true
					}
				}
				continue
			}
			if intTokenRE.MatchString(tok) {
				if n, err := strconv.Atoi(tok); err == nil && n >= -100 && n <= 0 && !signalSet {
					st.Signal, signalSet = n, true
				}
				continue // numeric tokens are never ESSID candidates here
			}
			if lower == "a" || lower == "b" || lower == "g" {
				if st.Radio == "" {
					st.Radio = tok
				}
				continue
			}
			if bandGHzRE.MatchString(tok) {
				if st.Radio == "" {
					st.Radio = tok
				}
				continue
			}
			if dot11RE.MatchString(tok) {
				if st.Type == "" {
					st.Type = tok
				}
				if st.Radio == "" {
					suffix := strings.TrimPrefix(lower, "802.11")
					if suffix == "a" || suffix == "b" || suffix == "g" {
						st.Radio = suffix
					}
				}
				continue
			}
			if bareTypeTokens[lower] {
				if st.Type == "" {
					st.Type = tok
				}
				continue
			}
		}

		if st.ESSID == "" && headerESSIDIdx >= 0 && headerESSIDIdx != macIdx &&
			len(fields) == len(headerFields) && headerESSIDIdx < len(fields) {
			cand := fields[headerESSIDIdx]
			if !isLikelyNonESSIDToken(cand) {
				st.ESSID = cand
			}
		}
		if st.ESSID == "" {
			st.ESSID = longestESSIDCandidate(fields, macIdx)
		}

		out = append(out, st)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// SummarizeClients counts stations per ESSID. Stations with an empty ESSID
// are counted under the "" key, so the counts always sum to len(clients).
// It always returns a non-nil map (empty when clients is empty).
func SummarizeClients(clients []ClientStation) map[string]int {
	counts := make(map[string]int, len(clients))
	for _, c := range clients {
		counts[c.ESSID]++
	}
	return counts
}

// clientHeader finds the first line naming both a MAC and an ESSID column
// and returns its tokenized fields and ESSID column index (-1 if none).
func clientHeader(lines []string) ([]string, int) {
	for _, line := range lines {
		fields := tokenizeLine(line)
		if tokenIndexContaining(fields, "MAC") < 0 {
			continue
		}
		idx := tokenIndexExact(fields, "ESSID")
		if idx < 0 {
			idx = tokenIndexContaining(fields, "ESSID")
		}
		if idx >= 0 {
			return fields, idx
		}
	}
	return nil, -1
}

// essidFromMarker extracts an ESSID following an essid/ssid marker in the
// raw line or token stream. Returns "" when no usable marker is present.
func essidFromMarker(line string, fields []string) string {
	if m := quotedESSIDMarkerRE.FindStringSubmatch(line); m != nil {
		if v := stripQuotes(m[1]); v != "" {
			return v
		}
	}
	if m := essidMarkerRE.FindStringSubmatch(line); m != nil {
		if v := stripQuotes(m[1]); v != "" {
			return v
		}
	}
	for i, tok := range fields {
		label := strings.Trim(strings.ToLower(tok), ":=")
		if (label == "essid" || label == "ssid") && i+1 < len(fields) {
			cand := fields[i+1]
			if cand != "" && !isLikelyNonESSIDToken(cand) {
				return cand
			}
		}
	}
	return ""
}

// longestESSIDCandidate returns the longest token that plausibly is an
// ESSID (see ParseShowClients), or "" if there is none. Ties keep the
// first-seen token.
func longestESSIDCandidate(fields []string, macIdx int) string {
	best := ""
	for i, tok := range fields {
		if i == macIdx || isLikelyNonESSIDToken(tok) {
			continue
		}
		if len(tok) > len(best) {
			best = tok
		}
	}
	return best
}

// isLikelyNonESSIDToken reports whether tok is recognisably something
// other than an ESSID in a client row.
func isLikelyNonESSIDToken(tok string) bool {
	if tok == "" || isDashesOnly(tok) {
		return true
	}
	lower := strings.ToLower(tok)
	if macTokenRE.MatchString(tok) {
		return true
	}
	if ip := ipv4RE.FindString(tok); ip != "" && isValidIPv4(ip) {
		return true
	}
	if signalDbmRE.MatchString(tok) || signalLabelRE.MatchString(tok) {
		return true
	}
	if intTokenRE.MatchString(tok) {
		return true
	}
	if lower == "a" || lower == "b" || lower == "g" {
		return true
	}
	if bandGHzRE.MatchString(tok) || dot11RE.MatchString(tok) {
		return true
	}
	if bareTypeTokens[lower] || nonESSIDWords[lower] {
		return true
	}
	if dateLikeRE.MatchString(tok) || timeLikeRE.MatchString(tok) {
		return true
	}
	if strings.Contains(tok, "://") || strings.Contains(tok, ":") || strings.Contains(tok, "=") {
		return true // labelled values, URLs, leftover MAC fragments
	}
	return false
}

func isValidIPv4(s string) bool {
	ip := net.ParseIP(s)
	return ip != nil && ip.To4() != nil
}

// tokenizeLine splits a line on whitespace, commas, semicolons and pipes,
// trimming surrounding punctuation from each token.
func tokenizeLine(line string) []string {
	fields := strings.FieldsFunc(line, func(r rune) bool {
		switch r {
		case ' ', '\t', '\r', '\n', '\v', '\f', ',', ';', '|':
			return true
		default:
			return false
		}
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f = cleanToken(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func cleanToken(s string) string {
	return strings.Trim(s, ",;|\"'`()[]{}")
}

func stripQuotes(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, ",;")
	s = strings.Trim(s, "\"'`")
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, ",;")
	return strings.TrimSpace(s)
}

func isDashesOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r != '-' && r != '=' && r != '_' {
			return false
		}
	}
	return true
}

func isSeparatorLine(s string) bool {
	t := strings.TrimSpace(s)
	if t == "" {
		return false
	}
	for _, r := range t {
		switch r {
		case ' ', '\t', '\r', '-', '=', '_', '*', '~':
			continue
		default:
			return false
		}
	}
	return true
}

func cleanHeaderToken(s string) string {
	return strings.Trim(s, ":#()[]{}")
}

func tokenIndexExact(fields []string, want string) int {
	for i, f := range fields {
		if strings.EqualFold(cleanHeaderToken(f), want) {
			return i
		}
	}
	return -1
}

func tokenIndexContaining(fields []string, substr string) int {
	for i, f := range fields {
		if strings.Contains(strings.ToUpper(cleanHeaderToken(f)), substr) {
			return i
		}
	}
	return -1
}

func hasPlainESSIDToken(fields []string) bool {
	for _, f := range fields {
		if strings.EqualFold(f, "ESSID") {
			return true
		}
	}
	return false
}
