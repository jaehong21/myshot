package main

import (
	"bytes"
	"context"
	"embed"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	sc "github.com/egoist/mygo/plugins/screencapture"
	"github.com/egoist/mygo/ui"
)

var tools = []struct {
	name, key string
	code      ui.Key
	hint      string
}{
	{"Rectangle", "R", ui.KeyR, "Drag to outline a rectangle."},
	{"Arrow", "A", ui.KeyA, "Drag from the tail to the point."},
	{"Blur", "B", ui.KeyB, "Blur softens detail. Use Mask for sensitive information."},
	{"Mask", "X", ui.KeyX, "Drag to cover sensitive information with opaque black."},
	{"Spot", "S", ui.KeyS, "Drag to highlight one or more areas."},
	{"Number", "C", ui.KeyC, "Click to add numbered steps."},
	{"Text", "T", ui.KeyT, "Enter a label and click to place it. Esc exits text mode."},
	{"Crop", "K", ui.KeyK, "Drag to crop. Undo with ⌘Z."},
}

func saveFile(win *mygo.Window, data []byte, ext, folder string) (string, error) {
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent: win, DefaultPath: filepath.Join(folder, "MyShot "+time.Now().Format("2006-01-02 15.04.05")+"."+ext),
		Filters: []mygo.FileFilter{{Name: ext, Extensions: []string{ext}}},
	})
	if err != nil || path == "" {
		return "Save cancelled", err
	}
	return "Saved " + path, os.WriteFile(path, data, 0600)
}

func recordGIF(ctx context.Context, src sc.Source) ([]byte, error) {
	const limit = 15 * time.Second
	start := time.Now()
	rec, err := sc.Record(ctx, src, sc.Options{FrameRate: 12})
	if err != nil {
		return nil, err
	}
	defer func() { _ = rec.Stop() }() // Fallback for early returns; finish checks Stop.
	timer := time.NewTimer(time.Until(start.Add(limit)))
	defer timer.Stop()
	var clip gifClip
	finish := func(duration time.Duration) ([]byte, error) {
		if err := rec.Stop(); err != nil && ctx.Err() == nil {
			return nil, err
		}
		return clip.encode(duration)
	}
	for {
		select {
		case <-ctx.Done():
			return finish(min(limit, time.Since(start)))
		case <-timer.C:
			return finish(limit)
		case f, ok := <-rec.Frames():
			if !ok {
				if rec.Err() != nil && ctx.Err() == nil {
					return nil, rec.Err()
				}
				return finish(min(limit, time.Since(start)))
			}
			if f.Time.Round(10*time.Millisecond) >= limit {
				return finish(limit)
			}
			if err := clip.add(f.Image, f.Time); err != nil {
				return nil, err
			}
		}
	}
}

// Embed the directory so builds without the optional demo artwork still work.
//
//go:embed assets
var assets embed.FS

func sample() *image.RGBA {
	if data, err := assets.ReadFile("assets/afterglow.jpg"); err == nil {
		if src, err := jpeg.Decode(bytes.NewReader(data)); err == nil {
			img := image.NewRGBA(src.Bounds())
			draw.Draw(img, img.Bounds(), src, image.Point{}, draw.Src)
			return img
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, 1080, 560))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{32, 36, 48, 255}), image.Point{}, draw.Src)
	logo := iris.Image(180, 180, color.White)
	draw.Draw(img, image.Rect(450, 190, 630, 370), logo, image.Point{}, draw.Over)
	return img
}
