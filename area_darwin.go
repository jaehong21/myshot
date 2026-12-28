package main

import (
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func areaPanel(bounds mygo.Rectangle, view func()) *mygo.Window {
	panel := mygo.NewWindow(mygo.WindowOptions{
		Title: "MyShot Area", Panel: true, Frameless: true, Hidden: true,
		DisableShadow: true, DisableMove: true, DisableResize: true,
		Width: bounds.Width, Height: bounds.Height,
		Position: &mygo.Point{X: bounds.X, Y: bounds.Y},
		Content:  ui.View(view),
	})
	// MyGo's Frameless still uses a titled NSWindow with hidden controls.
	// AppKit constrains that frame to the work area. Strip the title style
	// before restoring the full display bounds, keeping the panel nonactivating.
	const nonactivatingPanel = 1 << 7 // NSWindowStyleMaskNonactivatingPanel
	const overlayLevel = 102          // kCGOverlayWindowLevel
	window := objc.ID(panel.NativeHandle())
	window.Send(objc.RegisterName("setStyleMask:"), uintptr(nonactivatingPanel))
	window.Send(objc.RegisterName("setLevel:"), uintptr(overlayLevel))
	window.Send(objc.RegisterName("setAnimationBehavior:"), uintptr(2)) // NSWindowAnimationBehaviorNone
	panel.SetBounds(bounds)
	return panel
}
