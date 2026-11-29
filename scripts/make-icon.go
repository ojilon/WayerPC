// Command make-icon exports the app's native icons from the same editable SVG
// used by the frontend. Run from the repository root with resvg on PATH:
//
//	go run scripts/make-icon.go
//
// These are checked-in design assets, not a frontend or installer build step.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

const artwork = "frontend/public/wayer-icon.svg"

func main() {
	if err := generate(); err != nil {
		fmt.Fprintln(os.Stderr, "make-icon:", err)
		os.Exit(1)
	}
}

func generate() error {
	renderer, err := exec.LookPath("resvg")
	if err != nil {
		return fmt.Errorf("resvg CLI required only to regenerate artwork (see BUILD.md): %w", err)
	}
	render := func(size int) ([]byte, error) {
		cmd := exec.Command(renderer, "--skip-system-fonts", "--width", strconv.Itoa(size), artwork, "-c")
		cmd.Stderr = os.Stderr
		data, err := cmd.Output()
		if err != nil {
			return nil, err
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		if cfg.Width != size || cfg.Height != size {
			return nil, fmt.Errorf("artwork must be square: got %dx%d", cfg.Width, cfg.Height)
		}
		return data, nil
	}
	appPNG, err := render(1024)
	if err != nil {
		return err
	}

	// ICONDIRENTRYs precede the payloads. Render each scale at its actual size
	// so taskbar/Explorer views don't have to shrink a single large bitmap.
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 128, 256}
	ico := make([]byte, 6+16*len(sizes))
	le := binary.LittleEndian
	le.PutUint16(ico[2:], 1) // type: icon
	le.PutUint16(ico[4:], uint16(len(sizes)))
	for i, size := range sizes {
		frame, err := render(size)
		if err != nil {
			return err
		}
		if size < 256 {
			frame, err = bitmapFrame(frame)
			if err != nil {
				return err
			}
		}
		entry := ico[6+i*16:][:16]
		entry[0], entry[1] = byte(size), byte(size) // 0 encodes 256
		le.PutUint16(entry[4:], 1)
		le.PutUint16(entry[6:], 32)
		le.PutUint32(entry[8:], uint32(len(frame)))
		le.PutUint32(entry[12:], uint32(len(ico)))
		ico = append(ico, frame...)
	}
	if err := os.MkdirAll(filepath.Join("build", "windows"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join("build", "appicon.png"), appPNG, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join("build", "windows", "icon.ico"), ico, 0o644); err != nil {
		return err
	}
	fmt.Println("wrote build/appicon.png and build/windows/icon.ico")
	return nil
}

// A Windows DIB with a bottom-up BGRA bitmap and a DWORD-aligned AND mask.
// Use this broadly supported encoding for small icons; the 256px frame is PNG.
func bitmapFrame(data []byte) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	maskStride := (w + 31) / 32 * 4
	out := make([]byte, 40+w*h*4+maskStride*h)
	le := binary.LittleEndian
	le.PutUint32(out, 40) // BITMAPINFOHEADER
	le.PutUint32(out[4:], uint32(w))
	le.PutUint32(out[8:], uint32(h*2)) // includes the mask
	le.PutUint16(out[12:], 1)
	le.PutUint16(out[14:], 32)
	mask := out[40+w*h*4:]
	for y := range h {
		row := h - 1 - y
		for x := range w {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			pixel := out[40+(row*w+x)*4:][:4]
			pixel[0], pixel[1], pixel[2], pixel[3] = c.B, c.G, c.R, c.A
			if c.A == 0 {
				mask[row*maskStride+x/8] |= 0x80 >> (x % 8)
			}
		}
	}
	return out, nil
}
