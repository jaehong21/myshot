package main

import (
	"context"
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
		Parent: win, DefaultPath: filepath.Join(saveFolder(folder), "MyShot "+time.Now().Format("2006-01-02 15.04.05")+"."+ext),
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
