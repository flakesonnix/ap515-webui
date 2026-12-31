package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/flakesonnix/ap515-webui/internal/ap515"
	"github.com/flakesonnix/ap515-webui/internal/config"
	"github.com/flakesonnix/ap515-webui/internal/store"
)

// newServerTestServer returns a mock-mode test server backed by its own
// temporary store directory, so each test gets an isolated server/store.
func newServerTestServer(t *testing.T) *httptest.Server {
	t.Helper()

	cfg := config.Config{Mock: true, APURL: "mock://ap515", Timeout: 5 * time.Second}
	srv := New(cfg, ap515.NewMockClient(ap515.DefaultDesired()), store.New(t.TempDir()), nil)

	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func serverTestDo(t *testing.T, ts *httptest.Server, method, path string, body []byte) (int, string) {
	t.Helper()

	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, ts.URL+path, reader)
	if err != nil {
		t.Fatalf("NewRequest(%s %s): %v", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading %s %s response: %v", method, path, err)
	}
	return resp.StatusCode, string(b)
}

func serverTestJSON(t *testing.T, v any) []byte {
	t.Helper()

	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal request body: %v", err)
	}
	return b
}

func serverTestRequireStatus(t *testing.T, got, want int, body string) {
	t.Helper()

	if got != want {
		t.Fatalf("status = %d, want %d; body: %s", got, want, body)
	}
}

// serverTestHistory decodes a /api/history response, which may be either a
// bare JSON array of entries or an object wrapping them under "history"
// (or "entries").
func serverTestHistory(t *testing.T, body string) []store.HistoryEntry {
	t.Helper()

	trimmed := strings.TrimSpace(body)
	if strings.HasPrefix(trimmed, "[") {
		var entries []store.HistoryEntry
		if err := json.Unmarshal([]byte(trimmed), &entries); err != nil {
			t.Fatalf("decode history array: %v; body: %s", err, body)
		}
		return entries
	}

	var wrapped struct {
		History []store.HistoryEntry `json:"history"`
		Entries []store.HistoryEntry `json:"entries"`
	}
	if err := json.Unmarshal([]byte(trimmed), &wrapped); err != nil {
		t.Fatalf("decode history response: %v; body: %s", err, body)
	}
	if wrapped.History != nil {
		return wrapped.History
	}
	if wrapped.Entries != nil {
		return wrapped.Entries
	}
	t.Fatalf("history response has no history/entries field; body: %s", body)
	return nil
}

// serverTestCLI extracts the rendered CLI from a /api/render response,
// falling back to the raw body if it is not a JSON object with a cli field.
func serverTestCLI(body string) string {
	var v struct {
		CLI      string `json:"cli"`
		Rendered string `json:"rendered"`
	}
	if err := json.Unmarshal([]byte(body), &v); err == nil {
		if v.CLI != "" {
			return v.CLI
		}
		if v.Rendered != "" {
			return v.Rendered
		}
	}
	return body
}

func TestHealthz(t *testing.T) {
	ts := newServerTestServer(t)

	code, body := serverTestDo(t, ts, http.MethodGet, "/healthz", nil)
	serverTestRequireStatus(t, code, http.StatusOK, body)

	if !strings.Contains(body, `"ok":true`) {
		t.Errorf("healthz body = %s, want it to contain %q", body, `"ok":true`)
	}
	if !strings.Contains(body, `"mock":true`) {
		t.Errorf("healthz body = %s, want it to contain %q", body, `"mock":true`)
	}
}

func TestStatusMock(t *testing.T) {
	ts := newServerTestServer(t)

	code, body := serverTestDo(t, ts, http.MethodGet, "/api/status", nil)
	serverTestRequireStatus(t, code, http.StatusOK, body)

	var status struct {
		Reachable bool                `json:"reachable"`
		Mock      bool                `json:"mock"`
		Network   []ap515.SSIDStatus  `json:"network"`
		Desired   ap515.DesiredConfig `json:"desired"`
		Drift     []string            `json:"drift"`
	}
	if err := json.Unmarshal([]byte(body), &status); err != nil {
		t.Fatalf("decode status response: %v; body: %s", err, body)
	}

	if !status.Reachable {
		t.Errorf("status.reachable = false, want true; body: %s", body)
	}
	if !status.Mock {
		t.Errorf("status.mock = false, want true; body: %s", body)
	}

	if len(status.Network) < 1 {
		t.Fatalf("status.network = %v, want at least 1 entry; body: %s", status.Network, body)
	}
	found := false
	for _, n := range status.Network {
		if n.ESSID == "nix2twink" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("status.network ESSIDs = %v, want one to be %q", status.Network, "nix2twink")
	}

	// Drift must be present as a field (not merely absent/null when empty);
	// its contents are not asserted here.
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("decode status raw fields: %v; body: %s", err, body)
	}
	driftRaw, ok := raw["drift"]
	if !ok {
		t.Errorf("status response has no %q field; body: %s", "drift", body)
	} else if string(driftRaw) == "null" {
		t.Errorf("status.drift = null, want a present (possibly empty) array; body: %s", body)
	}
	if status.Drift == nil {
		t.Errorf("status.drift decoded as nil, want present non-nil field; body: %s", body)
	}
}

