package main

import (
	"image"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSaveFolder(t *testing.T) {
	t.Setenv("HOME", "/Users/example")
	if got := saveFolder(defaults().Folder); got != "/Users/example/Downloads" {
		t.Fatalf("default save folder: %q", got)
	}
	if got := saveFolder("/tmp/My Shots"); got != "/tmp/My Shots" {
		t.Fatalf("custom save folder: %q", got)
	}
}

func TestPreferences(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	got, err := readSettings()
	if err != nil || got != defaults() || got.CopyOriginal || !got.HideFromDock {
		t.Fatalf("defaults: %+v %v", got, err)
	}
	key, err := ui.ParseKeyShortcut(got.Area)
	if err != nil || key.Key != ui.Key4 || key.Mods != ui.Alt|ui.Shift {
		t.Fatalf("area shortcut: %v %v", key, err)
	}
	p := preferences{Window: "Alt+Shift+5", Full: "Super+Shift+1", Folder: "/tmp/My Shots", ShowCursor: true}
	if err := p.save(); err != nil {
		t.Fatal(err)
	}
	if saved, err := readSettings(); err != nil || saved != p {
		t.Fatalf("settings after restart: %+v %v", saved, err)
	}
	path, _ := settingsPath()
	if err := os.WriteFile(path, []byte(`{"Full":"Alt+Shift+1"}`), 0600); err != nil {
		t.Fatal(err)
	}
	legacy, err := readSettings()
	if err != nil || !legacy.HideFromDock || legacy.Full != "Alt+Shift+1" || legacy.editorKeys() != defaults().editorKeys() {
		t.Fatal(legacy, err)
	}
}

func TestSettingsPages(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := &settings{p: defaults(), page: ui.NewSignal(generalPage), needsAccess: ui.NewSignal(false), guideOpened: ui.NewSignal(false), message: ui.NewSignal("")}
	c.p.Folder = "/Users/example/Documents/Projects/MyShot/Long folder name/Screenshots"
	tt := ui.NewTester(func() { c.view(false, "0.1.0") }, settingsWidth, settingsHeight)
	defer tt.Close()
	r, ok := tt.Find("Hide from Dock")
	if !ok {
		t.Fatal("missing Dock preference")
	}
	tt.ClickAt(ui.Point{X: settingsWidth - 36, Y: r.Y + r.H/2})
	tt.Frame()
	if saved, err := readSettings(); err != nil || saved.HideFromDock || c.p.HideFromDock {
		t.Fatalf("Dock preference not saved: %+v %v", saved, err)
	}
	if r, ok := tt.Find(generalPage); !ok || r.Y != 52 || r.W != settingsSidebarWidth-20 {
		t.Fatalf("expected General directly below title bar: %+v", r)
	}
	for _, tc := range []struct{ page, item string }{
		{shortcutsPage, "Capture window"}, {screenshotsPage, "Choose…"},
		{aboutPage, "Report an issue"}, {generalPage, "Appearance"},
	} {
		if err := tt.Click(tc.page); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if r, ok := tt.Find(tc.item); !ok || r.X < settingsSidebarWidth || r.X+r.W > settingsWidth-20 || r.Y < 52 || r.Y+r.H > settingsHeight {
			t.Fatalf("%s: %s at %+v, %v", tc.page, tc.item, r, tt.Texts())
		}
		if tc.page == shortcutsPage {
			for _, name := range []string{"Undo", "Redo"} {
				if _, ok := tt.Find(name); !ok {
					t.Fatalf("missing shortcut recorder: %s", name)
				}
			}
		}
		if tc.page == aboutPage {
			if err := tt.Click(tc.item); err != nil {
				t.Fatal(err)
			}
			if got := tt.OpenedURLs(); len(got) != 1 || got[0] != projectURL+"/issues/new" {
				t.Fatal(got)
			}
		}
		if tc.page == generalPage || tc.page == screenshotsPage {
			label := "Launch at login"
			if tc.page == screenshotsPage {
				label = "Include pointer in screenshots"
			}
			r, ok := tt.Find(label)
			y := int(r.Y + r.H/2)
			img := tt.Image()
			if !ok || r.X != settingsSidebarWidth+30 || img.RGBAAt(settingsWidth-36, y) == img.RGBAAt(settingsWidth-80, y) {
				t.Fatalf("expected %s label on the left and switch on the right: %+v", label, r)
			}
		}
		for _, dark := range []bool{false, true} {
			tt.SetDark(dark)
			tt.Frame()
			r, _ := tt.Find(tc.page)
			img := tt.Image()
			y := int(r.Y + r.H/2)
			bg := img.RGBAAt(settingsSidebarWidth-16, y)
			if bg.R != bg.G || img.RGBAAt(17, y) == bg {
				t.Fatalf("%s: expected neutral selection and left-aligned icon", tc.page)
			}
			// Measure the painted symbol, including any padding inside its bitmap.
			var ink image.Rectangle
			for j := y - 9; j < y+9; j++ {
				for i := 19; i < 37; i++ {
					p := img.RGBAAt(i, j)
					if p.R > 195 && p.G > 195 && p.B > 195 {
						ink = ink.Union(image.Rect(i, j, i+1, j+1))
					}
				}
			}
			if ink.Dx() < 15 || ink.Dy() < 11 || ink.Min.X+ink.Max.X != 56 || ink.Min.Y+ink.Max.Y != 2*y {
				t.Fatalf("%s symbol too small or off center: %v, want center (28,%d)", tc.page, ink, y)
			}
		}
	}
}

func TestCopyBindings(t *testing.T) {
	p := defaults()
	k := ui.NewSignal(p.editorKeys())
	text := ui.NewSignal(false)
	var copies, hides int
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			k.Get().bind(text.Get(), func(save, hide bool) {
				if save {
					t.Fatal("unexpected save")
				}
				if hide {
					hides++
				} else {
					copies++
				}
			}, func(int) { t.Fatal("unexpected edit") })
		})
	}, 400, 300)
	defer tt.Close()
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Key(ui.Cmd, ui.KeyEnter)
	if hides != 0 {
		t.Fatal("old binding still active")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if copies != 1 || hides != 1 {
		t.Fatal(copies, hides)
	}
	text.Set(true)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	text.Set(false)
	p.Copy = "CmdOrCtrl+Shift+C"
	p.CopyHide = ""
	k.Set(p.editorKeys())
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Key(ui.Cmd, ui.KeyEnter)
	if copies != 1 || hides != 1 {
		t.Fatal(copies, hides)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if copies != 2 {
		t.Fatal(copies)
	}
}

func TestHistoryBindings(t *testing.T) {
	p := defaults()
	keys := ui.NewSignal(p.editorKeys())
	var delta int
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			keys.Get().bind(false, func(bool, bool) { t.Fatal("unexpected export") }, func(d int) { delta += d })
		})
	}, 400, 300)
	defer tt.Close()
	p.Undo, p.Redo = "CmdOrCtrl+U", "CmdOrCtrl+Y"
	keys.Set(p.editorKeys())
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Key(ui.Cmd, ui.KeyU)
	if delta != -1 {
		t.Fatal(delta)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	tt.Key(ui.Cmd, ui.KeyY)
	if delta != 0 {
		t.Fatal(delta)
	}
	p.Undo, p.Redo = "", ""
	keys.Set(p.editorKeys())
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyU)
	if delta != 0 {
		t.Fatal("cleared shortcut still active")
	}
}

func TestShortcutConflicts(t *testing.T) {
	p := defaults()
	p.Window = "Alt+Shift+5"
	if p.validateShortcut(&p.Window, p.editorKeys().copy) == nil ||
		p.validateShortcut(&p.Full, ui.KeyShortcut{Mods: ui.Alt | ui.Shift, Key: ui.Key5}) == nil {
		t.Fatal("window shortcut conflict accepted")
	}
	for _, key := range []ui.KeyShortcut{p.editorKeys().hide, p.editorKeys().undo, p.editorKeys().redo, {Mods: ui.Cmd, Key: ui.KeyS}, {Mods: ui.Alt | ui.Shift, Key: ui.Key4}} {
		if p.validateShortcut(&p.Copy, key) == nil {
			t.Fatal(key)
		}
	}
	if err := p.validateShortcut(&p.CopyHide, ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyC}); err != nil {
		t.Fatal(err)
	}
}
