package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func buildBinary(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skipf("go not in PATH: %v", err)
	}
	bin := filepath.Join(t.TempDir(), "ap515-webui")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = "."
	cmd.Env = os.Environ()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func runOnce(t *testing.T, bin string) string {
	t.Helper()
	cmd := exec.Command(bin, "-once")
	cmd.Env = append(os.Environ(),
		"AP515_MOCK=1",
		"AP515_STATE_DIR="+t.TempDir(),
	)
	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			t.Fatalf("%s -once: exit code %d: %v\nstdout:\n%s\nstderr:\n%s",
				bin, exitErr.ExitCode(), err, out, exitErr.Stderr)
		}
		t.Fatalf("%s -once: %v\nstdout:\n%s", bin, err, out)
	}
	return string(out)
}

func TestVersionFlag(t *testing.T) {
	bin := buildBinary(t)

	cmd := exec.Command(bin, "-version")
	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			t.Fatalf("%s -version: exit code %d: %v\nstdout:\n%s\nstderr:\n%s",
				bin, exitErr.ExitCode(), err, out, exitErr.Stderr)
		}
		t.Fatalf("%s -version: %v\nstdout:\n%s", bin, err, out)
	}
	if !strings.Contains(string(out), "ap515-webui") {
		t.Errorf("-version output = %q, want substring %q", out, "ap515-webui")
	}
}

func TestOnceMock(t *testing.T) {
	bin := buildBinary(t)
	out := runOnce(t, bin)

	var status struct {
		Reachable   bool              `json:"reachable"`
		Mock        bool              `json:"mock"`
		APURL       string            `json:"apUrl"`
		CheckedAt   string            `json:"checkedAt"`
		Error       string            `json:"error"`
		ShowNetwork string            `json:"showNetwork"`
		Network     []json.RawMessage `json:"network"`
		Running     json.RawMessage   `json:"running"`
	}
	if err := json.Unmarshal([]byte(out), &status); err != nil {
		t.Fatalf("-once output is not valid JSON: %v\n%s", err, out)
	}
	if !status.Reachable {
		t.Errorf("reachable = false, want true\n%s", out)
	}
	if !status.Mock {
		t.Errorf("mock = false, want true\n%s", out)
	}
	if len(status.Network) < 1 {
		t.Errorf("len(network) = %d, want >= 1\n%s", len(status.Network), out)
	}
}

func TestOnceMockShowNetworkContainsESSID(t *testing.T) {
	bin := buildBinary(t)
	out := runOnce(t, bin)

	var status struct {
		ShowNetwork string `json:"showNetwork"`
	}
	if err := json.Unmarshal([]byte(out), &status); err != nil {
		t.Fatalf("-once output is not valid JSON: %v\n%s", err, out)
	}
	if !strings.Contains(status.ShowNetwork, "nix2twink") {
		t.Errorf("showNetwork = %q, want substring %q", status.ShowNetwork, "nix2twink")
	}
}