func TestConfigPutValidation(t *testing.T) {
	ts := newServerTestServer(t)

	invalid := ap515.DefaultDesired()
	if len(invalid.SSIDs) < 1 {
		t.Fatalf("DefaultDesired() has no SSIDs")
	}
	invalid.SSIDs[0].ESSID = ""

	code, body := serverTestDo(t, ts, http.MethodPut, "/api/config", serverTestJSON(t, invalid))
	serverTestRequireStatus(t, code, http.StatusUnprocessableEntity, body)

	code, body = serverTestDo(t, ts, http.MethodPut, "/api/config", serverTestJSON(t, ap515.DefaultDesired()))
	serverTestRequireStatus(t, code, http.StatusOK, body)

	code, body = serverTestDo(t, ts, http.MethodGet, "/api/config", nil)
	serverTestRequireStatus(t, code, http.StatusOK, body)

	var resp struct {
		Stored  bool                `json:"stored"`
		Desired ap515.DesiredConfig `json:"desired"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("decode config response: %v; body: %s", err, body)
	}
	if !resp.Stored {
		t.Errorf("config.stored = false, want true; body: %s", body)
	}
	if len(resp.Desired.SSIDs) < 1 {
		t.Fatalf("config.desired.ssids = %v, want at least 1 entry; body: %s", resp.Desired.SSIDs, body)
	}
	if got := resp.Desired.SSIDs[0].ESSID; got != "nix2twink" {
		t.Errorf("config.desired.ssids[0].essid = %q, want %q", got, "nix2twink")
	}
}

func TestRenderPlaceholders(t *testing.T) {
	ts := newServerTestServer(t)

	code, body := serverTestDo(t, ts, http.MethodPost, "/api/render", serverTestJSON(t, ap515.DefaultDesired()))
	serverTestRequireStatus(t, code, http.StatusOK, body)
	if cli := serverTestCLI(body); !strings.Contains(cli, "__AP515_RADIUS_SECRET__") {
		t.Errorf("render cli = %q, want it to contain %q", cli, "__AP515_RADIUS_SECRET__")
	}

	variant := ap515.DefaultDesired()
	found := false
	for i := range variant.SSIDs {
		if variant.SSIDs[i].Type == "encrypted" {
			variant.SSIDs[i].PassphraseSet = true
			found = true
		}
	}
	if !found {
		t.Fatalf("DefaultDesired() has no encrypted SSID to set PassphraseSet on")
	}

	code, body = serverTestDo(t, ts, http.MethodPost, "/api/render", serverTestJSON(t, variant))
	serverTestRequireStatus(t, code, http.StatusOK, body)
	if cli := serverTestCLI(body); !strings.Contains(cli, "__AP515_PSK_") {
		t.Errorf("render cli for encrypted PassphraseSet variant = %q, want it to contain %q", cli, "__AP515_PSK_")
	}
}

func TestApplyMockAndHistory(t *testing.T) {
	ts := newServerTestServer(t)

	code, body := serverTestDo(t, ts, http.MethodPost, "/api/apply", serverTestJSON(t, ap515.DefaultDesired()))
	serverTestRequireStatus(t, code, http.StatusOK, body)
	if !strings.Contains(body, `"ok":true`) {
		t.Errorf("apply body = %s, want it to contain %q", body, `"ok":true`)
	}

	code, body = serverTestDo(t, ts, http.MethodGet, "/api/history", nil)
	serverTestRequireStatus(t, code, http.StatusOK, body)

	entries := serverTestHistory(t, body)
	if len(entries) < 1 {
		t.Fatalf("history entries = %v, want at least 1; body: %s", entries, body)
	}
	last := entries[len(entries)-1]
	if last.Action != "apply" || !last.OK {
		t.Errorf("last history entry = %+v, want action %q with ok=true", last, "apply")
	}
}

func TestShowAllowlist(t *testing.T) {
	ts := newServerTestServer(t)

	code, body := serverTestDo(t, ts, http.MethodPost, "/api/show", []byte(`{"cmd":"show version"}`))
	serverTestRequireStatus(t, code, http.StatusOK, body)
	if !strings.Contains(strings.ToLower(body), "mock") {
		t.Errorf("show version body = %s, want it to contain %q", body, "mock")
	}

	code, body = serverTestDo(t, ts, http.MethodPost, "/api/show", []byte(`{"cmd":"show blah"}`))
	serverTestRequireStatus(t, code, http.StatusBadRequest, body)

	code, body = serverTestDo(t, ts, http.MethodPost, "/api/show", []byte(`{"cmd":"configure terminal"}`))
	serverTestRequireStatus(t, code, http.StatusBadRequest, body)
}
