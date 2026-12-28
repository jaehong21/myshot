package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"strconv"
	"sync"

	"github.com/disintegration/imaging"
	"github.com/fogleman/gg"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
)

type stroke struct {
	color color.NRGBA
	width int
}

type mark struct {
	kind     string
	from, to image.Point
	text     string
	stroke   stroke
}

func (m mark) rect() image.Rectangle { return image.Rectangle{Min: m.from, Max: m.to}.Canon() }

type document struct {
	original *image.RGBA
	history  []mark
	index    int
}

func (d *document) add(m mark) {
	d.history = append(d.history[:d.index], m)
	d.index++
}

var labelFont = sync.OnceValue(func() *opentype.Font {
	if b, err := os.ReadFile("/System/Library/Fonts/AppleSDGothicNeo.ttc"); err == nil {
		if c, err := opentype.ParseCollection(b); err == nil {
			if f, err := c.Font(min(5, c.NumFonts()-1)); err == nil {
				return f
			}
		}
	}
	f, _ := opentype.Parse(gobold.TTF)
	return f
})

func (d *document) bounds() image.Rectangle {
	r := d.original.Bounds()
	for _, m := range d.history[:d.index] {
		if m.kind == "Crop" {
			r = r.Intersect(m.rect())
		}
	}
	return r
}

// Render once per committed edit. Preview, PNG and clipboard share these pixels.
func (d *document) render() *image.RGBA {
	b := d.bounds()
	dst := image.NewRGBA(image.Rectangle{Max: b.Size()})
	draw.Draw(dst, dst.Bounds(), d.original, b.Min, draw.Src)
	marks := d.history[:d.index]
	var spots []image.Rectangle
	for _, m := range marks {
		r := m.rect().Sub(b.Min).Intersect(dst.Bounds())
		switch m.kind {
		case "Mask":
			draw.Draw(dst, r, image.Black, image.Point{}, draw.Src)
		case "Spot":
			spots = append(spots, r)
		}
	}
	for _, m := range marks {
		r := m.rect().Sub(b.Min).Intersect(dst.Bounds())
		if m.kind == "Blur" && !r.Empty() {
			blur := imaging.Blur(dst.SubImage(r), 10)
			draw.Draw(dst, r, blur, image.Point{}, draw.Src)
		}
	}
	if len(spots) > 0 {
		mask := image.NewAlpha(dst.Bounds())
		const spotlightDim = 55 // ~22% black, applied once across all spotlights.
		draw.Draw(mask, dst.Bounds(), image.NewUniform(color.Alpha{A: spotlightDim}), image.Point{}, draw.Src)
		for _, r := range spots {
			draw.Draw(mask, r, image.Transparent, image.Point{}, draw.Src)
		}
		draw.DrawMask(dst, dst.Bounds(), image.Black, image.Point{}, mask, image.Point{}, draw.Over)
	}
	g := gg.NewContextForRGBA(dst)
	scale := max(1., min(2., float64(d.original.Rect.Dx())/1300))
	face, err := opentype.NewFace(labelFont(), &opentype.FaceOptions{Size: 22 * scale, DPI: 72, Hinting: font.HintingFull})
	if err == nil {
		defer func() { _ = face.Close() }()
		g.SetFontFace(face)
	}
	counter := 0
	for _, m := range marks {
		a, z := m.from.Sub(b.Min), m.to.Sub(b.Min)
		x, y, u, v := float64(a.X), float64(a.Y), float64(z.X), float64(z.Y)
		g.SetHexColor("#FF402D")
		g.SetLineWidth(3.5 * scale)
		switch m.kind {
		case "Rectangle":
			g.SetColor(m.stroke.color)
			g.SetLineWidth(float64(m.stroke.width))
			g.DrawRectangle(x, y, u-x, v-y)
			g.Stroke()
		case "Arrow":
			angle := math.Atan2(v-y, u-x)
			g.DrawLine(x, y, u, v)
			g.Stroke()
			for _, off := range []float64{-.48, .48} {
				g.DrawLine(u, v, u-16*scale*math.Cos(angle+off), v-16*scale*math.Sin(angle+off))
				g.Stroke()
			}
		case "Number":
			counter++
			g.DrawCircle(x, y, 18*scale)
			g.Fill()
			g.SetRGB(1, 1, 1)
			g.DrawStringAnchored(strconv.Itoa(counter), x, y, 0.5, 0.4)
		case "Text":
			w, h := g.MeasureString(m.text)
			g.DrawRoundedRectangle(x, y, w+16*scale, h+12*scale, 5*scale)
			g.Fill()
			g.SetRGB(1, 1, 1)
			g.DrawString(m.text, x+8*scale, y+h+3*scale)
		}
	}
	// Blur and labels must never weaken the opaque redaction.
	for _, m := range marks {
		if m.kind == "Mask" {
			draw.Draw(dst, m.rect().Sub(b.Min), image.Black, image.Point{}, draw.Src)
		}
	}
	return dst
}

func dimensions(img *image.RGBA) string {
	return fmt.Sprintf("%d × %d px", img.Rect.Dx(), img.Rect.Dy())
}
