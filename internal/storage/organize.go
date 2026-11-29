package storage

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Category subfolder names under received/ and shared/.
const (
	CatImages        = "images"
	CatDocuments     = "documents"
	CatPresentations = "presentations"
)

// categoryFor returns the target subfolder for a filename, or "" if unknown.
func categoryFor(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".svg", ".heic", ".heif", ".tiff", ".tif", ".ico", ".raw", ".cr2", ".nef":
		return CatImages
	case ".pdf", ".doc", ".docx", ".txt", ".rtf", ".odt", ".md", ".csv", ".xls", ".xlsx", ".ods", ".epub", ".pages":
		return CatDocuments
	case ".ppt", ".pptx", ".odp", ".key":
		return CatPresentations
	default:
		return ""
	}
}

// A Change lets the app retarget an existing catalog row without importing
// a previously unregistered file. Also returned on partial failure.
type Change struct{ From, To string }

type OrganizeResult struct {
	Moved      int      `json:"moved"`
	Duplicates int      `json:"duplicates"`
	Skipped    int      `json:"skipped"`
	Changes    []Change `json:"-"`
}

func hiddenOrPartial(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasSuffix(strings.ToLower(name), ".part")
}

// Open each managed area as its own filesystem boundary. Never organize or
// preview through a symlink substituting for the received/shared directory.
func (s *Store) openArea(dir string) (*os.Root, error) {
	if dir != s.ReceivedDir() && dir != s.SharedDir() {
		return nil, fmt.Errorf("storage: not a managed folder: %s", dir)
	}
	base, err := os.OpenRoot(s.root)
	if err != nil {
		return nil, err
	}
	defer base.Close()
	name := filepath.Base(dir)
	st, err := base.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("storage: not a directory: %s", dir)
	}
	return base.OpenRoot(name)
}

// Organize only loose files and the immediate contents of the three managed
// categories. User-created folder trees and unknown extensions stay put.
func (s *Store) OrganizeDir(dir string) (OrganizeResult, error) {
	s.placement.Lock()
	defer s.placement.Unlock()
	var res OrganizeResult
	r, err := s.openArea(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return res, nil
	}
	if err != nil {
		return res, err
	}
	defer r.Close()
	for _, folder := range []string{".", CatImages, CatDocuments, CatPresentations} {
		if folder != "." {
			st, err := r.Lstat(folder)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return res, err
			}
			if !st.IsDir() {
				continue
			}
		}
		entries, err := fs.ReadDir(r.FS(), folder)
		if err != nil {
			return res, err
		}
		for _, d := range entries {
			if d.IsDir() {
				continue
			}
			name := d.Name()
			cat := categoryFor(name)
			if !d.Type().IsRegular() || hiddenOrPartial(name) || cat == "" {
				res.Skipped++
				continue
			}
			src := filepath.Join(folder, name)
			var dst string
			var duplicate bool
			if folder == cat {
				// Earlier versions generated name_1.ext even for exact retries.
				base, n := splitNumber(name)
				// Only the old organizer's _1 ... _999 range is eligible
				// for repair. Do not treat date/camera serials as retries.
				if n == 0 || n >= 1000 {
					continue
				}
				dst, err = matchingCopy(r, src, cat, base, n)
				if err == nil && dst == "" {
					continue
				}
				if err == nil {
					err = r.Remove(src)
				}
				duplicate = true
			} else {
				dst, duplicate, err = place(r, src, name)
			}
			if err != nil {
				return res, fmt.Errorf("organize %s: %w", src, err)
			}
			if duplicate {
				res.Duplicates++
			} else {
				res.Moved++
			}
			res.Changes = append(res.Changes, Change{filepath.Join(dir, src), filepath.Join(dir, dst)})
		}
	}
	return res, nil
}

// ClassifyAndMove classifies an already-complete loose file.
func (s *Store) ClassifyAndMove(dir, name string) (string, error) {
	path, _, err := s.PlaceFile(dir, name, name)
	return path, err
}

// PlaceFile publishes a completed upload (or loose file) at its final path.
// If an older install left a loose original with this name, file that original
// first rather than clobbering it or duplicating it at the root. Report the
// original's move even on partial failure so the catalog can follow it.
func (s *Store) PlaceFile(dir, sourceName, name string) (string, *Change, error) {
	if !validName(name) || !validName(sourceName) {
		return "", nil, fmt.Errorf("storage: invalid filename")
	}
	s.placement.Lock()
	defer s.placement.Unlock()
	r, err := s.openArea(dir)
	if err != nil {
		return "", nil, err
	}
	defer r.Close()
	var prior *Change
	if sourceName != name && categoryFor(name) != "" && !hiddenOrPartial(name) {
		old, err := r.Lstat(name)
		switch {
		case err == nil && old.Mode().IsRegular():
			dst, _, err := place(r, name, name)
			if err != nil {
				return "", nil, err
			}
			prior = &Change{filepath.Join(dir, name), filepath.Join(dir, dst)}
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return "", nil, err
		}
	}
	dst, _, err := place(r, sourceName, name)
	if err != nil {
		return "", prior, err
	}
	return filepath.Join(dir, dst), prior, nil
}

