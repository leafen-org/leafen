//go:build windows

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/sys/windows"
)

// The unread count on Windows stands on the taskbar button of each of the
// app's windows, which takes it only once it is there: the taskbar tells a
// window as it makes its button, and makes them anew as Explorer starts
// again. So every window has the count as it changes, and a window has it as
// its button comes. Put on the window in front alone, a count learned before
// the app's window was up never showed, though the window took it as it came
// in front — its button came after —, and a window behind kept a count its
// person had read.

// taskbarUnread is the count shown, and taskbar what shows it; the main
// thread's alone.
var (
	taskbarUnread int
	taskbar       *w32.ITaskbarList3
	// taskbarButtonMade is what the taskbar tells a window once it has made its button.
	taskbarButtonMade = w32.RegisterWindowMessage(windows.StringToUTF16Ptr("TaskbarButtonCreated"))
)

const messageAllowed = 1 // MSGFLT_ADD

func init() {
	// Heard from a taskbar that runs with fewer rights than the app too.
	_, _, _ = user32.NewProc("ChangeWindowMessageFilter").Call(uintptr(taskbarButtonMade), messageAllowed)
}

// iconServices are none here: the taskbar is told by the app itself.
func iconServices() []application.Service { return nil }

// showIconUnread puts the count on the taskbar's buttons, none at zero.
func (*DesktopNotices) showIconUnread(count int) error {
	return application.InvokeSyncWithError(func() error {
		taskbarUnread = count
		all := []w32.HWND{}
		for _, window := range application.Get().Window.GetAll() {
			if native := window.NativeWindow(); native != nil {
				all = append(all, w32.HWND(uintptr(native)))
			}
		}
		return giveTaskbarUnread(all...)
	})
}

// taskbarButtonCame gives a window whose button the taskbar has just made the
// count, once what the window hears it by is over: nothing is asked of the
// taskbar meanwhile.
func taskbarButtonCame(window w32.HWND) {
	go application.InvokeAsync(func() {
		if taskbarUnread > 0 && w32.IsWindow(window) {
			_ = giveTaskbarUnread(window)
		}
	})
}

// giveTaskbarUnread puts the count on these windows' buttons; one that has
// none takes nothing.
func giveTaskbarUnread(to ...w32.HWND) error {
	if taskbar == nil {
		made, err := w32.NewTaskbarList3()
		if err != nil {
			return err
		}
		taskbar = made
	}
	var icon w32.HICON
	var said *uint16
	if taskbarUnread > 0 {
		label := unreadLabel(taskbarUnread)
		drawn, err := w32.CreateSmallHIconFromImage(countIcon(label))
		if err != nil {
			return err
		}
		defer w32.DestroyIcon(drawn)
		icon, said = drawn, windows.StringToUTF16Ptr(label)
	}
	for _, window := range to {
		_ = taskbar.SetOverlayIcon(window, icon, said)
	}
	return nil
}

// countIcon is the count in white on a red disc, as a PNG; the disc alone
// where Windows has no letters for it.
func countIcon(label string) []byte {
	const side, middle = 32, 16.0
	canvas := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			// Its edge is drawn as far as the disc covers each point.
			covers := min(max(middle+0.5-math.Hypot(float64(x)+0.5-middle, float64(y)+0.5-middle), 0), 1)
			if covers > 0 {
				canvas.Set(x, y, color.NRGBA{R: 0xff, A: uint8(covers * 0xff)})
			}
		}
	}
	if letters, err := os.ReadFile(filepath.Join(os.Getenv("windir"), "Fonts", "segoeuib.ttf")); err == nil {
		// In points of the drawing, whatever the screen's scale: it is made smaller or larger whole.
		size := map[int]float64{1: 24, 2: 19}[len(label)]
		if size == 0 {
			size = 14
		}
		if parsed, err := opentype.Parse(letters); err == nil {
			if face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull}); err == nil {
				defer face.Close()
				pen := &font.Drawer{Dst: canvas, Src: image.White, Face: face}
				box, _ := pen.BoundString(label)
				pen.Dot = fixed.Point26_6{
					X: fixed.I(side)/2 - (box.Min.X+box.Max.X)/2,
					Y: fixed.I(side)/2 - (box.Min.Y+box.Max.Y)/2,
				}
				pen.DrawString(label)
			}
		}
	}
	var out bytes.Buffer
	_ = png.Encode(&out, canvas)
	return out.Bytes()
}
