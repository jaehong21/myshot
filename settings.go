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
	HideFromDock             bool
	Appearance               mygo.ThemeSource
	Area, Window, Full       string
	Copy, CopyHide           string
	Undo, Redo               string
	CopyOriginal, ShowCursor bool
	Folder                   string
}

func defaults() preferences {
	return preferences{
		HideFromDock: true, Appearance: mygo.ThemeSystem, Area: "Alt+Shift+4",
		Copy: "CmdOrCtrl+C", CopyHide: "CmdOrCtrl+Shift+C",
		Undo: "CmdOrCtrl+Z", Redo: "CmdOrCtrl+Shift+Z",
	}
}

func saveFolder(folder string) string {
	if folder != "" {
		return folder
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Downloads")
}

type editorKeys struct{ copy, hide, undo, redo ui.KeyShortcut }

func (p preferences) editorKeys() editorKeys {
	var k editorKeys
	k.copy, _ = ui.ParseKeyShortcut(p.Copy)
	k.hide, _ = ui.ParseKeyShortcut(p.CopyHide)
	k.undo, _ = ui.ParseKeyShortcut(p.Undo)
	k.redo, _ = ui.ParseKeyShortcut(p.Redo)
	return k
}

func (p *preferences) validateShortcut(field *string, key ui.KeyShortcut) error {
	if key.IsZero() {
		return nil
	}
	if isZoomKey(key) {
		return errors.New("used by Zoom")
	}
	for other, name := range map[*string]string{
		&p.Area: "Capture area", &p.Window: "Capture window", &p.Full: "Full screen",
		&p.Copy: "Copy PNG", &p.CopyHide: "Copy and hide", &p.Undo: "Undo", &p.Redo: "Redo",
	} {
		k, _ := ui.ParseKeyShortcut(*other)
		if field != other && key == k {
			return fmt.Errorf("used by %s", name)
		}
	}
	if key.Mods == ui.Cmd && key.Key == ui.KeyS {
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
	page                     *ui.Signal[string]
	p                        preferences
	win                      *mygo.Window
	updateDock               func()
	area, window, full       func()
	needsAccess, guideOpened *ui.Signal[bool]
	openGuide, onFocus       func()
	message                  *ui.Signal[string]
	keys                     *ui.Signal[editorKeys]
	listening                bool
	mode                     uintptr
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
	c.openPage(generalPage)
}

func (c *settings) openPage(name string) {
	showInDock()
	if c.win == nil || c.win.IsDestroyed() {
		c.page = ui.NewSignal(name)
		c.win = mygo.NewWindow(mygo.WindowOptions{
			Title: "MyShot Settings", Width: settingsWidth, Height: settingsHeight, TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 52, DisableResize: true, DisableFullScreen: true,
			Content: ui.View(func() { c.view(mygo.App.OpenAtLogin(), mygo.App.Version()) }),
		})
		c.win.OnFocus(c.onFocus)
		c.win.OnHide(c.updateDock)
		c.win.OnClosed(c.updateDock)
	} else {
		c.page.Set(name)
	}
	c.win.Show()
	c.win.Focus()
}

func (c *settings) view(openAtLogin bool, version string) {
	ui.Shortcut(0, ui.KeyEscape, func() { c.win.Close() })
	login := ui.NewSignal(openAtLogin)
	hideFromDock := ui.NewSignal(c.p.HideFromDock)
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
		if on == openAtLogin {
			return
		}
		if err := mygo.App.SetOpenAtLogin(on); err != nil {
			login.Set(prev)
			c.message.Set(err.Error())
			return
		}
		openAtLogin = on
	})
	ui.Watch(hideFromDock.Get, func(on, _ bool) {
		if c.p.HideFromDock != on {
			c.p.HideFromDock = on
			save()
		}
	})
	ui.Watch(copyOriginal.Get, func(on, _ bool) {
		if c.p.CopyOriginal != on {
			c.p.CopyOriginal = on
			save()
		}
	})
	ui.Watch(cursor.Get, func(on, _ bool) {
		if c.p.ShowCursor != on {
			c.p.ShowCursor = on
			save()
		}
	})
	ui.Watch(folder.Get, func(path, _ string) {
		if c.p.Folder != path {
			c.p.Folder = path
			save()
		}
	})
	row := s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.MinHeight(36))
	card := s.Of(s.Padding(0, 10), s.Radius(12), s.Background(settingsSurface), s.Align(s.Stretch))
	title := s.Of(s.FontSize(13), s.FontWeight(s.Bold), s.Margin(0, 10))
	hint := s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	divider := func() { ui.Box().Style(s.Height(1), s.Background(settingsLine)) }
	toggle := func(name string, on *ui.Signal[bool]) {
		ui.Row().Style(row).Children(func() {
			ui.Text(name).Style(s.FontSize(13))
			ui.Spacer()
			ui.Switch(on, "").Label(name)
		})
	}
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
				c.keys.Set(c.p.editorKeys())
			}
			save()
		})
		ui.Row().Style(row).Children(func() {
			ui.Text(name).Style(s.FontSize(13))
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
	settingsLayout(c.page, func(name string) {
		switch name {
		case aboutPage:
			aboutView(version)
			return
		case generalPage:
			ui.Text("App").Style(title)
			ui.Column().Style(card).Children(func() {
				toggle("Launch at login", login)
				divider()
				toggle("Hide from Dock", hideFromDock)
				divider()
				ui.Row().Style(row, s.MinHeight(40)).Children(func() {
					ui.Text("Appearance").Style(s.FontSize(13))
					ui.Spacer()
					ui.Segmented(appearance, "System", "Light", "Dark")
				})
			})
			ui.Text("Permissions").Style(title, s.MarginTop(22))
			ui.Show(func() bool { return !c.needsAccess.Get() }, func() {
				ui.Row().Style(card, row).Children(func() {
					ui.Text("Screen recording").Style(s.FontSize(13))
					ui.Spacer()
					ui.Text("Allowed").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				})
			})
			ui.Show(c.needsAccess.Get, func() {
				ui.Column().Style(card, s.Padding(10), s.Gap(6)).Children(func() {
					ui.Text("Screen recording access").Style(s.FontSize(13), s.FontWeight(s.Medium))
					ui.Text("Turn on MyShot in Screen & System Audio Recording. If missing, drag it from the guide or use +.").Style(hint)
					ui.Row().Style(row).Children(func() {
						ui.PrimaryButton("Open System Settings…").OnClick(c.openGuide)
						ui.Show(c.guideOpened.Get, func() {
							ui.Button("Restart MyShot").OnClick(func() { mygo.App.Relaunch() })
						})
					})
				})
			})
		case shortcutsPage:
			ui.OnCleanup(func() {
				if c.listening {
					c.recording(false)
				}
			})
			ui.Text("Global shortcuts").Style(title)
			ui.Column().Style(card).Children(func() {
				shortcut("Capture area", &c.p.Area, c.area)
				divider()
				shortcut("Capture window", &c.p.Window, c.window)
				divider()
				shortcut("Full screen", &c.p.Full, c.full)
			})
			ui.Text("Editor shortcuts").Style(title, s.MarginTop(22))
			ui.Column().Style(card).Children(func() {
				shortcut("Copy PNG", &c.p.Copy, nil)
				divider()
				shortcut("Copy and hide", &c.p.CopyHide, nil)
				divider()
				shortcut("Undo", &c.p.Undo, nil)
				divider()
				shortcut("Redo", &c.p.Redo, nil)
			})
		case screenshotsPage:
			ui.Text("Capture").Style(title)
			ui.Column().Style(card).Children(func() {
				toggle("Include pointer in screenshots", cursor)
				divider()
				toggle("Copy original when opening the editor", copyOriginal)
				ui.Text("Off by default. The original may contain information you plan to mask.").Style(hint, s.MarginBottom(8))
			})
			ui.Text("Export").Style(title, s.MarginTop(22))
			ui.Row().Style(card, row, s.MinHeight(40)).Children(func() {
				ui.Text("Save location").Style(s.FontSize(13))
				ui.Spacer()
				ui.Text(func() string {
					if folder.Get() == "" {
						return "~/Downloads"
					}
					return folder.Get()
				}).Style(s.MinWidth(0), s.MaxWidth(220), s.MaxLines(1), s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				ui.Show(func() bool { return folder.Get() != "" }, func() { ui.Button("Reset").OnClick(func() { folder.Set("") }) })
				ui.Button("Choose…").OnClick(func() {
					parent, path := c.win, saveFolder(folder.Peek())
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
		}
		ui.Text(c.message).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
	})
}

func applicationMenu(open, about func(*mygo.MenuItem, *mygo.Window)) *mygo.Menu {
	edit := &mygo.MenuItem{Role: mygo.RoleEditMenu}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{
			{Label: "About MyShot", Click: about}, mygo.Separator(),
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
