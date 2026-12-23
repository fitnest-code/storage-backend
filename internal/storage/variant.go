package storage

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/disintegration/imaging"
)

// Only these widths exist, so a client cannot fill the disk with one copy per pixel.
var variantWidths = []int{320, 640, 1280}

const (
	variantQuality = 80
	// A decoded pixel takes up to 4 bytes; bigger pictures are sent as they are.
	maxVariantPixels = 50_000_000
)

// resizeSlots keeps the memory of decoded pictures small when many are asked for at once.
var resizeSlots = make(chan struct{}, 2)

// VariantWidth returns the smallest prepared width that covers the wanted one; 0 means the original.
func VariantWidth(wanted string) int {
	n, err := strconv.Atoi(wanted)
	if err != nil || n <= 0 {
		return 0
	}
	for _, w := range variantWidths {
		if n <= w {
			return w
		}
	}
	return 0
}

func variantPath(original string, width int) string {
	return original + ".w" + strconv.Itoa(width)
}

// EnsureVariant returns a smaller copy of a cached picture, made once. Whatever cannot be made smaller
// (SVG, GIF, an already small or a damaged picture) is answered with the original.
func (s *StorageService) EnsureVariant(ctx context.Context, original string, width int) string {
	target := variantPath(original, width)
	if _, err := os.Stat(target); err == nil {
		return target
	}
	done := s.sfg.DoChan(target, func() (interface{}, error) {
		resizeSlots <- struct{}{}
		defer func() { <-resizeSlots }()
		return nil, makeVariant(original, target, width)
	})
	select {
	case res := <-done:
		if res.Err != nil {
			fmt.Printf("[Storage] Resize of %s to %d failed: %v\n", filepath.Base(original), width, res.Err)
			return original
		}
		return target
	case <-ctx.Done():
		return original
	}
}

func makeVariant(original, target string, width int) (err error) {
	// A panic here would stop the whole service, not one request.
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("decoder panic: %v", r)
		}
	}()
	f, err := os.Open(original)
	if err != nil {
		return err
	}
	cfg, format, err := image.DecodeConfig(f)
	_ = f.Close()
	resizable := err == nil && (format == "jpeg" || format == "png" || format == "webp") &&
		cfg.Width*cfg.Height <= maxVariantPixels
	if !resizable {
		return keepOriginal(original, target)
	}

	img, err := imaging.Open(original, imaging.AutoOrientation(true))
	if err != nil {
		return keepOriginal(original, target)
	}
	if img.Bounds().Dx() <= width {
		return keepOriginal(original, target)
	}
	img = imaging.Resize(img, width, 0, imaging.Lanczos)

	var out bytes.Buffer
	if isOpaque(img) {
		err = jpeg.Encode(&out, img, &jpeg.Options{Quality: variantQuality})
	} else {
		err = png.Encode(&out, img)
	}
	if err != nil {
		return err
	}
	if st, err := os.Stat(original); err == nil && int64(out.Len()) >= st.Size() {
		return keepOriginal(original, target)
	}
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, out.Bytes(), 0644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, target)
}

// keepOriginal remembers the decision without a second copy, so the picture is not decoded again next time.
func keepOriginal(original, target string) error {
	if err := os.Link(original, target); err != nil && !os.IsExist(err) {
		return err
	}
	return nil
}

// ContentType tells what a file really is, from its bytes. Anything that is not media is a plain download, so
// a stored HTML page is never opened as a page.
func ContentType(path string) string {
	head, err := readHead(path, 1024)
	if err != nil {
		return "application/octet-stream"
	}
	detected := http.DetectContentType(head)
	for _, prefix := range []string{"image/", "video/", "audio/", "application/pdf"} {
		if len(detected) >= len(prefix) && detected[:len(prefix)] == prefix {
			return detected
		}
	}
	// Not checked for scripts here: older files were never checked, and the answer forbids scripts anyway.
	if isSVG(head) {
		return "image/svg+xml"
	}
	return "application/octet-stream"
}
