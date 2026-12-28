package main

import (
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWindowResult(t *testing.T) {
	path := filepath.Join(t.TempDir(), "window.png")
	exit := exec.Command("/usr/bin/false").Run()
	for _, result := range []error{nil, exit} {
		if img, err := windowResult(path, "", result); img != nil || err != nil {
			t.Fatalf("cancel: %v, %v", img, err)
		}
	}
	if _, err := windowResult(path, "capture failed", exit); !errors.Is(err, exit) {
		t.Fatal("lost capture failure", err)
	}
	src := image.NewNRGBA(image.Rect(0, 0, 8, 5))
	src.SetNRGBA(2, 3, color.NRGBA{R: 255, A: 128})
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, src); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	img, err := windowResult(path, "", nil)
	if err != nil || img == nil || img.Bounds() != src.Bounds() || img.RGBAAt(2, 3) != (color.RGBA{R: 128, A: 128}) {
		t.Fatal("unexpected window image", img, err)
	}
}
