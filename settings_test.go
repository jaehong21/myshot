package main

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestPreferences(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	got, err := readSettings()
	if err != nil || got != defaults() || got.CopyOriginal {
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
	if err != nil || legacy.Full != "Alt+Shift+1" || legacy.copyKeys() != defaults().copyKeys() {
		t.Fatal(legacy, err)
	}
}

func TestCopyBindings(t *testing.T) {
	p := defaults()
	k := ui.NewSignal(p.copyKeys())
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
			})
		})
	}, 400, 300)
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
	k.Set(p.copyKeys())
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

func TestShortcutConflicts(t *testing.T) {
	p := defaults()
	p.Window = "Alt+Shift+5"
	if p.validateShortcut(&p.Window, p.copyKeys().copy) == nil ||
		p.validateShortcut(&p.Full, ui.KeyShortcut{Mods: ui.Alt | ui.Shift, Key: ui.Key5}) == nil {
		t.Fatal("window shortcut conflict accepted")
	}
	for _, key := range []ui.KeyShortcut{p.copyKeys().hide, {Mods: ui.Cmd, Key: ui.KeyS}, {Mods: ui.Alt | ui.Shift, Key: ui.Key4}} {
		if p.validateShortcut(&p.Copy, key) == nil {
			t.Fatal(key)
		}
	}
	if err := p.validateShortcut(&p.CopyHide, ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyC}); err != nil {
		t.Fatal(err)
	}
}
