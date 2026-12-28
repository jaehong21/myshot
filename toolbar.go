package main

import (
	_ "embed"
	"fmt"
	"image"

	"github.com/egoist/mygo/plugins/sfsymbols"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/MenuBar.svg
var irisSVG []byte

var iris = ui.MustParseSVG(irisSVG)

var toolSymbols = map[string]string{
	"Box": "rectangle", "Arrow": "arrow.up.right",
	"Blur": "drop", "Mask": "rectangle.fill",
	"Spot": "scope", "Number": "1.circle",
	"Text": "textformat", "Crop": "crop",
}

func toolbarButton(name, hint, symbol string, selected bool, disabled func() bool) ui.Element {
	base := s.Of(s.Width(32), s.Height(32), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(s.Palette.Surface)), s.Pressed(s.Background(s.Palette.Border)),
		s.FocusVisible(s.BorderWidth(1), s.BorderColor(s.Palette.Accent)), s.Disabled(s.Opacity(.35)))
	ink := s.Palette.Text
	if selected {
		ink = s.RGB(255, 255, 255)
		base = s.Of(base, s.Background(s.Hex("#007AFF")), s.Hover(s.Background(s.Hex("#0073F0"))), s.Pressed(s.Background(s.Hex("#0064D2"))))
	}
	btn := ui.ButtonBase().Label(name).Tooltip(hint).Style(base).Disabled(disabled)
	btn.Children(func() {
		if symbol == "" {
			ui.Icon(iris).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Text))
		} else {
			sfsymbols.Symbol(symbol).Size(18).Weight(sfsymbols.Medium).Color(ink)
		}
	})
	return btn
}

func barRule() {
	ui.Box().Style(s.Width(1), s.Height(20), s.Margin(0, 8), s.Background(s.Palette.Border))
}

func readout(value func() string, caption string, width float32) {
	ui.Column().Style(s.Width(width), s.Align(s.Center), s.Gap(2)).Children(func() {
		ui.Text(value).Style(s.FontSize(12), s.FontWeight(s.Medium), s.MaxLines(1))
		ui.Text(caption).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
}

func (k copyKeys) bind(text bool, export func(bool, bool)) {
	bind := func(key ui.KeyShortcut, hide bool) {
		if key.IsZero() || (text && key.Mods == ui.Cmd && key.Key == ui.KeyC) {
			return
		}
		ui.Shortcut(key.Mods, key.Key, func() { export(false, hide) })
	}
	bind(k.copy, false)
	bind(k.hide, true)
}

func (k copyKeys) hint() string {
	hint := "Copy PNG"
	if !k.copy.IsZero() {
		hint += "   " + k.copy.String()
	}
	if !k.hide.IsZero() {
		hint += "\nCopy and hide   " + k.hide.String()
	}
	return hint
}

type editorBar struct {
	keys                              *ui.Signal[copyKeys]
	preview                           *ui.Signal[*image.RGBA]
	busy, recording, undo, redo       *ui.Signal[bool]
	tool                              *ui.Signal[string]
	zoom                              *canvasZoom
	area, window, full, windows, stop func()
	edit                              func(int)
	export                            func(bool, bool)
}

func (b editorBar) view() {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Style(s.Align(s.Center), s.Height(52), s.Gap(2), s.Dynamic(func() s.Attr {
		t := bar.Get()
		return s.Padding(0, 16+t.Right, 0, max(16, t.Left+16))
	})).Children(func() {
		toolbarButton("New capture", "New capture", "", false, b.busy.Get).Menu(func(m *ui.Menu) {
			m.Item("Capture area").OnClick(b.area)
			m.Item("Capture window").OnClick(b.window)
			m.Item("Full screen").OnClick(b.full)
			m.Item("Window list / GIF…").OnClick(b.windows)
		})
		ui.Show(func() bool { return b.preview.Get() == nil }, func() {
			ui.Text("MyShot").Style(s.FontSize(14), s.FontWeight(s.Medium), s.Margin(0, 8))
			ui.Spacer()
		})
		ui.Show(func() bool { return b.preview.Get() != nil }, func() {
			barRule()
			toolbarButton("Undo", "Undo   ⌘Z", "arrow.uturn.backward", false, func() bool { return b.busy.Get() || !b.undo.Get() }).OnClick(func() { b.edit(-1) })
			toolbarButton("Redo", "Redo   ⇧⌘Z", "arrow.uturn.forward", false, func() bool { return b.busy.Get() || !b.redo.Get() }).OnClick(func() { b.edit(1) })
			barRule()
			ui.Row().Style(s.Align(s.Center), s.Background(s.Palette.Surface), s.Radius(11), s.Padding(2), s.Gap(1)).Children(func() {
				for _, t := range tools {
					switch t.name {
					case "Blur", "Spot", "Crop":
						ui.Box().Style(s.Width(1), s.Height(16), s.Margin(0, 3), s.Background(s.Palette.Border))
					}
					ui.Dynamic(func() {
						toolbarButton(t.name, t.name+"   "+t.key+"\n"+t.hint, toolSymbols[t.name], b.tool.Get() == t.name, b.busy.Get).OnClick(func() { b.tool.Set(t.name) })
					})
				}
			})
			ui.Spacer()
			readout(func() string {
				img := b.preview.Get()
				if img == nil {
					return ""
				}
				return dimensions(img)
			}, "Image size", 104)
			barRule()
			ui.ButtonBase().Label("Zoom").Tooltip("Zoom options").Menu(func(m *ui.Menu) {
				m.Item("Zoom In   ⌘+").OnClick(func() { b.zoom.step(true) })
				m.Item("Zoom Out   ⌘−").OnClick(func() { b.zoom.step(false) })
				m.Separator()
				m.Item("Actual Pixels   ⌘0").OnClick(func() { b.zoom.set(100) })
				m.Item("Fit to Window   ⌘9").OnClick(func() { b.zoom.set(0) })
			}).Children(func() {
				readout(func() string { return fmt.Sprintf("%d%%", b.zoom.current.Get()) }, "Zoom", 44)
			})
			barRule()
			toolbarButton("Save…", "Save PNG   ⌘S", "square.and.arrow.down", false, b.busy.Get).OnClick(func() { b.export(true, false) })
			ui.PrimaryButton("Copy").Label("Copy PNG").Tooltip(func() string { return b.keys.Get().hint() }).Style(s.Margin(0, 0, 0, 6), s.Radius(15), s.PaddingX(15)).Disabled(b.busy).OnClick(func() { b.export(false, false) })
		})
		ui.Show(b.recording.Get, func() { ui.PrimaryButton("Stop GIF").OnClick(b.stop) })
	})
	ui.Divider()
}
