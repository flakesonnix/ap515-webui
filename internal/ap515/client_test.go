package ap515

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeAP is an httptest.Server stand-in for the AP515 web UI endpoints used
// by RealClient: login, config (multipart upload), show, and logout.
type fakeAP struct {
	mu            sync.Mutex
	capturedCmd   string
	loginFail     bool
	plainSID      bool
	omitLastESSID bool
}

func newFakeAPServer(t *testing.T, fake *fakeAP) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(fake.handle))
	t.Cleanup(srv.Close)
	return srv
}

func (f *fakeAP) handle(w http.ResponseWriter, r *http.Request) {
	switch r.FormValue("opcode") {
	case "login":
		w.Header().Set("Content-Type", "text/xml")
		if f.loginFail {
			fmt.Fprint(w, `<xml><re></re></xml>`)
			return
		}
		if f.plainSID {
			fmt.Fprint(w, `<xml><sid>SID123</sid></xml>`)
			return
		}
		fmt.Fprint(w, `<xml><data name="sid" pn="true">SID123</data></xml>`)
	case "config":
		file, _, err := r.FormFile("cmd")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		defer file.Close()
		content, err := io.ReadAll(file)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		f.mu.Lock()
		f.capturedCmd = string(content)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "text/xml")
		fmt.Fprint(w, `<xml><ok/></xml>`)
	case "show":
		fmt.Fprint(w, f.showNetworkText())
	case "logout":
		w.WriteHeader(http.StatusOK)
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeAP) showNetworkText() string {
	cfg := DefaultDesired()
	var b strings.Builder
	b.WriteString("show network\n")
	for i, ssid := range cfg.SSIDs {
		if f.omitLastESSID && i == len(cfg.SSIDs)-1 {
			continue
		}
		fmt.Fprintf(&b, "essid %s\n", ssid.ESSID)
	}
	return b.String()
}

func (f *fakeAP) captured() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.capturedCmd
}

func assertContainsDefaultESSIDs(t *testing.T, text string) {
	t.Helper()
	for _, ssid := range DefaultDesired().SSIDs {
		if !strings.Contains(text, ssid.ESSID) {
			t.Errorf("text %q does not contain ESSID %q", text, ssid.ESSID)
		}
	}
}

func TestParseSID(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		want    string
		wantErr bool
	}{
		{
			name: "data name variant",
			body: `<xml><data name="sid" pn="true">SID123</data></xml>`,
			want: "SID123",
		},
		{
			name: "plain sid variant",
			body: `<xml><sid>ABC999</sid></xml>`,
			want: "ABC999",
		},
		{
			name:    "empty body",
			body:    "",
			wantErr: true,
		},
		{
			name:    "wrong password re",
			body:    `<re></re>`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseSID(tt.body)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseSID(%q) = %q, nil error; want error", tt.body, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseSID(%q) error: %v; want nil", tt.body, err)
			}
			if got != tt.want {
				t.Errorf("ParseSID(%q) = %q, want %q", tt.body, got, tt.want)
			}
		})
	}
}

func TestApplyHappyPath(t *testing.T) {
	fake := &fakeAP{}
	srv := newFakeAPServer(t, fake)

	sec := Secrets{AdminPassword: "pw", RadiusSecret: "radius-secret-value", PSKs: map[int]string{}}
	cfg := DefaultDesired()

	result, err := NewRealClient(srv.URL, "admin", nil).Apply(context.Background(), cfg, sec)
	if err != nil {
		t.Fatalf("Apply error: %v; want nil", err)
	}

	captured := fake.captured()
	if !strings.Contains(captured, "radius-secret-value") {
		t.Errorf("captured cmd %q does not contain radius secret", captured)
	}
	if strings.Contains(captured, "__AP515_RADIUS_SECRET__") {
		t.Errorf("captured cmd %q contains placeholder __AP515_RADIUS_SECRET__", captured)
	}

	if !strings.Contains(result.CLI, "__AP515_RADIUS_SECRET__") {
		t.Errorf("result.CLI %q does not contain placeholder __AP515_RADIUS_SECRET__", result.CLI)
	}
	if strings.Contains(result.CLI, "radius-secret-value") {
		t.Errorf("result.CLI %q contains radius secret", result.CLI)
	}

	assertContainsDefaultESSIDs(t, result.ShowNetwork)
}

func TestApplyLoginFailureRedacts(t *testing.T) {
	fake := &fakeAP{loginFail: true}
	srv := newFakeAPServer(t, fake)

	const password = "DISTINCTIVE-pw-42"
	const radiusSecret = "radius-secret-value"
	sec := Secrets{AdminPassword: password, RadiusSecret: radiusSecret, PSKs: map[int]string{}}
	cfg := DefaultDesired()

	_, err := NewRealClient(srv.URL, "admin", nil).Apply(context.Background(), cfg, sec)
	if err == nil {
		t.Fatal("Apply error = nil; want login failure error")
	}
	if strings.Contains(err.Error(), password) {
		t.Errorf("Apply error %q contains admin password", err.Error())
	}
	if strings.Contains(err.Error(), radiusSecret) {
		t.Errorf("Apply error %q contains radius secret", err.Error())
	}
}

func TestApplyVerifyFailure(t *testing.T) {
	fake := &fakeAP{omitLastESSID: true}
	srv := newFakeAPServer(t, fake)

	sec := Secrets{AdminPassword: "pw", RadiusSecret: "radius-secret-value", PSKs: map[int]string{}}
	cfg := DefaultDesired()

	_, err := NewRealClient(srv.URL, "admin", nil).Apply(context.Background(), cfg, sec)
	if err == nil {
		t.Fatal("Apply error = nil; want missing ESSID verification error")
	}
	if !strings.Contains(err.Error(), "missing after apply") {
		t.Errorf("Apply error %q does not contain %q", err.Error(), "missing after apply")
	}
}

func TestShowRoundTrip(t *testing.T) {
	fake := &fakeAP{plainSID: true}
	srv := newFakeAPServer(t, fake)

	sec := Secrets{AdminPassword: "pw", RadiusSecret: "radius-secret-value", PSKs: map[int]string{}}

	out, err := NewRealClient(srv.URL, "admin", nil).Show(context.Background(), "show network", sec)
	if err != nil {
		t.Fatalf("Show error: %v; want nil", err)
	}

	assertContainsDefaultESSIDs(t, out)
}