func validName(name string) bool {
	return filepath.IsLocal(name) && name != "." && !strings.ContainsAny(name, `/\`)
}

// splitNumber recognizes only the collision suffix we generate (no leading zeros).
func splitNumber(name string) (string, int) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	i := strings.LastIndexByte(stem, '_')
	if i < 0 {
		return name, 0
	}
	prefix, digits := stem[:i], stem[i+1:]
	n, err := strconv.Atoi(digits)
	if err != nil || n <= 0 || strconv.Itoa(n) != digits {
		return name, 0
	}
	return prefix + ext, n
}

// matchingCopy checks all existing collision siblings, even across gaps left
// by deletes. Compare length first, then hash actual bytes in bounded memory.
// before > 0 restricts legacy cleanup to an earlier sibling, never src itself.
func matchingCopy(r *os.Root, src, folder, name string, before int) (string, error) {
	// No collision: preserve the requested name. In particular, do not
	// merge independently named photo_1 and photo_2 if photo never existed.
	dst := filepath.Join(folder, name)
	canonical, err := r.Lstat(dst)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if before > 0 && !canonical.Mode().IsRegular() {
		return "", nil
	}
	st, err := r.Lstat(src)
	if err != nil {
		return "", err
	}
	var srcHash []byte
	match := func(dst string) (bool, error) {
		other, err := r.Lstat(dst)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if !other.Mode().IsRegular() || st.Size() != other.Size() {
			return false, nil
		}
		if os.SameFile(st, other) {
			return true, nil
		}
		if srcHash == nil {
			srcHash, err = digest(r, src)
			if err != nil {
				return false, err
			}
		}
		h, err := digest(r, dst)
		if err != nil || !bytes.Equal(srcHash, h) {
			return false, err
		}
		// A loose drop may still be changing outside the app. Do not unlink
		// it based on a comparison that no longer describes either file.
		return true, errors.Join(unchanged(r, src, st), unchanged(r, dst, other))
	}
	entries, err := fs.ReadDir(r.FS(), filepath.ToSlash(folder))
	if err != nil {
		return "", err
	}
	// Return the spelling already on disk on a case-insensitive volume;
	// otherwise a retry can create a second, differently cased SQLite path.
	for _, e := range entries {
		if sameFilename(e.Name(), name) {
			dst = filepath.Join(folder, e.Name())
			break
		}
	}
	if ok, err := match(dst); ok || err != nil {
		return dst, err
	}
	for _, e := range entries {
		base, n := splitNumber(e.Name())
		if n == 0 || (before > 0 && n >= before) || !sameFilename(base, name) {
			continue
		}
		dst := filepath.Join(folder, e.Name())
		if ok, err := match(dst); ok || err != nil {
			return dst, err
		}
	}
	return "", nil
}

func sameFilename(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func unchanged(r *os.Root, path string, before fs.FileInfo) error {
	after, err := r.Lstat(path)
	if err != nil {
		return err
	}
	if !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return fmt.Errorf("file changed while organizing: %s; try again when the write is complete", path)
	}
	return nil
}

func digest(r *os.Root, path string) ([]byte, error) {
	f, err := r.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

func place(r *os.Root, src, name string) (string, bool, error) {
	folder := categoryFor(name)
	if folder == "" || hiddenOrPartial(name) {
		folder = "."
	}
	st, err := r.Lstat(src)
	if err != nil {
		return "", false, err
	}
	if !st.Mode().IsRegular() {
		return "", false, fmt.Errorf("not a regular file: %s", src)
	}
	dst := filepath.Join(folder, name)
	if dst == src {
		return dst, false, nil
	}
	if folder != "." {
		if err := r.Mkdir(folder, 0755); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", false, err
		}
		d, err := r.Lstat(folder)
		if err != nil {
			return "", false, err
		}
		if !d.IsDir() {
			return "", false, fmt.Errorf("not a category directory: %s", folder)
		}
	}
	copyPath, err := matchingCopy(r, src, folder, name, 0)
	if err != nil {
		return "", false, err
	}
	if copyPath != "" {
		return copyPath, true, r.Remove(src)
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 1; ; n++ {
		err := moveExclusive(r, src, dst, st)
		if !errors.Is(err, fs.ErrExist) {
			return dst, false, err
		}
		dst = filepath.Join(folder, fmt.Sprintf("%s_%d%s", stem, n, ext))
	}
}

// Link/unlink is an atomic no-replace publish on NTFS and Unix filesystems.
// On e.g. FAT or a mounted category use an exclusive copy, and don't remove
// the source until all bytes are flushed and the destination is closed.
func moveExclusive(r *os.Root, src, dst string, st fs.FileInfo) error {
	if err := r.Link(src, dst); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return err
		}
		in, err := r.Open(src)
		if err != nil {
			return err
		}
		out, err := r.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, st.Mode().Perm())
		if err != nil {
			in.Close()
			return err
		}
		_, err = io.Copy(out, in)
		in.Close()
		if err == nil {
			err = out.Sync()
		}
		err = errors.Join(err, out.Close())
		if err == nil {
			err = unchanged(r, src, st)
		}
		if err != nil {
			return errors.Join(err, r.Remove(dst))
		}
	}
	if err := r.Remove(src); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(err, r.Remove(dst))
	}
	return nil
}
