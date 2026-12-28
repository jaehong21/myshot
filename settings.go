package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type preferences struct {
	Appearance               mygo.ThemeSource
	Area, Window, Full       string
	Copy, CopyHide           string
	CopyOriginal, ShowCursor bool
	Folder                   string
}

func defaults() preferences {
	return preferences{Appearance: mygo.ThemeSystem, Area: "Alt+Shift+4", Copy: "CmdOrCtrl+C", CopyHide: "CmdOrCtrl+Shift+C"}
}

type copyKeys struct{ copy, hide ui.KeyShortcut }

func (p preferences) copyKeys() copyKeys {
	copyKey, _ := ui.ParseKeyShortcut(p.Copy)
	hideKey, _ := ui.ParseKeyShortcut(p.CopyHide)
	return copyKeys{copyKey, hideKey}
}

func (p *preferences) validateShortcut(field *string, key ui.KeyShortcut) error {
	if key.IsZero() {
		return nil
	}
	if isZoomKey(key) {
		return errors.New("used by Zoom")
	}
	for other, name := range map[*string]string{&p.Area: "Capture area", &p.Window: "Capture window", &p.Full: "Full screen", &p.Copy: "Copy PNG", &p.CopyHide: "Copy and hide"} {
		k, _ := ui.ParseKeyShortcut(*other)
		if field != other && key == k {
			return fmt.Errorf("used by %s", name)
		}
	}
	if key.Mods == ui.Cmd && (key.Key == ui.KeyS || key.Key == ui.KeyZ) ||
		key.Mods == ui.Cmd|ui.Shift && key.Key == ui.KeyZ {
		return errors.New("used by the editor")
	}
	if (field == &p.Area || field == &p.Window || field == &p.Full) && key.Mods == ui.Cmd && key.Key == ui.KeyC {
		return errors.New("reserved for Copy")
	}
	return nil
}

func settingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "MyShot", "settings.json"), err
}

