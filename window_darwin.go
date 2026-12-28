package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Use the system picker for its camera cursor and hover highlight. Neither
// the selection UI nor the window shadow belongs in the editor image.
func pickWindow(ctx context.Context) (*image.RGBA, error) {
	dir, err := os.MkdirTemp("", "myshot-window-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, "window.png")
	out, err := exec.CommandContext(ctx, "/usr/sbin/screencapture", "-i", "-w", "-o", "-x", path).CombinedOutput()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return windowResult(path, strings.TrimSpace(string(out)), err)
}

func windowResult(path, message string, runErr error) (*image.RGBA, error) {
	f, err := os.Open(path)
	if err == nil {
		defer func() { _ = f.Close() }()
	}
	// Escape produces no file and can return a silent exit status of 1.
	var exit *exec.ExitError
	if errors.Is(err, os.ErrNotExist) && message == "" &&
		(runErr == nil || errors.As(runErr, &exit) && exit.ExitCode() == 1) {
		return nil, nil
	}
	if runErr != nil {
		return nil, fmt.Errorf("capture window: %w %s", runErr, message)
	}
	if err != nil {
		return nil, err
	}
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba, nil
	}
	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	return rgba, nil
}
