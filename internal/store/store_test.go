package store

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/flakesonnix/ap515-webui/internal/ap515"
)

func TestDesiredMissingThenRoundTrip(t *testing.T) {
	s := New(t.TempDir())

	if _, found, err := s.Desired(); err != nil {
		t.Fatalf("Desired() on fresh store error = %v, want nil", err)
	} else if found {
		t.Fatal("Desired() on fresh store found = true, want false")
	}

	want := ap515.DefaultDesired()
	if err := s.SaveDesired(want); err != nil {
		t.Fatalf("SaveDesired() error = %v, want nil", err)
	}

	got, found, err := s.Desired()
	if err != nil {
		t.Fatalf("Desired() after SaveDesired error = %v, want nil", err)
	}
	if !found {
		t.Fatal("Desired() after SaveDesired found = false, want true")
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Desired() round-trip mismatch\ngot:  %#v\nwant: %#v", got, want)
	}
}

func TestDesiredFilePermissions(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)

	if err := s.SaveDesired(ap515.DefaultDesired()); err != nil {
		t.Fatalf("SaveDesired() error = %v, want nil", err)
	}

	info, err := os.Stat(filepath.Join(dir, "desired.json"))
	if err != nil {
		t.Fatalf("stat desired.json error = %v, want nil", err)
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		t.Fatalf("desired.json perm = %04o, want no group/other bits (0600)", perm)
	}
}

func TestHistoryAppendAndLimit(t *testing.T) {
	s := New(t.TempDir())

	explicit := time.Date(2026, time.December, 31, 12, 0, 0, 0, time.UTC)
	entries := []HistoryEntry{
		{
			// Time zero: AppendHistory must set it.
			Action:  "a",
			OK:      true,
			Message: "first",
			ESSIDs:  []string{"essid-a"},
		},
		{
			Time:    explicit,
			Action:  "b",
			OK:      true,
			Message: "second",
			ESSIDs:  []string{"essid-b"},
		},
		{
			// Time zero: AppendHistory must set it.
			Action:  "c",
			OK:      false,
			Message: "third",
			ESSIDs:  []string{"essid-c"},
		},
	}
	for _, e := range entries {
		if err := s.AppendHistory(e); err != nil {
			t.Fatalf("AppendHistory(%q) error = %v, want nil", e.Action, err)
		}
	}

	assertActions := func(got []HistoryEntry, want []string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("History() len = %d, want %d (got entries %+v)", len(got), len(want), got)
		}
		for i, w := range want {
			if got[i].Action != w {
				t.Errorf("History()[%d].Action = %q, want %q", i, got[i].Action, w)
			}
		}
	}

	all, err := s.History(0)
	if err != nil {
		t.Fatalf("History(0) error = %v, want nil", err)
	}
	assertActions(all, []string{"a", "b", "c"})

	if len(all) == 3 {
		if all[0].Time.IsZero() {
			t.Error("History()[0].Time is zero, want auto-set non-zero time")
		}
		if !all[1].Time.Equal(explicit) {
			t.Errorf("History()[1].Time = %v, want explicit %v", all[1].Time, explicit)
		}
		if all[2].Time.IsZero() {
			t.Error("History()[2].Time is zero, want auto-set non-zero time")
		}
		if !reflect.DeepEqual(all[1].ESSIDs, []string{"essid-b"}) {
			t.Errorf("History()[1].ESSIDs = %#v, want %#v", all[1].ESSIDs, []string{"essid-b"})
		}
	}

	limited, err := s.History(2)
	if err != nil {
		t.Fatalf("History(2) error = %v, want nil", err)
	}
	assertActions(limited, []string{"b", "c"})
}

func TestHistoryMissingFile(t *testing.T) {
	s := New(t.TempDir())

	got, err := s.History(0)
	if err != nil {
		t.Fatalf("History() on empty dir error = %v, want nil", err)
	}
	if len(got) != 0 {
		t.Fatalf("History() on empty dir len = %d, want 0 (got %+v)", len(got), got)
	}
}

func TestDesiredCorrupt(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)

	if err := os.WriteFile(filepath.Join(dir, "desired.json"), []byte("not json{"), 0o600); err != nil {
		t.Fatalf("write corrupt desired.json error = %v, want nil", err)
	}

	if _, _, err := s.Desired(); err == nil {
		t.Fatal("Desired() on corrupt desired.json error = nil, want non-nil")
	}
}
