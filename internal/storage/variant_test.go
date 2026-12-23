package storage

import (
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func writeJPEG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * y), G: uint8(x + y), B: uint8(y), A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, nil); err != nil {
		t.Fatal(err)
	}
}

func widthOf(t *testing.T, path string) int {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Width
}

func TestVariantWidth_OnlyPreparedSizes(t *testing.T) {
	for in, want := range map[string]int{"": 0, "x": 0, "-5": 0, "1": 320, "320": 320, "321": 640, "1280": 1280, "9999": 0} {
		if got := VariantWidth(in); got != want {
			t.Errorf("VariantWidth(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestEnsureVariant_ShrinksOnceForManyCallers(t *testing.T) {
	s := &StorageService{storageDir: t.TempDir()}
	original := filepath.Join(s.storageDir, "1")
	writeJPEG(t, original, 900, 600)

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got := s.EnsureVariant(context.Background(), original, 320); widthOf(t, got) != 320 {
				t.Errorf("width of %s is not 320", got)
			}
		}()
	}
	wg.Wait()
	if widthOf(t, original) != 900 {
		t.Fatal("the original was changed")
	}
}

func TestEnsureVariant_KeepsWhatCannotShrink(t *testing.T) {
	s := &StorageService{storageDir: t.TempDir()}
	small := filepath.Join(s.storageDir, "1")
	writeJPEG(t, small, 100, 100)
	if got := s.EnsureVariant(context.Background(), small, 320); widthOf(t, got) != 100 {
		t.Fatal("a small picture must stay as it is")
	}
	broken := filepath.Join(s.storageDir, "2")
	if err := os.WriteFile(broken, []byte("\xff\xd8\xff broken"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.EnsureVariant(context.Background(), broken, 320)); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureFileCached_FileOnDiskNeedsNoAzure(t *testing.T) {
	// The service has no Azure client: a question to Azure would panic.
	s := &StorageService{storageDir: t.TempDir()}
	s.metaCache.Store("7", &FileMetadata{FileName: "a.jpg"})
	writeJPEG(t, filepath.Join(s.storageDir, "7"), 10, 10)

	path, name, _, err := s.EnsureFileCached(context.Background(), "/api/v1/media/stream/7")
	if err != nil || name != "a.jpg" || path != filepath.Join(s.storageDir, "7") {
		t.Fatalf("got %q %q %v", path, name, err)
	}
}

func TestIsNumericID(t *testing.T) {
	for id, want := range map[string]bool{"123": true, "": false, "metadata.json": false, "1.w320": false, "..": false} {
		if isNumericID(id) != want {
			t.Errorf("isNumericID(%q) != %v", id, want)
		}
	}
}

func TestSVG_ScriptsAreRefused(t *testing.T) {
	ok := []string{
		`<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0"/></svg>`,
		`<?xml version="1.0"?><!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd"><svg><style>.a{fill:red}</style><use href="#a"/></svg>`,
	}
	bad := []string{
		`<html><body><svg></svg><script>alert(1)</script></body></html>`,
		`<svg><script>alert(1)</script></svg>`,
		`<svg onload="alert(1)"></svg>`,
		`<svg><a href="java&#10;script:alert(1)"><text>x</text></a></svg>`,
		`<svg><foreignObject><body/></foreignObject></svg>`,
		`<!DOCTYPE svg [<!ENTITY x "<script/>">]><svg>&x;</svg>`,
		`<svg><path`,
	}
	check := func(content string, want bool) {
		path := filepath.Join(t.TempDir(), "f.svg")
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		if _, _, _, _, err := PrepareImage(path); (err == nil) != want {
			t.Errorf("accepted=%v, want %v: %s", err == nil, want, content)
		}
	}
	for _, c := range ok {
		check(c, true)
	}
	for _, c := range bad {
		check(c, false)
	}
}

func TestContentType_PagesAreNotServedAsPages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "1")
	if err := os.WriteFile(path, []byte("<html><script>alert(1)</script></html>"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := ContentType(path); got != "application/octet-stream" {
		t.Fatalf("got %s", got)
	}
}