func readSettings() (preferences, error) {
	p := defaults()
	path, err := settingsPath()
	if err != nil {
		return p, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(data, &p); err != nil {
		return defaults(), err
	}
	return p, nil
}

func (p preferences) save() error {
	path, err := settingsPath()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "settings-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }() // Already moved on success.
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

type settings struct {
	p                  preferences
	win                *mygo.Window
	area, window, full func()
	message            *ui.Signal[string]
	keys               *ui.Signal[copyKeys]
	listening          bool
	mode               uintptr
}

func (c *settings) registerCapture(acc string, name string, run func()) error {
	return mygo.GlobalShortcut.Register(acc, func() {
		if c.listening {
			c.message.Set("This shortcut is already assigned to " + name + ". Choose another shortcut.")
			return
		}
		run()
	})
}

func (c *settings) register() error {
	var errs []error
	for _, binding := range []struct {
		key, name string
		fn        func()
	}{{c.p.Area, "Capture area", c.area}, {c.p.Window, "Capture window", c.window}, {c.p.Full, "Full screen", c.full}} {
		if binding.key != "" {
			if err := c.registerCapture(binding.key, binding.name, binding.fn); err != nil {
				errs = append(errs, fmt.Errorf("%s unavailable: %w", binding.key, err))
			}
		}
	}
	return errors.Join(errs...)
}

func (c *settings) open() {
	if c.win == nil || c.win.IsDestroyed() {
		c.win = mygo.NewWindow(mygo.WindowOptions{
			Title: "MyShot Settings", Width: 548, Height: 708, DisableResize: true, DisableFullScreen: true,
			Content: ui.View(c.view),
		})
	}
	c.win.Show()
	c.win.Focus()
}

func (c *settings) view() {
	ui.Shortcut(0, ui.KeyEscape, func() { c.win.Close() })
	login := ui.NewSignal(mygo.App.OpenAtLogin())
	copyOriginal := ui.NewSignal(c.p.CopyOriginal)
	cursor := ui.NewSignal(c.p.ShowCursor)
	folder := ui.NewSignal(c.p.Folder)
	themes := []mygo.ThemeSource{mygo.ThemeSystem, mygo.ThemeLight, mygo.ThemeDark}
	appearance := ui.NewSignal(max(0, slices.Index(themes, c.p.Appearance)))
	save := func() {
		if err := c.p.save(); err != nil {
			c.message.Set(err.Error())
		} else {
			c.message.Set("")
		}
	}
	ui.Watch(appearance.Get, func(index, _ int) {
		if c.p.Appearance == themes[index] {
			return
		}
		c.p.Appearance = themes[index]
		mygo.Theme.SetSource(c.p.Appearance)
		save()
	})
	ui.Watch(login.Get, func(on, prev bool) {
		if on == mygo.App.OpenAtLogin() {
			return
		}
		if err := mygo.App.SetOpenAtLogin(on); err != nil {
			login.Set(prev)
			c.message.Set(err.Error())
		}
	})
	ui.Watch(copyOriginal.Get, func(on, _ bool) { c.p.CopyOriginal = on; save() })
	ui.Watch(cursor.Get, func(on, _ bool) { c.p.ShowCursor = on; save() })
	ui.Watch(folder.Get, func(path, _ string) { c.p.Folder = path; save() })
	row := s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10))
	card := s.Of(s.Padding(14), s.Gap(10), s.Radius(10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	title := s.Of(s.FontSize(13), s.FontWeight(s.Bold))
	hint := s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	shortcut := func(name string, value *string, run func()) {
		key, _ := ui.ParseKeyShortcut(*value)
		sig := ui.NewSignal(key)
		ui.Watch(sig.Get, func(next, prev ui.KeyShortcut) {
			if next == key {
				return
			}
			if run != nil && !next.IsZero() {
				if err := c.registerCapture(next.Accelerator(), name, run); err != nil {
					c.message.Set(next.String() + " is unavailable. Another app may already use it. Your shortcut is unchanged.")
					sig.Set(prev)
					return
				}
			}
			if run != nil && *value != "" {
				mygo.GlobalShortcut.Unregister(*value)
			}
			key = next
			*value = next.Accelerator()
			if run == nil {
				c.keys.Set(c.p.copyKeys())
			}
			save()
		})
		ui.Row().Style(row).Children(func() {
			ui.Text(name)
			ui.Spacer()
			ui.ShortcutRecorder(sig).Label(name).OnRecording(c.recording).Validate(func(k ui.KeyShortcut) error {
				if err := c.p.validateShortcut(value, k); err != nil {
					c.message.Set(k.String() + ": " + err.Error() + ". Choose another shortcut.")
					return err
				}
				if systemShortcut(k) {
					c.message.Set(k.String() + " is used by macOS. Change it in System Settings → Keyboard → Keyboard Shortcuts.")
					return errors.New("used by macOS")
				}
				if run == nil {
					// Probe only; editor shortcuts must never stay registered globally.
					if err := mygo.GlobalShortcut.Register(k.Accelerator(), func() {}); err != nil {
						c.message.Set(k.String() + " is unavailable. Another app may already use it.")
						return errors.New("shortcut unavailable")
					}
					mygo.GlobalShortcut.Unregister(k.Accelerator())
				}
				return nil
			}).Style(s.Width(178))
		})
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Gap(10)).Children(func() {
		ui.Text("General").Style(title)
		ui.Column().Style(card).Children(func() {
			ui.Row().Style(row).Children(func() {
				ui.Text("Appearance")
				ui.Spacer()
				ui.Segmented(appearance, "System", "Light", "Dark")
			})
			ui.Switch(login, "Launch at login")
			ui.Switch(cursor, "Include pointer in screenshots")
			ui.Switch(copyOriginal, "Copy original when opening the editor")
			ui.Text("Off by default. The original may contain information you plan to mask.").Style(hint)
		})
		ui.Text("Global shortcuts").Style(title)
		ui.Column().Style(card).Children(func() {
			shortcut("Capture area", &c.p.Area, c.area)
			shortcut("Capture window", &c.p.Window, c.window)
			shortcut("Full screen", &c.p.Full, c.full)
		})
		ui.Text("Editor shortcuts").Style(title)
		ui.Column().Style(card).Children(func() {
			shortcut("Copy PNG", &c.p.Copy, nil)
			shortcut("Copy and hide", &c.p.CopyHide, nil)
		})
		ui.Text("Save location").Style(title)
		ui.Row().Style(card, row).Children(func() {
			ui.Text(func() string {
				if folder.Get() == "" {
					return "Last used folder"
				}
				return folder.Get()
			}).Style(s.Grow(1), s.Basis(0), s.MaxLines(1))
			ui.Show(func() bool { return folder.Get() != "" }, func() { ui.Button("Reset").OnClick(func() { folder.Set("") }) })
			ui.Button("Choose…").OnClick(func() {
				parent, path := c.win, folder.Peek()
				go func() {
					paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Directory: true, CreateDirectories: true, DefaultPath: path, ButtonLabel: "Choose"})
					parent.Update(func() {
						if err != nil {
							c.message.Set(err.Error())
						} else if len(paths) > 0 {
							folder.Set(paths[0])
						}
					})
				}()
			})
		})
		ui.Text(c.message).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
	})
}

func applicationMenu(open func(*mygo.MenuItem, *mygo.Window)) *mygo.Menu {
	edit := &mygo.MenuItem{Role: mygo.RoleEditMenu}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout}, mygo.Separator(),
			{Label: "Settings…", Accelerator: "CmdOrCtrl+Comma", Click: open}, mygo.Separator(),
			{Role: mygo.RoleServices}, mygo.Separator(),
			{Role: mygo.RoleHide}, {Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide},
			mygo.Separator(), {Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleFileMenu}, edit, {Role: mygo.RoleViewMenu, Submenu: []*mygo.MenuItem{{Role: mygo.RoleToggleFullScreen}}}, {Role: mygo.RoleWindowMenu},
	})
	// Let the focused text field or editor handle ⌘C. A menu accelerator
	// would also prevent the shortcut recorder from accepting it.
	for _, item := range edit.Submenu {
		if item.Role == mygo.RoleCopy {
			item.SetAccelerator("")
		}
	}
	return menu
}
