package ap515

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// APClient talks to one Aruba Instant AP via its swarm.cgi web API
// (https://<ap>:4343/swarm.cgi): login with opcode=login, then
// opcode=config (multipart, CLI in the "cmd" file part) or opcode=show,
// then opcode=logout. The AP closes keep-alive connections abruptly
// (RST after the body), so response reads must tolerate trailing errors.
type APClient interface {
	Show(ctx context.Context, cmd string, sec Secrets) (string, error)
	Apply(ctx context.Context, cfg DesiredConfig, sec Secrets) (ApplyResult, error)
}

// ApplyResult is the outcome of a successful Apply. CLI holds the rendered
// config with secret placeholders intact (never substituted values), and
// ShowNetwork holds redacted `show network` output.
type ApplyResult struct {
	CLI         string `json:"cli"`
	ShowNetwork string `json:"showNetwork"`
	Message     string `json:"message"`
}

var (
	// fw 8.13 returns <data name="sid" pn="true">...</data>; older
	// firmware returns a plain <sid>...</sid> element.
	swarmSIDDataRE    = regexp.MustCompile(`<data[^>]*name=["']sid["'][^>]*>([^<]*)</data>`)
	swarmSIDTagRE     = regexp.MustCompile(`<sid[^>]*>([^<]*)</sid>`)
	pskPlaceholderRE  = regexp.MustCompile(`__AP515_PSK_(\d+)__`)
	placeholderRE     = regexp.MustCompile(`__AP515_[A-Z0-9_]+__`)
	radiusPlaceholder = "__AP515_RADIUS_SECRET__"
)

// ParseSID extracts the session id from a swarm.cgi login response body.
func ParseSID(body string) (string, error) {
	if m := swarmSIDDataRE.FindStringSubmatch(body); m != nil {
		if sid := strings.TrimSpace(m[1]); sid != "" {
			return sid, nil
		}
	}
	if m := swarmSIDTagRE.FindStringSubmatch(body); m != nil {
		if sid := strings.TrimSpace(m[1]); sid != "" {
			return sid, nil
		}
	}
	return "", fmt.Errorf("ap515: sid not found in login response")
}

// RealClient is an APClient for a real AP at BaseURL (e.g.
// "https://192.0.2.1:4343"; a trailing "/swarm.cgi" is also accepted).
type RealClient struct {
	BaseURL string
	User    string
	HTTP    *http.Client
}

// NewRealClient returns a RealClient using httpClient, or, when httpClient
// is nil, a client that skips TLS verification. The AP presents a
// self-signed certificate on its LAN management interface (:4343); this is
// the same trust as the previous shell implementation's `curl -k`, and this
// client is used only to talk to the AP.
func NewRealClient(baseURL, user string, httpClient *http.Client) *RealClient {
	if httpClient == nil {
		httpClient = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	}
	return &RealClient{BaseURL: baseURL, User: user, HTTP: httpClient}
}

var _ APClient = (*RealClient)(nil)

func (c *RealClient) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
}

func (c *RealClient) endpoint() string {
	base := strings.TrimRight(c.BaseURL, "/")
	if strings.HasSuffix(base, "/swarm.cgi") {
		return base
	}
	return base + "/swarm.cgi"
}

// Show logs in, runs cmd (e.g. "show network"), logs out, and returns the
// redacted output. Redaction matters: a real AP may print actual secret
// values (e.g. `key <value>` in running-config) that RedactSecrets strips
// by known value and by CLI marker pattern.
func (c *RealClient) Show(ctx context.Context, cmd string, sec Secrets) (string, error) {
	sid, err := c.login(ctx, sec)
	if err != nil {
		return "", err
	}
	defer func() { _ = c.logout(sid, sec) }()

	body, err := c.showWithSid(ctx, sid, cmd, sec)
	if err != nil {
		return "", err
	}
	return RedactSecrets(body, sec), nil
}

