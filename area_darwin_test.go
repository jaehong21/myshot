package main

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// AppKit must run on the process main thread. Opt in on a Mac with a
// desktop: MYSHOT_CHECK_AREA=1 go test -count=1 -v .
func TestMain(m *testing.M) {
	if os.Getenv("MYSHOT_CHECK_AREA") != "1" {
		os.Exit(m.Run())
	}
	ok := false
	mygo.App.WhenReady(func() {
		display := mygo.Screen.PrimaryDisplay()
		panel := areaPanel(display.Bounds, func() { ui.Text("Area geometry check") })
		panel.SetOpacity(0)
		panel.SetIgnoreMouseEvents(true)
		panel.OnReadyToShow(func() {
			panel.ShowInactive()
			time.AfterFunc(200*time.Millisecond, func() {
				mygo.RunOnMain(func() {
					frame, content := panel.Bounds(), panel.ContentBounds()
					level := objc.Send[int](objc.ID(panel.NativeHandle()), objc.RegisterName("level"))
					fmt.Printf("display=%+v work=%+v frame=%+v content=%+v level=%d\n",
						display.Bounds, display.WorkArea, frame, content, level)
					ok = frame == display.Bounds && content == display.Bounds && level == 102 && !panel.HasShadow()
					mygo.App.Quit()
				})
			})
		})
		time.AfterFunc(5*time.Second, mygo.App.Quit)
	})
	if err := mygo.App.Run(); err != nil || !ok {
		fmt.Fprintln(os.Stderr, "area panel check failed:", err)
		os.Exit(1)
	}
}
