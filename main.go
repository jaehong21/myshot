package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"log"
	"os"
	"slices"
	"time"

	"github.com/egoist/mygo"
	pf "github.com/egoist/mygo/plugins/permissionflow"
	sc "github.com/egoist/mygo/plugins/screencapture"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/MenuBar.png
var menuBarIcon []byte

func main() {
	verify := flag.Bool("verify", false, "check capture of MyShot's own window without requesting permission")
	flag.Parse()
	result := make(chan error, 1)
	mygo.App.WhenReady(func() { start(*verify, result, nil) })
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	if *verify {
		select {
		case err := <-result:
			if err != nil {
				log.Fatal(err)
			}
		default:
			log.Fatal("verification interrupted")
		}
	}
}

func start(verify bool, result chan<- error, test func(func())) {
	var win *mygo.Window
	status := ui.NewSignal("")
	zoom := newCanvasZoom()
	undo, redo := ui.NewSignal(false), ui.NewSignal(false)
	prefs := &settings{p: defaults(), message: ui.NewSignal("")}
	prefs.keys = ui.NewSignal(prefs.p.copyKeys())
	var export func(bool, bool)
	busy := ui.NewSignal(false)
	preview := ui.NewSignal[*image.RGBA](nil)
	windows := ui.NewSignalFunc[[]sc.Window](nil, slices.Equal)
	tool := ui.NewSignal("Rectangle")
	rect := rectangleControls{ui.NewSignal(s.Hex("#FF402D")), ui.NewSignal(4)}
	currentStroke := func() stroke {
		if tool.Peek() == "Rectangle" {
			return rect.stroke()
		}
		return stroke{}
	}
	label := ui.NewSignal("")
	var doc document
	var overlay *mygo.Window
	var stop context.CancelFunc
	recording := ui.NewSignal(false)
	show := func() { win.Show(); win.Focus() }
	needsAccess := ui.NewSignal(false)
	guideOpened := ui.NewSignal(false)
	var cancelGuide context.CancelFunc
	checkAccess := func() bool {
		allowed := sc.Access()
		needsAccess.Set(!allowed)
		return allowed
	}
	openGuide := func() {
		if checkAccess() {
			status.Set("Screen recording allowed. Start a capture when ready.")
			return
		}
		if cancelGuide != nil {
			cancelGuide()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		cancelGuide = cancel
		guideOpened.Set(true)
		status.Set("Use the first list, not System Audio Recording Only. Save edits before restarting.")
		go func() {
			defer cancel()
			_, err := pf.Guide(ctx, pf.ScreenRecording, pf.GuideOptions{})
			if ctx.Err() != nil {
				return
			}
			win.Update(func() {
				if checkAccess() {
					status.Set("Screen recording allowed. Start a capture when ready.")
				} else if err != nil {
					status.Set("Open Privacy & Security → Screen & System Audio Recording. " + err.Error())
				}
			})
		}()
	}
	refresh := func() {
		img := doc.render()
		if img.Rect.Size() != preview.Peek().Rect.Size() {
			zoom.set(0)
		}
		preview.Set(img)
		undo.Set(doc.index > 0)
		redo.Set(doc.index < len(doc.history))
	}
	load := func(img *image.RGBA) {
		zoom.set(0)
		doc = document{original: img}
		windows.Set(nil)
		preview.Set(img)
		undo.Set(false)
		redo.Set(false)
	}
	report := func(err error) {
		busy.Set(false)
		if err != nil {
			status.Set(err.Error())
		}
	}
	allow := func() bool {
		if !checkAccess() {
			show()
			openGuide()
			return false
		}
		busy.Set(true)
		return true
	}
	accept := func(img *image.RGBA) {
		load(img)
		if prefs.p.CopyOriginal {
			export(false, false)
		}
	}
	hideForCapture := func() {
		if prefs.win != nil && !prefs.win.IsDestroyed() {
			prefs.win.Hide()
		}
		win.Hide()
	}
	var cancelPicker context.CancelFunc
	selectWindow := func() {
		if busy.Peek() || overlay != nil || !allow() {
			return
		}
		visible := win.IsVisible()
		settingsVisible := prefs.win != nil && !prefs.win.IsDestroyed() && prefs.win.IsVisible()
		hideForCapture()
		ctx, cancel := context.WithCancel(context.Background())
		cancelPicker = cancel
		go func() {
			defer cancel()
			img, err := pickWindow(ctx)
			win.Update(func() {
				cancelPicker = nil
				report(err)
				if img != nil {
					accept(img)
				} else if err != nil {
					checkAccess()
				}
				if visible || img != nil || err != nil {
					show()
				}
				if settingsVisible && img == nil {
					prefs.open()
				}
			})
		}()
	}
	capture := func(src sc.Source, area bool) {
		if busy.Peek() || overlay != nil || !allow() {
			return
		}
		display := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
		if !src.IsWindow() {
			src = sc.DisplaySource(display.ID)
			hideForCapture()
		}
		opts := sc.Options{HideCursor: !prefs.p.ShowCursor}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			img, err := sc.Capture(ctx, src, opts)
			win.Update(func() {
				report(err)
				if err != nil || !area {
					if err == nil {
						accept(img)
					}
					if err != nil {
						checkAccess()
					}
					show()
					return
				}
				b := display.Bounds
				closeOverlay := func() {
					if overlay != nil {
						overlay.Destroy()
					}
				}
				overlay = areaPanel(b, func() {
					ui.Shortcut(0, ui.KeyEscape, closeOverlay)
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
						cursor := mygo.Screen.CursorScreenPoint()
						pointer := ui.Point{X: float32(cursor.X - b.X), Y: float32(cursor.Y - b.Y)}
						canvas(img, &pointer, nil, nil, func(a, z image.Point) {
							r := image.Rectangle{Min: a, Max: z}.Canon()
							if r.Dx() < 2 || r.Dy() < 2 {
								return
							}
							crop := image.NewRGBA(image.Rectangle{Max: r.Size()})
							draw.Draw(crop, crop.Bounds(), img, r.Min, draw.Src)
							accept(crop)
							closeOverlay()
						})
					})
				})
				overlay.OnClosed(func() { overlay = nil; show() })
				overlay.OnReadyToShow(overlay.Show)
			})
		}()
	}
	list := func() {
		if busy.Peek() || overlay != nil {
			return
		}
		if len(windows.Peek()) > 0 {
			windows.Set(nil)
			return
		}
		if !allow() {
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			items, err := sc.Windows(ctx)
			win.Update(func() {
				report(err)
				windows.Set(items)
			})
		}()
	}
	export = func(save, hide bool) {
		img := preview.Peek()
		folder := prefs.p.Folder
		if img == nil || busy.Peek() {
			return
		}
		busy.Set(true)
		go func() {
			var buf bytes.Buffer
			err := png.Encode(&buf, img)
			msg := "Copied PNG"
			if err == nil {
				if save {
					msg, err = saveFile(win, buf.Bytes(), "png", folder)
				} else {
					err = mygo.Clipboard.WriteImage(buf.Bytes())
				}
			}
			win.Update(func() {
				report(err)
				if err == nil {
					status.Set(msg)
					if hide {
						win.Hide()
					}
				}
			})
		}()
	}
	record := func(w sc.Window) {
		if busy.Peek() || !allow() {
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		stop = cancel
		recording.Set(true)
		status.Set("Recording " + w.App + "  ·  15 s maximum")
		go func() {
			defer cancel()
			data, err := recordGIF(ctx, w.Source())
			win.Update(func() {
				recording.Set(false)
				if err != nil {
					report(err)
					return
				}
				status.Set("Save recording…")
				folder := prefs.p.Folder
				go func() {
					msg, err := saveFile(win, data, "gif", folder)
					win.Update(func() {
						report(err)
						if err == nil {
							status.Set(msg)
						}
					})
				}()
			})
		}()
	}
	selectArea := func() { capture(sc.Source{}, true) }
	full := func() { capture(sc.Source{}, false) }
	edit := func(delta int) {
		if doc.original != nil && !busy.Peek() {
			doc.index = max(0, min(len(doc.history), doc.index+delta))
			refresh()
		}
	}
	view := func() {
		ctx := ui.Current()
		ui.Watch(status.Get, func(msg, _ string) {
			if !verify && msg != "" {
				ctx.AddToast(ui.Toast{ID: "status", Title: msg, Timeout: 2400 * time.Millisecond})
				status.Set("")
			}
		})
		ui.Shortcut(ui.Cmd, ui.KeyS, func() { export(true, false) })
		ui.Shortcut(ui.Cmd, ui.KeyZ, func() { edit(-1) })
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() { edit(1) })
		ui.Shortcut(0, ui.KeyEscape, func() {
			if recording.Peek() {
				stop()
			} else if !busy.Peek() {
				windows.Set(nil)
				tool.Set("Rectangle")
			}
		})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			editorBar{preview: preview, busy: busy, recording: recording, undo: undo, redo: redo, tool: tool, rect: rect, zoom: zoom, keys: prefs.keys,
				area: selectArea, window: selectWindow, full: full, windows: list, stop: func() { stop() }, edit: edit, export: export}.view()
			ui.Show(needsAccess.Get, func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Padding(12), s.Radius(10), s.Background(s.Palette.Surface)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(3)).Children(func() {
						ui.Text("Screen recording access").Style(s.FontWeight(s.Bold))
						ui.Text("Turn on MyShot in Screen & System Audio Recording. If missing, drag it from the guide or use +.").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
					ui.PrimaryButton("Open Settings…").OnClick(openGuide)
					ui.Show(guideOpened.Get, func() {
						ui.Button("Restart MyShot").OnClick(func() { mygo.App.Relaunch() })
					})
				})
			})
			ui.Show(func() bool { return preview.Get() != nil }, func() {
				zoom.shortcuts()
				ui.Dynamic(func() { prefs.keys.Get().bind(tool.Get() == "Text", export) })
				for _, t := range tools {
					ui.Shortcut(0, t.code, func() { tool.Set(t.name) })
				}
				ui.Show(func() bool { return tool.Get() == "Text" }, func() {
					ui.TextInput(label).Placeholder("Type a label, then click the image · Esc to finish").Label("Annotation text").Style(s.Margin(8, 16))
				})
			})
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
				ui.Show(func() bool { return len(windows.Get()) > 0 }, func() {
					ui.ScrollView().Style(s.Width(320), s.Padding(8)).Children(func() {
						ui.For(windows, func(w sc.Window) uint64 { return w.ID }, func(w sc.Window) {
							ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Padding(4)).Children(func() {
								ui.Text(w.App+" · "+w.Title).Style(s.Grow(1), s.Basis(0), s.MaxLines(1))
								ui.Button("PNG").Disabled(busy).OnClick(func() { capture(w.Source(), false) })
								ui.Button("GIF").Disabled(busy).OnClick(func() { record(w) })
							})
						})
					})
				})
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Stretch), s.Background(s.Palette.Surface)).Children(func() {
					ui.Dynamic(func() {
						if img := preview.Get(); img != nil {
							canvas(img, nil, zoom, currentStroke, func(a, z image.Point) {
								if busy.Peek() {
									return
								}
								origin := doc.bounds().Min
								m := mark{kind: tool.Peek(), from: a.Add(origin), to: z.Add(origin), text: label.Peek(), stroke: currentStroke()}
								if m.kind == "Text" && m.text == "" {
									status.Set("Enter a label first.")
									return
								}
								if m.kind != "Text" && m.kind != "Number" && m.kind != "Arrow" && m.rect().Empty() {
									return
								}
								doc.add(m)
								refresh()
							})
						} else {
							ui.Column().Style(s.Grow(1), s.Justify(s.Center), s.Align(s.Center), s.Gap(16)).Children(func() {
								ui.Row().Style(s.Gap(8)).Children(func() {
									ui.PrimaryButton("Capture area").Disabled(busy).OnClick(selectArea)
									ui.Button("Capture window").Disabled(busy).OnClick(selectWindow)
									ui.Button("Full screen").Disabled(busy).OnClick(full)
									ui.Button("Window list / GIF…").Disabled(busy).OnClick(list)
								})
								ui.ButtonBase().Label("Try the editor").OnClick(func() { load(sample()) }).Disabled(busy).Children(func() {
									ui.Text("Try the editor").Style(s.TextColor(s.Palette.TextMuted), s.FontSize(13))
								})
							})
						}
					})
				})
			})
			if verify {
				ui.Text(status)
			}
		})
	}
	if test != nil {
		test(view)
		return
	}
	title := "MyShot"
	var loadErr error
	if verify {
		title = fmt.Sprintf("MyShot verification %d", os.Getpid())
	} else {
		prefs.p, loadErr = readSettings()
		prefs.area, prefs.window, prefs.full = selectArea, selectWindow, full
		prefs.keys.Set(prefs.p.copyKeys())
		mygo.Theme.SetSource(prefs.p.Appearance)
	}
	win = mygo.NewWindow(mygo.WindowOptions{Title: title, TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 52, Width: 980, Height: 640, MinWidth: 860, MinHeight: 400, Content: ui.View(view)})
	if !verify {
		prefs.needsAccess, prefs.guideOpened, prefs.openGuide = needsAccess, guideOpened, openGuide
		checkAccess()
		prefs.onFocus = func() {
			if needsAccess.Peek() && checkAccess() {
				prefs.message.Set("")
			}
		}
		mygo.App.OnActivate(func(visible bool) {
			if !visible && overlay == nil && !busy.Peek() {
				show()
			}
		})
		mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
			if cancelPicker != nil {
				cancelPicker()
			}
			if cancelGuide != nil {
				cancelGuide()
			}
		})
		if err := errors.Join(loadErr, prefs.register()); err != nil {
			status.Set(err.Error())
			prefs.message.Set(err.Error())
		}
		openSettings := func(*mygo.MenuItem, *mygo.Window) {
			if overlay == nil {
				prefs.open()
			}
		}
		openAbout := func(*mygo.MenuItem, *mygo.Window) {
			if overlay == nil {
				prefs.openPage(aboutPage)
			}
		}
		mygo.App.SetMenu(applicationMenu(openSettings, openAbout))
		_, err := mygo.NewTray(mygo.TrayOptions{Icon: menuBarIcon, IconIsTemplate: true, ToolTip: "MyShot", Menu: mygo.NewMenu([]*mygo.MenuItem{
			{Label: "Capture Area", Click: func(*mygo.MenuItem, *mygo.Window) { selectArea() }},
			{Label: "Capture Window", Click: func(*mygo.MenuItem, *mygo.Window) { selectWindow() }},
			{Label: "Full Screen", Click: func(*mygo.MenuItem, *mygo.Window) { full() }},
			{Label: "Open Editor", Click: func(*mygo.MenuItem, *mygo.Window) { show() }},
			mygo.Separator(), {Label: "Settings…", Click: openSettings},
			{Label: "About MyShot", Click: openAbout},
			mygo.Separator(), {Role: mygo.RoleQuit},
		})})
		if err == nil {
			win.OnClose(func(e *mygo.CloseEvent) {
				if !e.Quitting {
					e.PreventDefault()
					win.Hide()
				}
			})
		} else {
			log.Print(err)
		}
	}
	if verify {
		go func() {
			result <- verifyCapture(title, func(text string) {
				win.Update(func() { status.Set(text) })
			})
			mygo.App.Quit()
		}()
	}
}

