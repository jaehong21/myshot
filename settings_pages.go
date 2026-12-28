package main

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/plugins/sfsymbols"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/MyShot.png
var appIconPNG []byte

var appIcon = sync.OnceValue(func() *ui.Bitmap {
	icon, err := ui.DecodeBitmap(appIconPNG)
	if err != nil {
		panic(err)
	}
	return icon
})

const (
	settingsSidebarWidth = 166
	settingsWidth        = settingsSidebarWidth + 460
	settingsHeight       = 480
	generalPage          = "General"
	shortcutsPage        = "Shortcuts"
	screenshotsPage      = "Screenshots"
	aboutPage            = "About"
)

var (
	sidebarBackground = s.LightDark(s.Hex("#ECECEC"), s.Hex("#262628"))
	sidebarSelection  = s.LightDark(s.Hex("#DCDCDC"), s.Hex("#424245"))
	settingsSurface   = s.LightDark(s.Hex("#F7F7F7"), s.Hex("#303032"))
	settingsLine      = s.LightDark(s.Hex("#EAEAEA"), s.Hex("#414144"))
)

func settingsLayout(page *ui.Signal[string], content func(string)) {
	nav := func(name, symbol, tint string) {
		selected := func() bool { return page.Get() == name }
		ui.ButtonBase().Label(name).Style(
			s.Justify(s.Start), s.Height(36), s.Gap(10), s.PaddingX(6), s.Radius(10),
			s.When(func() bool { return !selected() }, s.Hover(s.Background(s.RGBA(128, 128, 128, .09)))),
			s.When(selected, s.Background(sidebarSelection)),
			s.FocusVisible(s.Background(sidebarSelection)),
		).OnClick(func() { page.Set(name) }).Children(func() {
			ui.Box().Style(s.Width(24), s.Height(24), s.Radius(6), s.Background(s.Hex(tint)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				sfsymbols.Symbol(symbol).Size(20).Weight(sfsymbols.Medium).Color(s.RGB(255, 255, 255))
			})
			ui.Text(name).Style(s.FontSize(13))
		})
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(s.Width(settingsSidebarWidth), s.Padding(0, 10, 10), s.Gap(4), s.Background(sidebarBackground), s.Align(s.Stretch)).Children(func() {
			ui.Box().DragWindow().Style(s.Height(48))
			nav(generalPage, "gearshape.fill", "#626266")
			nav(shortcutsPage, "command", "#626266")
			nav(screenshotsPage, "camera.fill", "#2985F8")
			ui.Spacer()
			nav(aboutPage, "info.circle.fill", "#696B70")
		})
		ui.Column().Style(s.Grow(1), s.Basis(0), s.Align(s.Stretch), s.Background(s.Palette.Background)).Children(func() {
			ui.Row().DragWindow().Style(s.Height(52), s.Align(s.Center), s.PaddingX(20)).Children(func() {
				ui.Text(page).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(s.LightDark(s.Hex("#505050"), s.Hex("#E5E5E5"))))
			})
			ui.Dynamic(func() {
				name := page.Get()
				ui.ScrollView().Style(s.Grow(1), s.Basis(0), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(21, 20, 20), s.Gap(9), s.Align(s.Stretch)).Children(func() {
						content(name)
					})
				})
			})
		})
	})
}

const projectURL = "https://github.com/jaehong21/myshot"

func aboutView(version string) {
	ctx := ui.Current()
	if version == "" {
		version = "Development build"
	} else {
		version = "Version " + version
	}
	ui.Column().Style(s.Align(s.Center), s.Gap(6), s.Padding(10, 0, 22)).Children(func() {
		ui.Image(appIcon()).Style(s.Width(96), s.Height(96))
		ui.Text("MyShot").Style(s.FontSize(23), s.FontWeight(s.Bold))
		ui.Text(version).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Text("By jaehong21").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
	ui.Text("Links").Style(s.FontSize(13), s.FontWeight(s.Bold), s.Margin(0, 10))
	ui.Column().Style(s.Radius(12), s.Background(settingsSurface), s.Align(s.Stretch), s.Overflow(s.Clip)).Children(func() {
		for i, link := range []struct{ label, icon, path string }{
			{"MyShot on GitHub", "globe", ""},
			{"Change history", "clock.arrow.circlepath", "/commits/main/"},
			{"Report an issue", "bubble.left", "/issues/new"},
		} {
			if i > 0 {
				ui.Box().Style(s.Height(1), s.Margin(0, 10), s.Background(settingsLine))
			}
			ui.ButtonBase().Label(link.label).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(46), s.PaddingX(14), s.Gap(12),
				s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)), s.FocusVisible(s.Background(s.Palette.SurfaceHover)),
			).OnClick(func() { ctx.OpenURL(projectURL + link.path) }).Children(func() {
				sfsymbols.Symbol(link.icon).Size(16)
				ui.Text(link.label).Style(s.FontSize(13))
				ui.Spacer()
				sfsymbols.Symbol("arrow.up.right").Size(12).Color(s.Palette.TextMuted)
			})
		}
	})
}
