package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"slices"
	"testing"
	"time"
)

func TestGIFTiming(t *testing.T) {
	var clip gifClip
	frame := image.NewRGBA(image.Rect(0, 0, 960, 20))
	for i, ms := range []int{30, 150, 980} {
		frame.SetRGBA(0, 0, color.RGBA{R: uint8(100 * i), A: 255})
		if err := clip.add(frame, time.Duration(ms)*time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	data, err := clip.encode(2 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(g.Delay, []int{15, 83, 102}) || g.Config.Width != 480 || g.Config.Height != 10 {
		t.Fatalf("unexpected GIF: delays %v, dimensions %dx%d", g.Delay, g.Config.Width, g.Config.Height)
	}
}

func TestGIFInvalidInput(t *testing.T) {
	var clip gifClip
	if _, err := clip.encode(time.Second); err == nil {
		t.Fatal("encoded an empty clip")
	}
	if err := clip.add(image.NewRGBA(image.Rect(0, 0, 10, 10)), 0); err != nil {
		t.Fatal(err)
	}
	if err := clip.add(image.NewRGBA(image.Rect(0, 0, 20, 10)), time.Second); err == nil {
		t.Fatal("accepted a resized frame")
	}
}
