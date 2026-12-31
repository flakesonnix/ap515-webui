package server

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/flakesonnix/ap515-webui/internal/ap515"
	"github.com/flakesonnix/ap515-webui/internal/config"
	"github.com/flakesonnix/ap515-webui/internal/store"
)

// readLineTimeout reads a single line from r in a goroutine and fails the
// test if no line arrives within timeout, so a broken SSE stream cannot
// hang the test forever.
func readLineTimeout(t *testing.T, r *bufio.Reader, timeout time.Duration) string {
	t.Helper()

	type result struct {
		line string
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		line, err := r.ReadString('\n')
		ch <- result{line: line, err: err}
	}()

	select {
	case res := <-ch:
		if res.err != nil && res.line == "" {
			t.Fatalf("reading SSE line: %v", res.err)
		}
		return res.line
	case <-time.After(timeout):
		t.Fatalf("timed out after %s waiting for SSE line", timeout)
		return ""
	}
}

func TestEventsClientReceivesBroadcast(t *testing.T) {
	cfg := config.Config{Mock: true, Timeout: 5 * time.Second}
	srv := New(cfg, ap515.NewMockClient(ap515.DefaultDesired()), store.New(t.TempDir()), nil)

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/events", nil)
	if err != nil {
		t.Fatalf("NewRequestWithContext(GET /api/events): %v", err)
	}

	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("GET /api/events: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/events status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("GET /api/events Content-Type = %q, want it to contain %q", ct, "text/event-stream")
	}

	reader := bufio.NewReader(resp.Body)

	// SSE events are `data: ...` lines followed by a blank line; skip
	// empty lines between events.
	nextNonEmptyLine := func() string {
		for {
			line := readLineTimeout(t, reader, 2*time.Second)
			if strings.TrimSpace(line) == "" {
				continue
			}
			return line
		}
	}

	line := nextNonEmptyLine()
	if !strings.Contains(line, `"hello"`) {
		t.Fatalf("first SSE line = %q, want it to contain %q", line, `"hello"`)
	}

	srv.Hub.Broadcast(map[string]any{"type": "applied", "ok": true})

	line = nextNonEmptyLine()
	if !strings.Contains(line, `"applied"`) {
		t.Fatalf("broadcast SSE line = %q, want it to contain %q", line, `"applied"`)
	}
}
