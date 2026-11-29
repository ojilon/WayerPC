package main

import (
	"os"
	"path/filepath"
	"testing"

	"wayerpc/internal/catalog"
	"wayerpc/internal/storage"
)

func TestOrganizeFollowsOnlyExistingCatalogRows(t *testing.T) {
	s, err := storage.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Open(s.DbPath(), "test")
	if err != nil {
		t.Fatal(err)
	}
	defer cat.Close()
	a := &App{store: s, cat: cat}
	for _, dir := range []string{s.SharedDir(), s.ReceivedDir()} {
		dst := filepath.Join(dir, "documents", "same.txt")
		if err := os.Mkdir(filepath.Dir(dst), 0755); err != nil {
			t.Fatal(err)
		}
		src := filepath.Join(dir, "same.txt")
		uncataloged := filepath.Join(dir, "unregistered.txt")
		for _, p := range []string{src, dst, uncataloged} {
			if err := os.WriteFile(p, []byte("content"), 0644); err != nil {
				t.Fatal(err)
			}
		}
		for _, p := range []string{src, dst} {
			if _, err := cat.AddPath(p); err != nil {
				t.Fatal(err)
			}
		}
		r, err := a.organize(filepath.Base(dir))
		if err != nil || r.Moved != 1 || r.Duplicates != 1 {
			t.Fatalf("organize: %+v %v", r, err)
		}
		if cat.Contains(src) || !cat.Contains(dst) || cat.Contains(filepath.Join(dir, "documents", "unregistered.txt")) {
			t.Fatal("incorrect catalog remap")
		}
		if a.GetFilePreview("catalog", dst).Excerpt != "content" || a.GetFilePreview("catalog", filepath.Join(dir, "documents", "unregistered.txt")).Excerpt != "" {
			t.Fatal("catalog preview must require an exact registered path")
		}
	}
	rows := a.CatalogList()
	if len(rows) != 2 || !rows[0].Exists || !rows[1].Exists {
		t.Fatalf("stale/duplicate catalog entries: %+v", rows)
	}
}
