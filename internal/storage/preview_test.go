package storage_test

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"wayerpc/internal/storage"
)

func TestBoundedImageAndFolderPreview(t *testing.T) {
	s, _ := storage.Init(t.TempDir())
	dir := filepath.Join(s.ReceivedDir(), "images")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 512, 256))
	img.Set(0, 0, color.White)
	f, err := os.Create(filepath.Join(dir, "pic.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()
	mustWrite(t, filepath.Join(dir, ".gitkeep"), "")
	mustWrite(t, filepath.Join(dir, "ignored.part"), "unfinished")
	p := s.PreviewItem("received", "images")
	if p.Count != 1 || p.More || p.Sample != "pic.png" || len(p.Children) != 1 || p.Children[0] != "pic.png" {
		t.Fatalf("unexpected folder preview: %+v", p.Children)
	}
	thumb := s.PreviewItem("received", "images/pic.png").Thumbnail
	if p.Thumbnail != thumb || !strings.HasPrefix(thumb, "data:image/jpeg;base64,") {
		t.Fatal("expected a real thumbnail")
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(thumb, "data:image/jpeg;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 256 || cfg.Height != 128 {
		t.Fatalf("unexpected thumbnail dimensions: %+v %v", cfg, err)
	}
	items, err := s.ListFolder("received", "images")
	if err != nil || len(items) != 1 || items[0].Name != "pic.png" {
		t.Fatalf("listing: %+v %v", items, err)
	}
}

func TestDocumentPreviews(t *testing.T) {
	s, _ := storage.Init(t.TempDir())
	dir := s.SharedDir()
	mustWrite(t, filepath.Join(dir, "note.MD"), "\uFEFF Édition\n\n"+strings.Repeat("界", 3000))
	p := s.PreviewItem("shared", "note.MD")
	if !strings.HasPrefix(p.Excerpt, "Édition 界") || utf8.RuneCountInString(p.Excerpt) != 220 || !utf8.ValidString(p.Excerpt) {
		t.Fatalf("invalid bounded excerpt: %q", p.Excerpt)
	}
	for name, member := range map[string]string{"report.docx": "word/document.xml", "deck.pptx": "ppt/slides/slide1.xml", "notes.odt": "content.xml"} {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		w := zip.NewWriter(f)
		doc, err := w.Create(member)
		if err != nil {
			t.Fatal(err)
		}
		_, err = doc.Write([]byte(`<doc><p>Design &amp; research</p><p>First steps.</p></doc>`))
		if err != nil {
			t.Fatal(err)
		}
		if err = w.Close(); err != nil {
			t.Fatal(err)
		}
		f.Close()
		if got := s.PreviewItem("shared", name).Excerpt; got != "Design & research First steps." {
			t.Errorf("%s: %q", name, got)
		}
	}
	for name, body := range map[string]string{"raw.txt": "ab\x00cd", "bad.png": "not an image", "drawing.svg": "<svg/>", "bad.docx": "incomplete"} {
		mustWrite(t, filepath.Join(dir, name), body)
		p := s.PreviewItem("shared", name)
		if p.Thumbnail != "" || p.Excerpt != "" {
			t.Errorf("unexpected preview: %s", name)
		}
	}
}

func TestBrowseAndPreviewStayInTheirArea(t *testing.T) {
	s, _ := storage.Init(t.TempDir())
	mustWrite(t, filepath.Join(s.SharedDir(), "only.txt"), "shared")
	for _, v := range [][2]string{{"received", "../shared/only.txt"}, {"received", filepath.Join(s.SharedDir(), "only.txt")}, {"invalid", "only.txt"}, {"received", "only.txt"}} {
		if s.PreviewItem(v[0], v[1]).Excerpt != "" {
			t.Fatalf("unexpected preview of %v", v)
		}
	}
	if err := os.Symlink(s.SharedDir(), filepath.Join(s.ReceivedDir(), "link")); err != nil {
		t.Skip(err)
	}
	if p := s.PreviewItem("received", "link/only.txt"); p.Excerpt != "" {
		t.Fatal("preview followed a link out of its root")
	}
	if list, err := s.ListFolder("received", "link"); err == nil || len(list) != 0 {
		t.Fatalf("listed outside root: %+v %v", list, err)
	}
}

func TestPreviewBudgets(t *testing.T) {
	s, _ := storage.Init(t.TempDir())
	dir := s.ReceivedDir()
	// A valid thumbnail source padded past the file budget must not decode.
	f, err := os.Create(filepath.Join(dir, "large.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate((16 << 20) + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if s.PreviewItem("received", "large.png").Thumbnail != "" {
		t.Fatal("oversize image decoded")
	}
	if err := os.Mkdir(filepath.Join(dir, "many"), 0755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 270; i++ {
		mustWrite(t, filepath.Join(dir, "many", fmt.Sprintf("%d.bin", i)), "")
	}
	p := s.PreviewItem("received", "many")
	if p.Count != 256 || !p.More || len(p.Children) != 3 {
		t.Fatalf("uncapped folder response: %+v", p)
	}
}
