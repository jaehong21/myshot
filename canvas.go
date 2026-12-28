package main

import (
	"context"
	"image"
	"math"
	"time"

	"github.com/disintegration/imaging"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type canvasZoom struct {
	manual, current *ui.Signal[int] // manual == 0 follows the available space
	pan             ui.Point
}

func newCanvasZoom() *canvasZoom {
	return &canvasZoom{manual: ui.NewSignal(0), current: ui.NewSignal(100)}
}

func (z *canvasZoom) set(percent int) {
	if percent == z.manual.Peek() {
		return
	}
	z.pan = ui.Point{}
	z.manual.Set(percent)
}

func (z *canvasZoom) step(in bool) {
	now := z.current.Peek()
	next := 1
	for _, level := range []int{1, 2, 5, 10, 15, 25, 33, 50, 67, 75, 90, 100, 125, 150, 200, 300, 400, 600, 800} {
		if in && level > now {
			z.set(level)
			return
		}
		if level < now {
			next = level
		}
	}
	if !in {
		z.set(next)
	}
}

var zoomKeys = map[ui.KeyShortcut]func(*canvasZoom){
	{Mods: ui.Cmd, Key: ui.KeyEqual}:            func(z *canvasZoom) { z.step(true) },
	{Mods: ui.Cmd | ui.Shift, Key: ui.KeyEqual}: func(z *canvasZoom) { z.step(true) },
	{Mods: ui.Cmd, Key: ui.KeyMinus}:            func(z *canvasZoom) { z.step(false) },
	{Mods: ui.Cmd, Key: ui.Key0}:                func(z *canvasZoom) { z.set(100) },
	{Mods: ui.Cmd, Key: ui.Key9}:                func(z *canvasZoom) { z.set(0) },
}

func isZoomKey(k ui.KeyShortcut) bool { return zoomKeys[k] != nil }

func (z *canvasZoom) shortcuts() {
	for k, action := range zoomKeys {
		ui.Shortcut(k.Mods, k.Key, func() { action(z) })
	}
}

// At 100% one source pixel maps to one device pixel, including on Retina.
func imageViewport(size image.Point, w, h, scale float32, percent int, pan ui.Point) ui.Rect {
	k := float32(percent) / 100 / scale
	if percent == 0 {
		const inset = 20
		k = min(1/scale, max(0, w-2*inset)/float32(size.X), max(0, h-2*inset)/float32(size.Y))
	}
	axis := func(available, length, offset float32) float32 {
		free := available - length
		v := free / 2
		if free < 0 {
			v = max(free, min(0, v+offset))
		}
		return float32(math.Round(float64(v*scale))) / scale
	}
	length := func(n int) float32 {
		if k <= 0 {
			return 0
		}
		return max(1, float32(math.Round(float64(float32(n)*k*scale)))) / scale
	}
	width, height := length(size.X), length(size.Y)
	return ui.Rect{X: axis(w, width, pan.X), Y: axis(h, height, pan.Y), W: width, H: height}
}

func deviceSize(r ui.Rect, scale float32) image.Point {
	return image.Pt(int(math.Round(float64(r.W*scale))), int(math.Round(float64(r.H*scale))))
}

// During a resize the original bitmap is immediately available. Once the
// window settles, resample from the source once at the exact display size.
func reducedPreview(ctx context.Context, img *image.RGBA, target image.Point) (*ui.Bitmap, error) {
	if target.X <= 0 || target.Y <= 0 || target.X >= img.Rect.Dx() && target.Y >= img.Rect.Dy() {
		return nil, nil
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(60 * time.Millisecond):
	}
	resized := imaging.Resize(img, target.X, target.Y, imaging.Lanczos)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return ui.NewBitmap(resized), nil
}

func pixel(r ui.Rect, size image.Point, x, y float32) image.Point {
	axis := func(v, origin, length float32, n int) int {
		return min(n, max(0, int(math.Round(float64((v-origin)/length)*float64(n)))))
	}
	return image.Pt(axis(x, r.X, r.W, size.X), axis(y, r.Y, r.H, size.Y))
}

// Area selection draws its own pointer so the guides share its exact center.
func crosshair(p *ui.Painter, box ui.Rect, at ui.Point, guides bool) {
	const arm = 10
	snap := func(v float32) float32 {
		return float32(math.Floor(float64(v*p.Scale()))) / p.Scale()
	}
	x, y := snap(box.X+at.X), snap(box.Y+at.Y)
	if guides {
		gray, highlight := s.RGBA(0, 0, 0, .36), s.RGBA(255, 255, 255, .32)
		for i := box.X; i < box.X+box.W; i += 6 {
			p.Fill(ui.Rect{X: i, Y: y, W: 2, H: 1}, gray, 0)
			p.Fill(ui.Rect{X: i + 2, Y: y, W: 2, H: 1}, highlight, 0)
		}
		for i := box.Y; i < box.Y+box.H; i += 6 {
			p.Fill(ui.Rect{X: x, Y: i, W: 1, H: 2}, gray, 0)
			p.Fill(ui.Rect{X: x, Y: i + 2, W: 1, H: 2}, highlight, 0)
		}
	}
	// A light outline keeps the black cross legible over dark windows.
	for pad, col := range []s.Color{s.RGBA(255, 255, 255, .8), s.RGB(0, 0, 0)} {
		d := float32(1 - pad)
		p.Fill(ui.Rect{X: x - arm - d, Y: y - d, W: 2*arm + 1 + 2*d, H: 1 + 2*d}, col, 0)
		p.Fill(ui.Rect{X: x - d, Y: y - arm - d, W: 1 + 2*d, H: 2*arm + 1 + 2*d}, col, 0)
	}
}

func canvas(img *image.RGBA, initialPointer *ui.Point, zoom *canvasZoom, currentStroke func() stroke, done func(image.Point, image.Point)) {
	area := initialPointer != nil
	bitmap := ui.NewBitmap(img)
	var reduced *ui.Bitmap
	size := img.Rect.Size()
	scale := ui.Current().Scale()
	viewport := func(w, h float32) ui.Rect {
		if area {
			return ui.Rect{W: w, H: h}
		}
		return imageViewport(size, w, h, scale.Get(), zoom.manual.Get(), zoom.pan)
	}
	var start, end ui.Point
	var dragging bool
	el := ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(0))
	if area {
		end = *initialPointer
		el.Style(s.Cursor(s.CursorNone)).OnPointerMove(func(x, y float32) {
			if !dragging {
				end = ui.Point{X: x, Y: y}
				el.Repaint()
			}
		})
	} else {
		el.Style(s.Cursor(s.CursorCrosshair), s.Background(s.Palette.Background))
		bounds := el.Size()
		target := func() image.Point {
			sz := bounds.Get()
			return deviceSize(viewport(sz.Width, sz.Height), scale.Get())
		}
		ui.Watch(target, func(px, _ image.Point) {
			if px.X > 0 {
				zoom.current.Set(max(1, int(float64(px.X)*100/float64(size.X)+.5)))
			}
			el.Repaint()
		})
		preview := ui.NewAsync(target, func(ctx context.Context, px image.Point) (*ui.Bitmap, error) {
			return reducedPreview(ctx, img, px)
		})
		ui.Watch(preview.Get, func(next, _ *ui.Bitmap) {
			reduced = next
			el.Repaint()
		})
		el.OnScroll(func(e ui.ScrollEvent) bool {
			b := el.Bounds()
			r := viewport(b.W, b.H)
			if dragging || (r.W <= b.W && r.H <= b.H) {
				return false
			}
			dx, dy := e.Distance()
			if e.Mods&ui.Shift != 0 && dx == 0 {
				dx, dy = dy, 0
			}
			move := func(offset, delta, length, available float32) float32 {
				limit := max(0, (length-available)/2)
				return max(-limit, min(limit, offset-delta))
			}
			zoom.pan = ui.Point{X: move(zoom.pan.X, dx, r.W, b.W), Y: move(zoom.pan.Y, dy, r.H, b.H)}
			el.Repaint()
			return true
		})
	}
	el.Draw(func(p *ui.Painter, box ui.Rect) {
		r := viewport(box.W, box.H)
		r.X += box.X
		r.Y += box.Y
		p.Clip(box, 0, func() {
			if !area {
				p.Shadow(r, 0, 0, 3, 10, 0, s.RGBA(0, 0, 0, .12))
				p.Shadow(r, 0, 0, 1, 2, 0, s.RGBA(0, 0, 0, .11))
			}
			src := bitmap
			if reduced != nil {
				if w, h := reduced.Size(); image.Pt(w, h) == deviceSize(r, p.Scale()) {
					src = reduced
				}
			}
			p.Image(src, r, ui.FillBox)
		})
		x, y := box.X+min(start.X, end.X), box.Y+min(start.Y, end.Y)
		u, v := box.X+max(start.X, end.X), box.Y+max(start.Y, end.Y)
		if area {
			if !dragging || x == u || y == v {
				crosshair(p, box, end, true)
				return
			}
			shade := s.RGBA(0, 0, 0, .38)
			p.Fill(ui.Rect{X: box.X, Y: box.Y, W: box.W, H: y - box.Y}, shade, 0)
			p.Fill(ui.Rect{X: box.X, Y: v, W: box.W, H: box.Y + box.H - v}, shade, 0)
			p.Fill(ui.Rect{X: box.X, Y: y, W: x - box.X, H: v - y}, shade, 0)
			p.Fill(ui.Rect{X: u, Y: y, W: box.X + box.W - u, H: v - y}, shade, 0)
			crosshair(p, box, end, false)
			return
		}
		if dragging {
			c, width := s.Hex("#2694ff"), float32(2)
			if currentStroke != nil {
				if st := currentStroke(); st.width > 0 {
					v := st.color
					c = s.RGBA(v.R, v.G, v.B, float32(v.A)/255)
					width = float32(st.width) * r.W / float32(size.X)
				}
			}
			p.Clip(box, 0, func() {
				p.Clip(r, 0, func() {
					p.Border(ui.Rect{X: x - width/2, Y: y - width/2, W: u - x + width, H: v - y + width}, c, width, width/2)
				})
			})
		}
	})
	el.OnPointer(func(e ui.PointerEvent) {
		b := el.Bounds()
		r := viewport(b.W, b.H)
		if r.W <= 0 || r.H <= 0 {
			return
		}
		pt := ui.Point{X: max(r.X, min(e.X, r.X+r.W)), Y: max(r.Y, min(e.Y, r.Y+r.H))}
		switch e.Kind {
		case ui.PointerPress:
			if e.Button != 0 || pt.X != e.X || pt.Y != e.Y {
				return
			}
			start, end, dragging = pt, pt, true
		case ui.PointerCancel:
			dragging = false
		case ui.PointerRelease:
			if !dragging {
				return
			}
			end, dragging = pt, false
			el.Repaint()
			done(pixel(r, size, start.X, start.Y), pixel(r, size, pt.X, pt.Y))
			return
		default:
			if !dragging {
				return
			}
			end = pt
		}
		el.Repaint()
	})
}
