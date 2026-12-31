package ap515

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// redactedPlaceholder replaces secret values in text shown to users or logs.
const redactedPlaceholder = "<redacted>"

// cliSecretMarkers are CLI/config keys whose following value is treated as a
// secret by redactCLIValues, even when it is not in the explicit secret list.
var cliSecretMarkers = []string{
	"wpa-passphrase",
	"wpa_passphrase",
	"admin-password",
	"admin_password",
	"passwd",
	"key",
}

// Redact returns s with every occurrence of each non-empty secret replaced by
// "<redacted>", longest secrets first so overlapping secrets redact cleanly.
// It also replaces the token following known CLI secret markers (key,
// wpa-passphrase, passwd, admin-password) as defense in depth for CLI text.
// Secrets must never reach logs or UI: pass output through Redact before
// logging or displaying any text that may contain them.
func Redact(s string, secrets ...string) string {
	vals := make([]string, 0, len(secrets))
	for _, secret := range secrets {
		if secret != "" {
			vals = append(vals, secret)
		}
	}
	sort.SliceStable(vals, func(i, j int) bool {
		return len(vals[i]) > len(vals[j])
	})
	for _, secret := range vals {
		s = strings.ReplaceAll(s, secret, redactedPlaceholder)
	}
	return redactCLIValues(s)
}

// RedactSecrets is Redact using all values from sec. Secrets must never reach
// logs or UI, so apply it to any text derived from device output before
// logging or displaying that text.
func RedactSecrets(s string, sec Secrets) string {
	return Redact(s, sec.Values()...)
}

// Values returns the non-empty secret values in sec: the admin password, the
// RADIUS secret, then PSKs in index order. The returned values are secrets
// and must never reach logs or UI directly.
func (s Secrets) Values() []string {
	var out []string
	if s.AdminPassword != "" {
		out = append(out, s.AdminPassword)
	}
	if s.RadiusSecret != "" {
		out = append(out, s.RadiusSecret)
	}
	if len(s.PSKs) > 0 {
		indexes := make([]int, 0, len(s.PSKs))
		for idx := range s.PSKs {
			indexes = append(indexes, idx)
		}
		sort.Ints(indexes)
		for _, idx := range indexes {
			if v := s.PSKs[idx]; v != "" {
				out = append(out, v)
			}
		}
	}
	return out
}

// redactCLIValues replaces, regex-free, the value token after each CLI secret
// marker in s. A quoted value keeps its quotes; a bare value runs to the next
// whitespace or end of line.
func redactCLIValues(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if !isWordBefore(s, i) {
			if valStart, ok := cliValueStart(s, i); ok {
				b.WriteString(s[i:valStart])
				i = writeRedactedValue(&b, s, valStart)
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// writeRedactedValue writes the placeholder for the token at start in s and
// returns the index just past that token.
func writeRedactedValue(b *strings.Builder, s string, start int) int {
	if s[start] == '"' || s[start] == '\'' {
		quote := s[start]
		end := start + 1
		for end < len(s) && s[end] != quote && s[end] != '\n' && s[end] != '\r' {
			end++
		}
		b.WriteByte(quote)
		b.WriteString(redactedPlaceholder)
		if end < len(s) && s[end] == quote {
			b.WriteByte(quote)
			return end + 1
		}
		return end
	}
	end := start
	for end < len(s) && s[end] != ' ' && s[end] != '\t' && s[end] != '\n' && s[end] != '\r' {
		end++
	}
	b.WriteString(redactedPlaceholder)
	return end
}

// cliValueStart reports whether a CLI secret marker starts at i in s and, if
// so, returns the index of its value. The marker must be followed by a
// separator (space, tab, '=', or ':') and a value on the same line.
func cliValueStart(s string, i int) (int, bool) {
	for _, marker := range cliSecretMarkers {
		if i+len(marker) > len(s) || !strings.EqualFold(s[i:i+len(marker)], marker) {
			continue
		}
		j := i + len(marker)
		if j >= len(s) || !isSeparator(s[j]) {
			continue
		}
		k := j
		for k < len(s) && isSeparator(s[k]) {
			k++
		}
		if k < len(s) && s[k] != '\n' && s[k] != '\r' {
			return k, true
		}
	}
	return 0, false
}

func isSeparator(c byte) bool {
	return c == ' ' || c == '\t' || c == '=' || c == ':'
}

// isWordBefore reports whether a letter, digit, or '_' immediately precedes
// index i in s, so markers embedded in words (e.g. "key" in "monkey") do not
// trigger CLI redaction.
func isWordBefore(s string, i int) bool {
	if i == 0 {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}
