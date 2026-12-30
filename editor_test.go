package main

import (
	"image"
	"image/color"
	"image/draw"
	"strings"
	"testing"
	"time"

	"github.com/disintegration/imaging"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func sample() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 1080, 560))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	return img
}

func TestEditor(t *testing.T) {
	start(false, nil, func(view func(), load func(*image.RGBA)) {
		tt := ui.NewTester(view, 980, 640)
		defer tt.Close()
		if _, ok := tt.Find("Try the editor"); ok {
			t.Fatal("unexpected start screen")
		}
		load(sample())
		tt.Frame()
		tt.Key(0, ui.KeyK)
		tt.Drag(ui.Point{X: 400, Y: 360}, ui.Point{X: 200, Y: 240})
		tt.Frame()
		text := func() string { return strings.Join(tt.Texts(), " ") }
		if !strings.Contains(text(), "px") || strings.Contains(text(), "1080 × 560") {
			t.Fatal(text())
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		tt.Frame()
		if !strings.Contains(text(), "1080 × 560") {
			t.Fatal(text())
		}
		tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
		tt.Frame()
		if strings.Contains(text(), "1080 × 560") {
			t.Fatal("redo did not restore crop")
		}
		tt.Key(0, ui.KeyT)
		tt.Frame()
		if _, ok := tt.Find("Annotation text"); !ok {
			t.Fatal(text())
		}
	})
}

func TestViewport(t *testing.T) {
	for _, tc := range []struct {
		scale   float32
		percent int
		want    ui.Rect
	}{
		{1, 0, ui.Rect{X: 144, Y: 91, W: 572, H: 394}},
		{2, 0, ui.Rect{X: 287, Y: 189.5, W: 286, H: 197}},
		{1, 200, ui.Rect{X: -142, Y: -106, W: 1144, H: 788}},
	} {
		size := image.Pt(572, 394)
		got := imageViewport(size, 860, 576, tc.scale, tc.percent, ui.Point{})
		if got != tc.want || pixel(got, size, 430, 288) != image.Pt(286, 197) {
			t.Fatal(got)
		}
	}
}

func TestToolbarIconEdges(t *testing.T) {
	for _, scale := range []int{1, 2} {
		tt := ui.NewTester(func() {
			ui.Box().Style(s.Background(s.Hex("#ffffff"))).Children(func() {
				ui.Icon(toolIcons["Rectangle"]).Style(s.Width(toolIconSize), s.Height(toolIconSize), s.TextColor(s.Hex("#000000")))
			})
		}, toolIconSize, toolIconSize)
		defer tt.Close()
		tt.SetScale(float32(scale))
		tt.Frame()
		img := tt.Image()
		// Only the inner edge of a 1.5pt stroke has partial coverage at 1x.
		want := []uint8{255, 0, 128, 255}
		if scale == 2 {
			want = []uint8{255, 255, 0, 0, 0, 255}
		}
		for offset, shade := range want {
			for _, x := range []int{offset, img.Rect.Dx() - 1 - offset} {
				v := img.RGBAAt(x, img.Rect.Dy()/2).R
				if diff := int(v) - int(shade); diff < -2 || diff > 2 {
					t.Fatalf("%dx: x=%d: got %d, want %d", scale, x, v, shade)
				}
			}
		}
	}
}

func TestCompactToolbar(t *testing.T) {
	start(false, nil, func(view func(), load func(*image.RGBA)) {
		// The headless window has no traffic lights; reserve their width.
		const width = 860 - 70
		tt := ui.NewTester(view, width, 400)
		defer tt.Close()
		load(sample())
		tt.Frame()
		var right float32
		for _, name := range []string{"New capture", "Undo", "Redo", "Image size"} {
			if _, ok := tt.Find(name); ok {
				t.Fatalf("unexpected header item: %s", name)
			}
		}
		for _, name := range []string{"Rectangle", "Arrow", "Blur", "Mask", "Spot", "Number", "Text", "Crop", "Rectangle color", "Rectangle thickness", "Zoom", "Save…", "Copy PNG"} {
			r, ok := tt.Find(name)
			if !ok || r.X < right || r.X+r.W > width || r.Y != 10 || r.H != 32 || r.W < 32 {
				t.Fatalf("%s: %+v after %v", name, r, right)
			}
			right = r.X + r.W
		}
		save, _ := tt.Find("Save…")
		copyButton, _ := tt.Find("Copy PNG")
		if save.W != 64 || copyButton.W != save.W || copyButton.X-save.X-save.W != 6 {
			t.Fatalf("export buttons: %+v %+v", save, copyButton)
		}
	})
}

func TestRectangleShortcutAndControls(t *testing.T) {
	start(false, nil, func(view func(), load func(*image.RGBA)) {
		tt := ui.NewTester(view, 980, 640)
		defer tt.Close()
		load(sample())
		tt.Frame()
		for _, key := range []ui.Key{ui.KeyA, ui.KeyB, ui.KeyX, ui.KeyS, ui.KeyC, ui.KeyK, ui.KeyT} {
			tt.Key(0, key)
			tt.Frame()
			if _, ok := tt.Find("Rectangle color"); ok {
				t.Fatalf("key %v did not switch tools", key)
			}
			tt.Key(0, ui.KeyR)
			tt.Frame()
			if _, ok := tt.Find("Rectangle color"); !ok {
				t.Fatalf("R did not restore rectangle after %v", key)
			}
		}
		if err := tt.Click("Rectangle thickness"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("12 px"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if _, ok := tt.Find("12 px"); ok {
			t.Fatal("thickness popover stayed open")
		}
		for _, name := range []string{"Rectangle color", "Blue", "Rectangle color", "Custom color"} {
			if err := tt.Click(name); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
		}
	})
}

func TestRectanglePreviewAndHistory(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 200, 120))
	draw.Draw(src, src.Bounds(), image.White, image.Point{}, draw.Src)
	controls := rectangleControls{ui.NewSignal(s.RGB(10, 200, 30)), ui.NewSignal(8)}
	zoom := newCanvasZoom()
	doc := document{original: src}
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			canvas(src, nil, zoom, controls.stroke, func(a, b image.Point) {
				doc.add(mark{kind: "Rectangle", from: a, to: b, stroke: controls.stroke()})
			})
		})
	}, 240, 160)
	defer tt.Close()
	tt.PressButton(ui.Point{X: 180, Y: 120}, 0, 1)
	tt.MoveTo(ui.Point{X: 60, Y: 50})
	check := func(img *image.RGBA, x, y int) {
		t.Helper()
		for _, offset := range []int{-5, -3, 0, 3, 5} {
			want := color.RGBA{10, 200, 30, 255}
			if offset == -5 || offset == 5 {
				want = color.RGBA{255, 255, 255, 255}
			}
			if got := img.RGBAAt(x, y+offset); got != want {
				t.Fatalf("offset %d: got %v want %v", offset, got, want)
			}
		}
	}
	check(tt.Image(), 100, 50)
	tt.ReleaseButton(ui.Point{X: 60, Y: 50}, 0)
	controls.color.Set(s.RGB(255, 0, 0))
	controls.width.Set(2)
	check(doc.render(), 80, 30)
}

