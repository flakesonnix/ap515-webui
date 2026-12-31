package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHubBroadcast(t *testing.T) {
	hub := NewHub()
	ch, unsub := hub.Subscribe()
	defer unsub()

	if got := hub.SubscriberCount(); got != 1 {
		t.Fatalf("SubscriberCount() = %d, want 1", got)
	}

	hub.Broadcast(map[string]any{"type": "applied", "ok": true})

	select {
	case msg := <-ch:
		if !strings.Contains(string(msg), `"applied"`) {
			t.Errorf("broadcast message = %s, want it to contain %q", msg, `"applied"`)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for broadcast message")
	}
}

func TestHubUnsubscribeIdempotent(t *testing.T) {
	hub := NewHub()
	_, unsub := hub.Subscribe()

	unsub()
	unsub()

	if got := hub.SubscriberCount(); got != 0 {
		t.Fatalf("SubscriberCount() after unsubscribe = %d, want 0", got)
	}

	hub.Broadcast(map[string]any{"type": "applied", "ok": true})
}

func TestHubDropSlowSubscriber(t *testing.T) {
	hub := NewHub()
	_, unsub := hub.Subscribe()
	defer unsub()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 20; i++ {
			hub.Broadcast(map[string]any{"type": "event", "i": i})
		}
	}()

	select {
	case <-done:
	case <-time.After(1 * time.Second):
		t.Fatal("Broadcast blocked on slow subscriber")
	}
}

func TestTokenOK(t *testing.T) {
	tests := []struct {
		name    string
		token   string
		headers map[string]string
		want    bool
	}{
		{
			name:  "no token configured allows request without header",
			token: "",
			want:  true,
		},
		{
			name:  "configured token rejects request without header",
			token: "sekret",
			want:  false,
		},
		{
			name:    "configured token accepts X-AP515-Token header",
			token:   "sekret",
			headers: map[string]string{"X-AP515-Token": "sekret"},
			want:    true,
		},
		{
			name:    "configured token accepts Bearer token",
			token:   "sekret",
			headers: map[string]string{"Authorization": "Bearer sekret"},
			want:    true,
		},
		{
			name:    "configured token rejects wrong X-AP515-Token header",
			token:   "sekret",
			headers: map[string]string{"X-AP515-Token": "wrong"},
			want:    false,
		},
		{
			name:    "configured token rejects wrong Bearer token",
			token:   "sekret",
			headers: map[string]string{"Authorization": "Bearer wrong"},
			want:    false,
		},
		{
			name:    "configured token rejects empty Bearer token",
			token:   "sekret",
			headers: map[string]string{"Authorization": "Bearer "},
			want:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			for k, v := range tc.headers {
				r.Header.Set(k, v)
			}
			if got := TokenOK(r, tc.token); got != tc.want {
				t.Errorf("TokenOK(r, %q) = %v, want %v", tc.token, got, tc.want)
			}
		})
	}
}

func TestRequireTokenMiddleware(t *testing.T) {
	dummy := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	handler := RequireToken(dummy, "sekret")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status without header = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if !strings.Contains(rec.Body.String(), "unauthorized") {
		t.Errorf("body without header = %q, want it to contain %q", rec.Body.String(), "unauthorized")
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-AP515-Token", "sekret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("status with X-AP515-Token = %d, want %d", rec.Code, http.StatusOK)
	}
}
