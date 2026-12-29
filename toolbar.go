package main

import (
	_ "embed"
	"fmt"
	"image"
	"image/color"

	"github.com/egoist/mygo/plugins/sfsymbols"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/Blur.svg
var blurSVG []byte

//go:embed assets/Spotlight.svg
var spotlightSVG []byte

var toolIcons = map[string]*ui.SVG{
	"Blur": ui.MustParseSVG(blurSVG),
	"Spot": ui.MustParseSVG(spotlightSVG),
}

var toolSymbols = map[string]string{
	"Rectangle": "rectangle", "Arrow": "arrow.up.right",
	"Mask": "rectangle.fill", "Number": "1.circle",
	"Text": "textformat", "Crop": "crop",
}

func toolbarButton(name, hint string, selected bool, disabled func() bool) ui.Element {
	base := s.Of(s.Width(32), s.Height(32), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(s.Palette.Surface)), s.Pressed(s.Background(s.Palette.Border)),
		s.FocusVisible(s.BorderWidth(1), s.BorderColor(s.Palette.Accent)), s.Disabled(s.Opacity(.35)))
	ink := s.Palette.Text
	if selected {
		ink = s.LightDark(s.Hex("#0066DA"), s.Hex("#85BEFF"))
		base = s.Of(base, s.Background(s.LightDark(s.Hex("#E0EDFF"), s.Hex("#203D60"))),
			s.Hover(s.Background(s.RGBA(0, 122, 255, .2))), s.Pressed(s.Background(s.RGBA(0, 122, 255, .3))))
	}
	btn := ui.ButtonBase().Label(name).Tooltip(hint).Style(base).Disabled(disabled)
	btn.Children(func() {
		if icon := toolIcons[name]; icon != nil {
			ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(ink))
			return
		}
		size := float32(18)
		if name == "Arrow" {
			size = 16
		}
		sfsymbols.Symbol(toolSymbols[name]).Size(size).Weight(sfsymbols.Medium).Color(ink)
	})
	return btn
}

func barRule() {
	ui.Box().Style(s.Width(1), s.Height(18), s.Margin(0, 6), s.Background(s.Palette.Border))
}

func (k editorKeys) bind(text bool, export func(bool, bool), edit func(int)) {
	bind := func(key ui.KeyShortcut, run func()) {
		if key.IsZero() || (text && key.Mods == ui.Cmd && key.Key == ui.KeyC) {
			return
		}
		ui.Shortcut(key.Mods, key.Key, run)
	}
	bind(k.copy, func() { export(false, false) })
	bind(k.hide, func() { export(false, true) })
	bind(k.undo, func() { edit(-1) })
	bind(k.redo, func() { edit(1) })
}

func (k editorKeys) hint() string {
	hint := "Copy PNG"
	if !k.copy.IsZero() {
		hint += "   " + k.copy.String()
	}
	if !k.hide.IsZero() {
		hint += "\nCopy and hide   " + k.hide.String()
	}
	return hint
}

type rectangleControls struct {
	color *ui.Signal[s.Color]
	width *ui.Signal[int]
}

func (c rectangleControls) stroke() stroke {
	v := c.color.Peek()
	return stroke{color.NRGBA{R: v.R, G: v.G, B: v.B, A: v.A}, c.width.Peek()}
}

func styleMenu(name string, icon func(), content func(closeMenu func())) {
	open := ui.NewSignal(false)
	button := ui.ButtonBase().Label(name).Tooltip(name).Style(
		s.Width(44), s.Height(32), s.Radius(8),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
		s.Hover(s.Background(s.Palette.Surface)), s.FocusVisible(s.BorderWidth(1), s.BorderColor(s.Palette.Accent)),
		s.When(open, s.Background(s.Palette.Border)),
	).OnClick(func() { open.Set(!open.Peek()) })
	button.Children(func() {
		icon()
		sfsymbols.Symbol("chevron.down").Size(9).Weight(sfsymbols.Medium).Color(s.Palette.TextMuted)
	})
	ui.Popover(button, open, func(panel ui.Element) {
		panel.Style(s.Radius(14), s.Padding(6), s.Gap(2))
		content(func() { open.Set(false) })
	}, ui.Placement{Align: s.Center, Offset: 10})
}

func (c rectangleControls) view() {
	barRule()
	ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
		styleMenu("Rectangle color", func() {
			ui.Box().Style(s.Width(16), s.Height(16), s.Radius(8), s.BorderWidth(1),
				s.BorderColor(s.RGBA(0, 0, 0, .14)), s.Background(c.color))
		}, c.palette)
		styleMenu("Rectangle thickness", func() {
			ui.Dynamic(func() {
				w := 1 + float32(c.width.Get())*.28
				ui.Box().Style(s.Width(16), s.Height(w), s.Radius(w/2), s.Rotate(-45), s.Background(s.Palette.Text))
			})
		}, c.thickness)
	})
}

