package storage_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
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
func TestOrganizeBothAreasRepairsAndKeepsDistinctFiles(t *testing.T) {
	s, err := storage.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{s.SharedDir(), s.ReceivedDir()} {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			seed := map[string]string{
				"photo.JPG": "IMG", "images/photo.JPG": "IMG", "images/photo_1.JPG": "IMG",
				"brief.PDF": "NEW", "documents/brief.PDF": "OLD", "documents/brief_2.PDF": "TWO",
				"slides.PpTx": "deck", "documents/misplaced.PNG": "image",
				"personal/untouched.txt": "keep", "personal/album/a.jpg": "keep",
				"archive.zip": "zip", ".hidden.jpg": "hidden", "upload.tmp.PART": "partial",
			}
			for rel, data := range seed {
				path := filepath.Join(dir, rel)
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				mustWrite(t, path, data)
			}
			r, err := s.OrganizeDir(dir)
			if err != nil || r.Moved != 3 || r.Duplicates != 2 || r.Skipped != 3 {
				t.Fatalf("organize: %+v, %v", r, err)
			}
			for _, rel := range []string{"photo.JPG", "images/photo_1.JPG", "brief.PDF", "slides.PpTx", "documents/misplaced.PNG"} {
				if _, err := os.Stat(filepath.Join(dir, rel)); !os.IsNotExist(err) {
					t.Fatalf("unexpected source left: %s (%v)", rel, err)
				}
			}
			for rel, want := range map[string]string{"images/photo.JPG": "IMG", "documents/brief.PDF": "OLD", "documents/brief_1.PDF": "NEW", "documents/brief_2.PDF": "TWO", "presentations/slides.PpTx": "deck", "images/misplaced.PNG": "image", "personal/untouched.txt": "keep", "personal/album/a.jpg": "keep", "archive.zip": "zip", ".hidden.jpg": "hidden", "upload.tmp.PART": "partial"} {
				data, err := os.ReadFile(filepath.Join(dir, rel))
				if err != nil || string(data) != want {
					t.Fatalf("%s: got %q, %v", rel, data, err)
				}
			}
			if r, err := s.OrganizeDir(dir); err != nil || len(r.Changes) != 0 {
				t.Fatalf("second pass changed the tree: %+v %v", r, err)
			}
		})
	}
}

func TestPlaceFileRetriesFindContentAcrossSuffixGaps(t *testing.T) {
	s, _ := storage.Init(t.TempDir())
	dir := s.ReceivedDir()
	mustWrite(t, filepath.Join(dir, "data.bin"), "one")
	mustWrite(t, filepath.Join(dir, "data_3.bin"), "two")
	for _, tc := range []struct{ body, want string }{{"two", "data_3.bin"}, {"new", "data_1.bin"}, {"new", "data_1.bin"}, {"one", "data.bin"}} {
		mustWrite(t, filepath.Join(dir, ".u.part"), tc.body)
		path, _, err := s.PlaceFile(dir, ".u.part", "data.bin")
		if err != nil || path != filepath.Join(dir, tc.want) {
			t.Fatalf("placed %s: %s %v", tc.body, path, err)
		}
	}
}

func TestPlaceFileConcurrentSameName(t *testing.T) {
	s, _ := storage.Init(t.TempDir())
	dir := s.ReceivedDir()
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		name := fmt.Sprintf(".upload-%d.part", i)
		mustWrite(t, filepath.Join(dir, name), fmt.Sprintf("body%d", i%3))
		wg.Go(func() {
			if _, _, err := s.PlaceFile(dir, name, "same.png"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	seen := map[string]int{}
	entries, err := os.ReadDir(filepath.Join(dir, "images"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, "images", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		seen[string(b)]++
	}
	for _, body := range []string{"body0", "body1", "body2"} {
		if seen[body] != 1 {
			t.Errorf("expected exactly one %q, got %v", body, seen)
		}
	}
	if len(entries) != 3 {
		t.Errorf("unexpected extra files: %v", entries)
	}
	if top, err := os.ReadDir(dir); err != nil || len(top) != 1 {
		t.Errorf("staging leftovers: %v, %v", top, err)
	}
}

func TestOrganizeDoesNotOverwriteAfter999Collisions(t *testing.T) {
	s, _ := storage.Init(t.TempDir())
	dir := s.ReceivedDir()
	docs := filepath.Join(dir, "documents")
	if err := os.Mkdir(docs, 0755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(docs, "x.txt"), "original")
	for n := 1; n <= 999; n++ {
		mustWrite(t, filepath.Join(docs, fmt.Sprintf("x_%d.txt", n)), "occupied")
	}
	mustWrite(t, filepath.Join(dir, "x.txt"), "different")
	p, err := s.ClassifyAndMove(dir, "x.txt")
	if err != nil || p != filepath.Join(docs, "x_1000.txt") {
		t.Fatalf("got %s, %v", p, err)
	}
	if b, err := os.ReadFile(filepath.Join(docs, "x.txt")); err != nil || string(b) != "original" {
		t.Fatal("original overwritten", err)
	}
}

func TestOrganizeRejectsBlockedDestination(t *testing.T) {
	s, _ := storage.Init(t.TempDir())
	dir := s.SharedDir()
	mustWrite(t, filepath.Join(dir, "images"), "not a directory")
	mustWrite(t, filepath.Join(dir, "pic.jpeg"), "original")
	if r, err := s.OrganizeDir(dir); err == nil || r.Moved != 0 {
		t.Fatalf("expected a storage error, got %+v %v", r, err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "pic.jpeg")); err != nil || string(b) != "original" {
		t.Fatal("lost source", err)
	}
}

func TestLegacyCleanupPreservesIndependentNumberedNames(t *testing.T) {
	s, _ := storage.Init(t.TempDir())
	dir := filepath.Join(s.SharedDir(), "images")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"frame_1.jpg", "frame_2.jpg", "cover.png", "cover_2025.png"} {
		mustWrite(t, filepath.Join(dir, name), "same bytes")
	}
	if r, err := s.OrganizeDir(s.SharedDir()); err != nil || len(r.Changes) != 0 {
		t.Fatalf("should not infer duplicate names: %+v %v", r, err)
	}
}
