package webui

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"
)

func TestEmbeddedAssetsPresent(t *testing.T) {
	paths := []string{
		"index.html",
		"app.css",
		"favicon.svg",
		"manifest.webmanifest",
		"js/app.js",
		"js/api.js",
		"js/dashboard.js",
		"js/editor.js",
	}
	for _, path := range paths {
		data, err := fs.ReadFile(FS, path)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		if len(data) == 0 {
			t.Errorf("%s: empty", path)
		}
	}
}

func TestIndexHTMLSmoke(t *testing.T) {
	data, err := fs.ReadFile(FS, "index.html")
	if err != nil {
		t.Fatalf("index.html: %v", err)
	}
	html := string(data)
	for _, want := range []string{"ap515-webui", `id="view-dashboard"`, "/static/js/app.js"} {
		if !strings.Contains(html, want) {
			t.Errorf("index.html missing %q", want)
		}
	}
}

func TestManifestValid(t *testing.T) {
	data, err := fs.ReadFile(FS, "manifest.webmanifest")
	if err != nil {
		t.Fatalf("manifest.webmanifest: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("manifest.webmanifest unmarshal: %v", err)
	}
	if m["name"] != "ap515-webui" {
		t.Errorf("manifest name = %v, want %q", m["name"], "ap515-webui")
	}
}

func TestJSModulesCount(t *testing.T) {
	count := 0
	err := fs.WalkDir(FS, "js", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".js") {
			count++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk js/: %v", err)
	}
	if count < 12 {
		t.Errorf("js module count = %d, want >= 12", count)
	}
}
