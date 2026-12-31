package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/flakesonnix/ap515-webui/internal/ap515"
)

func driftGetStatusDrift(t *testing.T, ts *httptest.Server) []string {
	t.Helper()

	code, body := serverTestDo(t, ts, http.MethodGet, "/api/status", nil)
	serverTestRequireStatus(t, code, http.StatusOK, body)

	var status struct {
		Drift []string `json:"drift"`
	}
	if err := json.Unmarshal([]byte(body), &status); err != nil {
		t.Fatalf("decode status response: %v; body: %s", err, body)
	}
	return status.Drift
}

func driftHasSubstring(drift []string, substr string) bool {
	for _, entry := range drift {
		if strings.Contains(entry, substr) {
			return true
		}
	}
	return false
}

func TestStatusDriftDetectsRadioChange(t *testing.T) {
	ts := newServerTestServer(t)

	// Baseline: tolerant of other parse-driven diffs, but bandSteering
	// must not be reported before any config change.
	baseline := driftGetStatusDrift(t, ts)
	if driftHasSubstring(baseline, "bandSteering") {
		t.Errorf("baseline drift = %v, want no entry containing %q", baseline, "bandSteering")
	}

	changed := ap515.DefaultDesired()
	changed.Radio.BandSteering = "disable"

	code, body := serverTestDo(t, ts, http.MethodPut, "/api/config", serverTestJSON(t, changed))
	serverTestRequireStatus(t, code, http.StatusOK, body)

	drift := driftGetStatusDrift(t, ts)
	if !driftHasSubstring(drift, "bandSteering") {
		t.Errorf("drift = %v, want some entry containing %q", drift, "bandSteering")
	}

	code, body = serverTestDo(t, ts, http.MethodPut, "/api/config", serverTestJSON(t, ap515.DefaultDesired()))
	serverTestRequireStatus(t, code, http.StatusOK, body)

	drift = driftGetStatusDrift(t, ts)
	if driftHasSubstring(drift, "bandSteering") {
		t.Errorf("drift after restoring desired = %v, want no entry containing %q", drift, "bandSteering")
	}
}

func TestStatusDriftDetectsRadiusHostChange(t *testing.T) {
	ts := newServerTestServer(t)

	changed := ap515.DefaultDesired()
	changed.RadiusServer.Host = "10.8.0.99"

	code, body := serverTestDo(t, ts, http.MethodPut, "/api/config", serverTestJSON(t, changed))
	serverTestRequireStatus(t, code, http.StatusOK, body)

	drift := driftGetStatusDrift(t, ts)
	if !driftHasSubstring(drift, "radiusServer.host") {
		t.Errorf("drift = %v, want some entry containing %q", drift, "radiusServer.host")
	}
}
