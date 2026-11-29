package storage

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Preview contains only display-safe derivatives, never source bytes or HTML.
// For a folder, Count is a bounded immediate-child count (More = lower bound).
type Preview struct {
	Thumbnail string   `json:"thumbnail,omitempty"`
	Excerpt   string   `json:"excerpt,omitempty"`
	Sample    string   `json:"sample,omitempty"`
	Children  []string `json:"children,omitempty"`
	Count     int      `json:"count"`
	More      bool     `json:"more,omitempty"`
}

func (s *Store) browseRoot(which, rel string) (*os.Root, string, error) {
	if which != ReceivedDirName && which != SharedDirName {
		return nil, "", fmt.Errorf("unknown storage area")
	}
	if rel == "" {
		rel = "."
	}
	if rel != "." {
		for _, part := range strings.Split(rel, "/") {
			if !validName(part) || hiddenOrPartial(part) {
				return nil, "", fmt.Errorf("invalid item")
			}
		}
	}
	local, err := filepath.Localize(rel)
	if err != nil {
		return nil, "", err
	}
	r, err := s.openArea(filepath.Join(s.root, which))
	return r, local, err
}

func visible(d fs.DirEntry) bool {
	return !hiddenOrPartial(d.Name()) && (d.IsDir() || d.Type().IsRegular())
}

// ListFolder returns only visible immediate children. Previews are requested
// separately so an off-screen image never delays a directory listing.
func (s *Store) ListFolder(which, rel string) ([]FileInfo, error) {
	r, local, err := s.browseRoot(which, rel)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return listDir(r.FS(), filepath.ToSlash(local), filepath.Join(s.root, which, local))
}

// ListDir is the non-recursive storage listing. The Wails bridge uses the
// area-scoped ListFolder rather than accepting an absolute directory here.
func (s *Store) ListDir(dir string) ([]FileInfo, error) {
	return listDir(os.DirFS(dir), ".", dir)
}

func listDir(tree fs.FS, local, dir string) ([]FileInfo, error) {
	entries, err := fs.ReadDir(tree, local)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]FileInfo, 0, len(entries))
	for _, d := range entries {
		if !visible(d) {
			continue
		}
		st, err := d.Info()
		if err != nil {
			continue
		}
		out = append(out, FileInfo{Name: d.Name(), Path: filepath.Join(dir, d.Name()), Size: st.Size(), ModTime: st.ModTime(), IsDir: d.IsDir()})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].IsDir && !out[j].IsDir })
	return out, nil
}

func (s *Store) PreviewItem(which, rel string) Preview {
	r, local, err := s.browseRoot(which, rel)
	if err != nil {
		return Preview{}
	}
	defer r.Close()
	st, err := r.Lstat(local)
	if err != nil {
		return Preview{}
	}
	if !st.IsDir() {
		return filePreview(r, local)
	}
	dir, err := r.Open(local)
	if err != nil {
		return Preview{}
	}
	defer dir.Close()
	entries, err := dir.ReadDir(257)
	if err != nil && err != io.EOF {
		return Preview{}
	}
	p := Preview{More: len(entries) > 256}
	if p.More {
		entries = entries[:256]
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	attempts := 0
	for _, d := range entries {
		if !visible(d) {
			continue
		}
		p.Count++
		if len(p.Children) < 3 {
			p.Children = append(p.Children, d.Name())
		}
		if d.IsDir() || p.Sample != "" || attempts >= 3 || previewKind(d.Name()) == "" {
			continue
		}
		attempts++
		child := filePreview(r, filepath.Join(local, d.Name()))
		if child.Thumbnail != "" || child.Excerpt != "" {
			p.Sample, p.Thumbnail, p.Excerpt = d.Name(), child.Thumbnail, child.Excerpt
		}
	}
	return p
}

// CatalogPreview is called only after the app checks the exact catalog row.
func CatalogPreview(path string) Preview {
	r, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return Preview{}
	}
	defer r.Close()
	return filePreview(r, filepath.Base(path))
}

func previewKind(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif":
		return "image"
	case ".txt", ".md", ".csv", ".log":
		return "text"
	case ".docx":
		return "word/document.xml"
	case ".pptx":
		return "ppt/slides/slide1.xml"
	case ".xlsx":
		return "xl/sharedStrings.xml"
	case ".odt", ".odp", ".ods":
		return "content.xml"
	}
	return ""
}

func filePreview(r *os.Root, local string) Preview {
	kind := previewKind(local)
	if kind == "" {
		return Preview{}
	}
	st, err := r.Lstat(local)
	if err != nil || !st.Mode().IsRegular() {
		return Preview{}
	}
	f, err := r.Open(local)
	if err != nil {
		return Preview{}
	}
	defer f.Close()
	switch kind {
	case "image":
		return Preview{Thumbnail: thumbnail(f, st.Size())}
	case "text":
		b, err := io.ReadAll(io.LimitReader(f, 4096))
		if err != nil {
			return Preview{}
		}
		// A prefix read may end in the middle of one UTF-8 character.
		for i := 0; len(b) > 0 && i < utf8.UTFMax-1 && !utf8.Valid(b); i++ {
			b = b[:len(b)-1]
		}
		if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
			return Preview{}
		}
		return Preview{Excerpt: excerpt(string(b))}
	default:
		return Preview{Excerpt: officeExcerpt(f, st.Size(), kind)}
	}
}

func excerpt(s string) string {
	s = strings.Join(strings.Fields(strings.TrimPrefix(s, "\uFEFF")), " ")
	if strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) > 220 {
		return string(r[:219]) + "…"
	}
	return s
}

func officeExcerpt(f *os.File, size int64, member string) string {
	// Bound the central directory as well as decompressed XML. Never extract
	// an archive to disk, follow relationships, or interpret embedded markup.
	if size > 8<<20 {
		return ""
	}
	z, err := zip.NewReader(f, size)
	if err != nil {
		return ""
	}
	r, err := z.Open(member)
	if err != nil {
		return ""
	}
	defer r.Close()
	d := xml.NewDecoder(io.LimitReader(r, 64<<10))
	var text strings.Builder
	for text.Len() < 1024 {
		t, err := d.Token()
		if err != nil {
			break
		}
		if c, ok := t.(xml.CharData); ok {
			if s := strings.TrimSpace(string(c)); s != "" {
				text.WriteString(s)
				text.WriteByte(' ')
			}
		}
	}
	return excerpt(text.String())
}

// Budget compressed bytes, decoded pixels, output dimensions and concurrent
// decodes separately. Unsupported/large/corrupt media simply use a type icon.
var decodeSlots = make(chan struct{}, 2)

func thumbnail(f *os.File, size int64) string {
	if size > 16<<20 {
		return ""
	}
	decodeSlots <- struct{}{}
	defer func() { <-decodeSlots }()
	// Validate and decode the same bounded snapshot, even if a user is
	// editing the file while the library is visible.
	data, err := io.ReadAll(io.NewSectionReader(f, 0, size))
	if err != nil {
		return ""
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16384 || cfg.Height > 16384 || int64(cfg.Width)*int64(cfg.Height) > 16_000_000 {
		return ""
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	const edge = 256
	w, h := cfg.Width, cfg.Height
	if largest := max(w, h); largest > edge {
		w, h = max(1, w*edge/largest), max(1, h*edge/largest)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	b := img.Bounds()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.Set(x, y, img.At(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h))
		}
	}
	var out bytes.Buffer
	if jpeg.Encode(&out, dst, &jpeg.Options{Quality: 75}) != nil {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(out.Bytes())
}