func verifyCapture(title string, update func(string)) error {
	if !sc.Access() {
		return fmt.Errorf("screen recording permission unavailable; no capture attempted")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var src sc.Source
	for !src.IsWindow() {
		wins, err := sc.Windows(ctx)
		if err != nil {
			return err
		}
		for _, w := range wins {
			if w.Title == title {
				src = w.Source()
				break
			}
		}
		if !src.IsWindow() {
			select {
			case <-ctx.Done():
				return fmt.Errorf("verification window unavailable: %w", ctx.Err())
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	img, err := sc.Capture(ctx, src, sc.Options{HideCursor: true})
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	log.Printf("window %v, PNG %d bytes", img.Bounds().Size(), buf.Len())
	rec, err := sc.Record(ctx, src, sc.Options{HideCursor: true, FrameRate: 15})
	if err != nil {
		return err
	}
	defer func() { _ = rec.Stop() }() // The normal exit checks Stop before verification.
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	const duration = 2 * time.Second
	end := time.NewTimer(duration)
	defer end.Stop()
	var clip gifClip
	for {
		select {
		case t := <-tick.C:
			update(t.Format("15:04:05.000"))
		case f, ok := <-rec.Frames():
			if !ok {
				return fmt.Errorf("recording ended early: %v", rec.Err())
			}
			// The stream clock starts before Record returns. Keep the last
			// frame visible for at least one GIF tick inside the interval.
			if f.Time.Round(10*time.Millisecond) >= duration {
				continue
			}
			if err := clip.add(f.Image, f.Time); err != nil {
				return err
			}
		case <-end.C:
			if err := rec.Stop(); err != nil {
				return err
			}
			return clip.verify(duration)
		}
	}
}
