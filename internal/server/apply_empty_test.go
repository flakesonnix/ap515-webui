package server

import (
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

// newApplyEmptyTestServer returns a mock-mode test server backed by its
// own temporary store directory, like newServerTestServer in
// server_test.go.
func newApplyEmptyTestServer(t *testing.T) *httptest.Server {
	t.Helper()

	cfg := config.Config{Mock: true, Timeout: 5 * time.Second}
	srv := New(cfg, ap515.NewMockClient(ap515.DefaultDesired()), store.New(t.TempDir()), nil)

	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts
}

// applyEmptyRequireOK decodes an /api/apply response and requires
// "ok": true.
func applyEmptyRequireOK(t *testing.T, body string) {
	t.Helper()

	var resp map[string]any
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("decode apply response: %v; body: %s", err, body)
	}
	if resp["ok"] != true {
		t.Errorf("apply ok = %v, want true; body: %s", resp["ok"], body)
	}
}

// Regression test: POST /api/render with an empty JSON object must render
// the stored/default config, not the zero DesiredConfig.
func TestRenderEmptyObjectUsesDefault(t *testing.T) {
	ts := newApplyEmptyTestServer(t)

	code, body := serverTestDo(t, ts, http.MethodPost, "/api/render", []byte(`{}`))
	serverTestRequireStatus(t, code, http.StatusOK, body)

	cli := serverTestCLI(body)
	if !strings.Contains(cli, "__AP515_RADIUS_SECRET__") {
		t.Errorf("render cli = %q, want it to contain %q", cli, "__AP515_RADIUS_SECRET__")
	}
	if !strings.Contains(cli, "nix2twink-radius") {
		t.Errorf("render cli = %q, want it to contain %q", cli, "nix2twink-radius")
	}
}

// Regression test: POST /api/apply with an empty JSON object must apply
// the stored/default config, not the zero DesiredConfig.
func TestApplyEmptyObjectUsesDefault(t *testing.T) {
	ts := newApplyEmptyTestServer(t)

	code, body := serverTestDo(t, ts, http.MethodPost, "/api/apply", []byte(`{}`))
	serverTestRequireStatus(t, code, http.StatusOK, body)
	applyEmptyRequireOK(t, body)
}

// Regression test: POST /api/apply with no body at all must apply the
// stored/default config, not the zero DesiredConfig.
func TestApplyNoBodyUsesDefault(t *testing.T) {
	ts := newApplyEmptyTestServer(t)

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/apply", strings.NewReader(""))
	if err != nil {
		t.Fatalf("NewRequest(POST /api/apply): %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("POST /api/apply: %v", err)
	}
	defer resp.Body.Close()

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading POST /api/apply response: %v", err)
	}
	body := string(b)
	serverTestRequireStatus(t, resp.StatusCode, http.StatusOK, body)
	applyEmptyRequireOK(t, body)
}

// An explicitly supplied (non-zero) config must still be validated:
// ssids[0].essid="" is invalid and must be rejected with 422.
func TestApplyExplicitInvalidStill422(t *testing.T) {
	ts := newApplyEmptyTestServer(t)

	invalid := ap515.DefaultDesired()
	if len(invalid.SSIDs) < 1 {
		t.Fatalf("DefaultDesired() has no SSIDs")
	}
	invalid.SSIDs[0].ESSID = ""

	code, body := serverTestDo(t, ts, http.MethodPost, "/api/apply", serverTestJSON(t, invalid))
	serverTestRequireStatus(t, code, http.StatusUnprocessableEntity, body)
}
