package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color/palette"
	"image/gif"
	"log"
	"time"

	"golang.org/x/image/draw"
)

// gifClip is for short verification clips. Keep only scaled, paletted frames.
type gifClip struct {
	animation gif.GIF
	lastTick  int
}

func (c *gifClip) add(src *image.RGBA, at time.Duration) error {
	size := src.Bounds().Size()
	if size.X <= 0 || size.Y <= 0 {
		return fmt.Errorf("empty frame")
	}
	w := min(480, size.X)
	h := max(1, size.Y*w/size.X)
	rect := image.Rect(0, 0, w, h)
	g := &c.animation
	if n := len(g.Image); n > 0 {
		if rect != g.Image[0].Bounds() {
			return fmt.Errorf("window resized during capture")
		}
		tick := int(at.Round(10*time.Millisecond) / (10 * time.Millisecond))
		if tick <= c.lastTick {
			return fmt.Errorf("non-increasing frame timestamp: %s", at)
		}
		g.Delay[n-1] = tick - c.lastTick
		c.lastTick = tick
	}
	rgba := image.NewRGBA(rect)
	draw.ApproxBiLinear.Scale(rgba, rect, src, src.Bounds(), draw.Src, nil)
	frame := image.NewPaletted(rect, palette.Plan9)
	draw.Draw(frame, rect, rgba, image.Point{}, draw.Src)
	g.Image = append(g.Image, frame)
	g.Delay = append(g.Delay, 0)
	return nil
}

func (c *gifClip) encode(duration time.Duration) ([]byte, error) {
	g := &c.animation
	if len(g.Image) == 0 {
		return nil, fmt.Errorf("no frames")
	}
	g.Delay[len(g.Delay)-1] = max(1, int(duration/(10*time.Millisecond))-c.lastTick)
	var buf bytes.Buffer
	err := gif.EncodeAll(&buf, g)
	return buf.Bytes(), err
}

func (c *gifClip) verify(duration time.Duration) error {
	data, err := c.encode(duration)
	if err != nil {
		return err
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return err
	}
	n := len(g.Image)
	if n < 2 || bytes.Equal(g.Image[0].Pix, g.Image[n-1].Pix) {
		return fmt.Errorf("no visible change in recorded frames")
	}
	var total time.Duration
	for _, ticks := range g.Delay {
		total += time.Duration(ticks) * 10 * time.Millisecond
	}
	log.Printf("GIF %d bytes, %d frames, playback %v", len(data), n, total)
	if total != duration {
		return fmt.Errorf("expected duration %v", duration)
	}
	return nil
}
