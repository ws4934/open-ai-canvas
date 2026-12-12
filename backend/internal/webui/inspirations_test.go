package webui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInspirationContentSwitch(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "system", "inspiration-content")
	files := frontend("A")
	files[".inspiration-content.lock.json"] = files["inspirations/list.json"]
	if err := publishInspirationLock(files, root); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(root, "embedded.json")); err != nil || string(data) != "[]" {
		t.Fatalf("embedded catalog lock: %q, %v", data, err)
	}
	router := routerFor(t, dir, "A", time.Now())
	store := filepath.Join(root, ".canvas-inspirations")
	var tag string
	for _, version := range []string{"a", "b"} {
		target := "releases/" + strings.Repeat(version, 64)
		path := filepath.Join(store, target, "inspirations")
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "credits.txt"), []byte(version), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(store, "current")); err != nil {
			t.Fatal(err)
		}
		res := get(router, "GET", "/inspirations/credits.txt", map[string]string{"If-None-Match": tag})
		if res.Code != 200 || res.Body.String() != version || res.Header().Get("ETag") == tag {
			t.Fatalf("unexpected release: %d %q", res.Code, res.Body.String())
		}
		tag = res.Header().Get("ETag")
		if err := os.Remove(filepath.Join(store, "current")); err != nil {
			t.Fatal(err)
		}
	}
	if res := get(router, "GET", "/inspirations/credits.txt", nil); res.Code != 404 {
		t.Fatal("stale release still active")
	}
}