func TestReducedPreview(t *testing.T) {
	// High-contrast strokes expose filtering and half-pixel placement errors.
	src := image.NewRGBA(image.Rect(0, 0, 200, 100))
	draw.Draw(src, src.Bounds(), image.White, image.Point{}, draw.Src)
	for x := 0; x < 200; x += 5 {
		draw.Draw(src, image.Rect(x, 0, x+1, 100), image.Black, image.Point{}, draw.Src)
	}
	zoom := newCanvasZoom()
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			canvas(src, nil, zoom, nil, func(image.Point, image.Point) {})
		})
	}, 196, 118)
	defer tt.Close()
	want := imaging.Resize(src, 156, 78, imaging.Lanczos)
	deadline := time.Now().Add(2 * time.Second)
	for {
		tt.Frame()
		got := tt.Image()
		matches := true
		for x := 0; x < 156; x++ {
			if got.RGBAAt(20+x, 59).R != want.NRGBAAt(x, 39).R {
				matches = false
				break
			}
		}
		if matches {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("78% preview did not resolve to Lanczos pixels")
		}
		time.Sleep(5 * time.Millisecond)
	}
	zoom.set(100)
	tt.Frame()
	got := tt.Image()
	for x := 0; x < 196; x++ {
		if got.RGBAAt(x, 59) != src.RGBAAt(x+2, 50) {
			t.Fatal("stale preview at 100%", x)
		}
	}
}

func TestZoom(t *testing.T) {
	start(false, nil, func(view func(), load func(*image.RGBA)) {
		tt := ui.NewTester(view, 980, 640)
		defer tt.Close()
		load(sample())
		tt.Frame()
		for _, tc := range []struct {
			mods ui.Modifiers
			key  ui.Key
			want string
		}{
			{ui.Cmd, ui.Key0, "100%"}, {ui.Cmd | ui.Shift, ui.KeyEqual, "125%"},
			{ui.Cmd, ui.KeyMinus, "100%"}, {ui.Cmd, ui.Key9, "87%"},
		} {
			tt.Key(tc.mods, tc.key)
			tt.Frame()
			if !strings.Contains(strings.Join(tt.Texts(), " "), tc.want) {
				t.Fatal(tc.want, tt.Texts())
			}
		}
	})
}