func (c rectangleControls) palette(closeMenu func()) {
	custom := ui.NewSignal(false)
	ui.Dynamic(func() {
		if custom.Get() {
			ui.ColorPicker(c.color).Style(s.Margin(6))
			return
		}
		for _, row := range [][]struct{ name, hex string }{
			{{"Red", "#FF402D"}, {"Orange", "#FF9500"}, {"Yellow", "#FFCC00"}, {"Green", "#34C759"}, {"Teal", "#30B0C7"}},
			{{"Blue", "#007AFF"}, {"Purple", "#AF52DE"}, {"Pink", "#FF2D55"}, {"Black", "#000000"}, {"White", "#FFFFFF"}},
		} {
			ui.Row().Style(s.Gap(2)).Children(func() {
				for _, swatch := range row {
					ink := s.Hex(swatch.hex)
					ui.ButtonBase().Label(swatch.name).Tooltip(swatch.name).Style(
						s.Width(32), s.Height(32), s.Radius(16), s.Align(s.Center), s.Justify(s.Center),
						s.Hover(s.Background(s.Palette.Border)), s.FocusVisible(s.Background(s.Palette.Border)),
						s.When(func() bool { return c.color.Get() == ink }, s.BorderWidth(2), s.BorderColor(s.Palette.Accent)),
					).OnClick(func() { c.color.Set(ink); closeMenu() }).Children(func() {
						ui.Box().Style(s.Width(22), s.Height(22), s.Radius(11), s.Background(ink),
							s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, .15)))
					})
				}
			})
		}
		ui.Divider()
		ui.ButtonBase().Label("Custom color").Style(s.Height(30), s.Radius(8), s.Direction(s.Horizontal),
			s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Hover(s.Background(s.Palette.SurfaceHover)),
		).OnClick(func() { custom.Set(true) }).Children(func() {
			sfsymbols.Symbol("eyedropper").Size(13)
			ui.Text("Custom color…").Style(s.FontSize(12))
		})
	})
}

func (c rectangleControls) thickness(closeMenu func()) {
	for _, px := range []int{1, 2, 3, 4, 6, 8, 10, 12, 16, 24} {
		label := fmt.Sprintf("%d px", px)
		selected := c.width.Peek() == px
		ui.ButtonBase().Label(label).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
			s.Height(28), s.PaddingX(8), s.Radius(7), s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.FocusVisible(s.Background(s.Palette.Border)),
		).OnClick(func() { c.width.Set(px); closeMenu() }).Children(func() {
			ui.Box().Style(s.Width(14), s.Align(s.Center)).Children(func() {
				if selected {
					sfsymbols.Symbol("checkmark").Size(12).Weight(sfsymbols.Medium).Color(s.Palette.Accent)
				}
			})
			ui.Box().Style(s.Width(64), s.Height(float32(px)), s.Radius(float32(px)/2), s.Background(s.Palette.Text))
			ui.Text(label).Style(s.Width(36), s.FontSize(12))
		})
	}
}

type editorBar struct {
	rect            rectangleControls
	keys            *ui.Signal[editorKeys]
	preview         *ui.Signal[*image.RGBA]
	busy, recording *ui.Signal[bool]
	tool            *ui.Signal[string]
	zoom            *canvasZoom
	stop            func()
	export          func(bool, bool)
}

func (b editorBar) view() {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Style(s.Align(s.Center), s.Height(52), s.Gap(2), s.Dynamic(func() s.Attr {
		t := bar.Get()
		return s.Padding(0, 16+t.Right, 0, max(16, t.Left+16))
	})).Children(func() {
		ui.Show(func() bool { return b.preview.Get() == nil }, func() {
			ui.Text("MyShot").Style(s.FontSize(14), s.FontWeight(s.Medium), s.Margin(0, 8))
			ui.Spacer()
		})
		ui.Show(func() bool { return b.preview.Get() != nil }, func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				for _, t := range tools {
					ui.Dynamic(func() {
						toolbarButton(t.name, t.name+"   "+t.key+"\n"+t.hint, b.tool.Get() == t.name, b.busy.Get).OnClick(func() { b.tool.Set(t.name) })
					})
				}
			})
			ui.Show(func() bool { return b.tool.Get() == "Rectangle" }, b.rect.view)
			ui.Spacer()
			ui.Text(func() string {
				img := b.preview.Get()
				if img == nil {
					return ""
				}
				return dimensions(img)
			}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
			barRule()
			ui.ButtonBase().Label("Zoom").Tooltip("Zoom options").Style(
				s.Height(32), s.PaddingX(6), s.Radius(8), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
				s.Hover(s.Background(s.Palette.Surface)), s.FocusVisible(s.BorderWidth(1), s.BorderColor(s.Palette.Accent)),
			).Menu(func(m *ui.Menu) {
				m.Item("Zoom In   ⌘+").OnClick(func() { b.zoom.step(true) })
				m.Item("Zoom Out   ⌘−").OnClick(func() { b.zoom.step(false) })
				m.Separator()
				m.Item("Actual Pixels   ⌘0").OnClick(func() { b.zoom.set(100) })
				m.Item("Fit to Window   ⌘9").OnClick(func() { b.zoom.set(0) })
			}).Children(func() {
				ui.Text(func() string { return fmt.Sprintf("%d%%", b.zoom.current.Get()) }).Style(s.FontSize(12), s.FontWeight(s.Medium))
				sfsymbols.Symbol("chevron.down").Size(9).Weight(sfsymbols.Medium).Color(s.Palette.TextMuted)
			})
			ui.Row().Style(s.MarginLeft(8), s.Gap(6)).Children(func() {
				action := s.Of(s.Width(64), s.Height(32), s.Radius(8), s.Padding(0), s.BorderWidth(0), s.FontSize(13))
				ui.Button("Save…").Tooltip("Save PNG   ⌘S").Style(action, s.Background(s.Palette.Surface),
					s.Hover(s.Background(s.Palette.SurfaceHover))).Disabled(b.busy).OnClick(func() { b.export(true, false) })
				ui.PrimaryButton("Copy").Label("Copy PNG").Tooltip(func() string { return b.keys.Get().hint() }).
					Style(action, s.Background(s.Hex("#076FEE")), s.Hover(s.Background(s.Hex("#0064D2")))).
					Disabled(b.busy).OnClick(func() { b.export(false, false) })
			})
		})
		ui.Show(b.recording.Get, func() { ui.PrimaryButton("Stop GIF").OnClick(b.stop) })
	})
	ui.Divider()
}