// Apply renders cfg, substitutes secrets into the placeholders, uploads it
// via opcode=config, then verifies every ESSID appears in `show network`.
func (c *RealClient) Apply(ctx context.Context, cfg DesiredConfig, sec Secrets) (ApplyResult, error) {
	// Validate secrets before any network traffic; errors name the SSID
	// index only, never a secret value.
	if sec.RadiusSecret == "" {
		return ApplyResult{}, fmt.Errorf("ap515: missing RADIUS secret")
	}
	for i, s := range cfg.SSIDs {
		if s.PassphraseSet {
			if v, ok := sec.PSKs[i]; !ok || v == "" {
				return ApplyResult{}, fmt.Errorf("ap515: missing PSK for SSID index %d", i)
			}
		}
	}

	rendered := Render(cfg)
	substituted, err := substitutePlaceholders(rendered, sec)
	if err != nil {
		return ApplyResult{}, err
	}

	sid, err := c.login(ctx, sec)
	if err != nil {
		return ApplyResult{}, err
	}
	defer func() { _ = c.logout(sid, sec) }()

	var form strings.Builder
	mw := multipart.NewWriter(&form)
	fields := [][2]string{
		{"opcode", "config"},
		{"sid", sid},
		{"ip", "127.0.0.1"},
		{"refresh", "false"},
		{"nocache", fmt.Sprintf("%d", time.Now().UnixNano())},
	}
	for _, f := range fields {
		if err := mw.WriteField(f[0], f[1]); err != nil {
			return ApplyResult{}, redactErr(err, sec)
		}
	}
	part, err := mw.CreateFormFile("cmd", "config.txt")
	if err != nil {
		return ApplyResult{}, redactErr(err, sec)
	}
	if _, err := io.WriteString(part, substituted); err != nil {
		return ApplyResult{}, redactErr(err, sec)
	}
	if err := mw.Close(); err != nil {
		return ApplyResult{}, redactErr(err, sec)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(), strings.NewReader(form.String()))
	if err != nil {
		return ApplyResult{}, redactErr(err, sec)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return ApplyResult{}, redactErr(err, sec)
	}
	body, err := readBodyTolerant(resp)
	resp.Body.Close()
	if err != nil {
		return ApplyResult{}, redactErr(err, sec)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || strings.Contains(body, "<error>") || strings.Contains(body, "Invalid Session") {
		return ApplyResult{}, fmt.Errorf("ap515: config rejected (status %s): %s", resp.Status, snippet2000(RedactSecrets(body, sec)))
	}

	showText, err := c.showWithSid(ctx, sid, "show network", sec)
	if err != nil {
		return ApplyResult{}, err
	}
	for _, s := range cfg.SSIDs {
		if !strings.Contains(showText, s.ESSID) {
			return ApplyResult{}, fmt.Errorf("verification failed: ESSID %q missing after apply", s.ESSID)
		}
	}

	return ApplyResult{
		CLI:         rendered,
		ShowNetwork: RedactSecrets(showText, sec),
		Message:     fmt.Sprintf("applied to %s and verified", c.BaseURL),
	}, nil
}

func (c *RealClient) login(ctx context.Context, sec Secrets) (string, error) {
	v := url.Values{}
	v.Set("opcode", "login")
	v.Set("user", c.User)
	v.Set("passwd", sec.AdminPassword)
	v.Set("ip", "127.0.0.1")
	v.Set("refresh", "false")

	body, err := c.postForm(ctx, c.endpoint(), v)
	if err != nil {
		return "", redactErr(err, sec)
	}
	sid, perr := ParseSID(body)
	if perr != nil || sid == "" {
		return "", fmt.Errorf("%s", RedactSecrets(fmt.Sprintf("ap515: login failed for user %q (admin password mismatch?)", c.User), sec))
	}
	return sid, nil
}

// logout uses its own background context so session cleanup still happens
// when the caller's context is already cancelled.
func (c *RealClient) logout(sid string, sec Secrets) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	v := url.Values{}
	v.Set("opcode", "logout")
	v.Set("sid", sid)
	v.Set("ip", "127.0.0.1")
	v.Set("refresh", "false")

	_, err := c.postForm(ctx, c.endpoint(), v)
	if err != nil {
		return redactErr(err, sec)
	}
	return nil
}

func (c *RealClient) showWithSid(ctx context.Context, sid, cmd string, sec Secrets) (string, error) {
	v := url.Values{}
	v.Set("opcode", "show")
	v.Set("cmd", cmd)
	v.Set("sid", sid)
	v.Set("ip", "127.0.0.1")
	v.Set("refresh", "false")
	v.Set("nocache", fmt.Sprintf("%d", time.Now().UnixNano()))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint()+"?"+v.Encode(), nil)
	if err != nil {
		return "", redactErr(err, sec)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", redactErr(err, sec)
	}
	body, err := readBodyTolerant(resp)
	resp.Body.Close()
	if err != nil {
		return "", redactErr(err, sec)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("ap515: show %q failed (status %s): %s", cmd, resp.Status, snippet2000(RedactSecrets(body, sec)))
	}
	return body, nil
}

func (c *RealClient) postForm(ctx context.Context, rawURL string, v url.Values) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, strings.NewReader(v.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	return readBodyTolerant(resp)
}

// readBodyTolerant reads the full body, ignoring the read error when some
// bytes were read: the AP RSTs keep-alive connections, which surfaces as a
// trailing read error after an otherwise complete body.
func readBodyTolerant(resp *http.Response) (string, error) {
	if resp.Body == nil {
		return "", nil
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil && len(b) == 0 {
		return "", err
	}
	return string(b), nil
}

// substitutePlaceholders replaces __AP515_RADIUS_SECRET__ and each
// __AP515_PSK_<i>__ placeholder in rendered CLI with the matching secret.
func substitutePlaceholders(text string, sec Secrets) (string, error) {
	if strings.Contains(text, radiusPlaceholder) {
		if sec.RadiusSecret == "" {
			return "", fmt.Errorf("ap515: missing RADIUS secret")
		}
		text = strings.ReplaceAll(text, radiusPlaceholder, sec.RadiusSecret)
	}
	for _, m := range pskPlaceholderRE.FindAllStringSubmatch(text, -1) {
		idx, err := strconv.Atoi(m[1])
		if err != nil {
			return "", fmt.Errorf("ap515: bad PSK placeholder %q", m[0])
		}
		v, ok := sec.PSKs[idx]
		if !ok || v == "" {
			return "", fmt.Errorf("ap515: missing PSK for SSID index %d", idx)
		}
		text = strings.ReplaceAll(text, m[0], v)
	}
	if left := placeholderRE.FindString(text); left != "" {
		return "", fmt.Errorf("ap515: unsubstituted placeholder %q in rendered config", left)
	}
	return text, nil
}

func redactErr(err error, sec Secrets) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s", RedactSecrets(err.Error(), sec))
}

func snippet2000(s string) string {
	const maxLen = 2000
	if len(s) > maxLen {
		return s[:maxLen]
	}
	return s
}