func TestArea(t *testing.T) {
	var r image.Rectangle
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			canvas(image.NewRGBA(image.Rect(0, 0, 1600, 900)), &ui.Point{}, nil, nil, func(a, b image.Point) { r = image.Rectangle{Min: a, Max: b}.Canon() })
		})
	}, 800, 450)
	tt.Drag(ui.Point{X: 450, Y: 300}, ui.Point{X: 50, Y: 50})
	if r != image.Rect(100, 100, 900, 600) {
		t.Fatal(r)
	}
	tt.Drag(ui.Point{X: 1, Y: 1}, ui.Point{X: 799, Y: 449})
	if r != image.Rect(2, 2, 1598, 898) {
		t.Fatal(r)
	}
}

func TestAreaGuidesAndDimming(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 240, 160))
	draw.Draw(src, src.Bounds(), image.White, image.Point{}, draw.Src)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			canvas(src, &ui.Point{X: 20, Y: 30}, nil, nil, func(image.Point, image.Point) {})
		})
	}, 240, 160)
	if tt.Image().RGBAAt(20, 30).R != 0 {
		t.Fatal("missing initial crosshair")
	}
	tt.MoveTo(ui.Point{X: 80, Y: 60})
	before := tt.Image()
	if before.RGBAAt(20, 30).R != 255 || before.RGBAAt(90, 60).R != 0 || before.RGBAAt(91, 60).R == 0 ||
		before.RGBAAt(12, 60).R >= before.RGBAAt(16, 60).R ||
		before.RGBAAt(80, 12).R >= before.RGBAAt(80, 16).R {
		t.Fatal("expected clear background, long crosshair and dashed guides")
	}
	tt.PressButton(ui.Point{X: 80, Y: 60}, 0, 1)
	if tt.Image().RGBAAt(20, 30).R != 255 {
		t.Fatal("dimmed before dragging")
	}
	tt.MoveTo(ui.Point{X: 200, Y: 130})
	after := tt.Image()
	for _, pt := range []image.Point{{20, 30}, {210, 80}, {100, 140}, {79, 90}, {80, 90}, {120, 60}, {120, 90}} {
		c := after.RGBAAt(pt.X, pt.Y)
		inside := pt.In(image.Rect(80, 60, 200, 130))
		if c.R != c.B || c.G != c.B || (c.R == 255) != inside {
			t.Fatalf("unexpected border or dimming at %v: %v", pt, c)
		}
	}
}

func TestSpotlightBrightness(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 80, 40))
	draw.Draw(src, src.Bounds(), image.NewUniform(color.RGBA{250, 250, 250, 255}), image.Point{}, draw.Src)
	d := document{original: src}
	d.add(mark{kind: "Spot", from: image.Pt(10, 10), to: image.Pt(40, 30)})
	d.add(mark{kind: "Spot", from: image.Pt(60, 30), to: image.Pt(30, 10)})
	img := d.render()
	for _, x := range []int{15, 35, 55} {
		if img.RGBAAt(x, 20) != src.RGBAAt(x, 20) {
			t.Fatalf("spotlight changed original at x=%d", x)
		}
	}
	if got := img.RGBAAt(5, 20); got != (color.RGBA{196, 196, 196, 255}) {
		t.Fatalf("unexpected spotlight background: %v", got)
	}
}

func TestRedactionAndCrop(t *testing.T) {
	d := document{original: sample()}
	d.add(mark{kind: "Mask", from: image.Pt(200, 200), to: image.Pt(400, 400)})
	d.add(mark{kind: "Blur", from: image.Pt(150, 150), to: image.Pt(450, 450)})
	d.add(mark{kind: "Text", from: image.Pt(200, 200), text: "테스트"})
	d.add(mark{kind: "Crop", from: image.Pt(175, 175), to: image.Pt(500, 500)})
	img := d.render()
	if img.Rect.Size() != image.Pt(325, 325) {
		t.Fatal(img.Rect)
	}
	for y := 25; y < 225; y++ {
		for x := 25; x < 225; x++ {
			if img.RGBAAt(x, y) != (color.RGBA{A: 255}) {
				t.Fatalf("mask leaked at %d,%d", x, y)
			}
		}
	}
	d.index = 0
	d.add(mark{kind: "Spot", from: image.Pt(100, 100), to: image.Pt(500, 500)})
	if len(d.history) != 1 || d.render().RGBAAt(210, 210) != d.original.RGBAAt(210, 210) {
		t.Fatal("undo branch or spotlight")
	}
}
