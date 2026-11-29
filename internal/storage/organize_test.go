package storage_test

import (
	"os"
	"path/filepath"
	"testing"

	"wayerpc/internal/storage"
)

func TestOrganizeDir(t *testing.T) {
	root := t.TempDir()
	s, err := storage.Init(root)
	if err != nil {
		t.Fatal(err)
	}
	recv := s.ReceivedDir()
	mustWrite(t, filepath.Join(recv, "photo.jpg"), "img")
	mustWrite(t, filepath.Join(recv, "notes.docx"), "doc")
	mustWrite(t, filepath.Join(recv, "deck.pptx"), "ppt")
	mustWrite(t, filepath.Join(recv, "weird.xyz"), "x")

	res, err := s.OrganizeDir(recv)
	if err != nil {
		t.Fatal(err)
	}
	if res.Moved != 3 {
		t.Fatalf("moved=%d want 3", res.Moved)
	}
	if res.Skipped != 1 {
		t.Fatalf("skipped=%d want 1", res.Skipped)
	}
	for _, p := range []string{
		filepath.Join(recv, "images", "photo.jpg"),
		filepath.Join(recv, "documents", "notes.docx"),
		filepath.Join(recv, "presentations", "deck.pptx"),
		filepath.Join(recv, "weird.xyz"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("missing %s: %v", p, err)
		}
	}
}

func TestClassifyAndMove(t *testing.T) {
	root := t.TempDir()
	s, err := storage.Init(root)
	if err != nil {
		t.Fatal(err)
	}
	recv := s.ReceivedDir()
	mustWrite(t, filepath.Join(recv, "a.png"), "x")
	final, err := s.ClassifyAndMove(recv, "a.png")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(recv, "images", "a.png")
	if final != want {
		t.Fatalf("got %s want %s", final, want)
	}
}

func mustWrite(t *testing.T, p, body string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}