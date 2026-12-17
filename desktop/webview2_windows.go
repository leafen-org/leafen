//go:build windows

package main

import (
	"reflect"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// What the Windows app asks of a window's WebView2 that Wails offers no way
// to: its controller, which places and shows it (the command search window,
// quick_search_windows.go), found where Wails keeps it.

// Places in the COM method tables of WebView2.h.
const (
	controllerGetIsVisible = 3
	controllerPutIsVisible = 4
	controllerGetBounds    = 5
	controllerPutBounds    = 6
)

// wailsChromiumPart finds a part of a window's WebView2 where Wails keeps
// it, unexported (v3.0.0-beta.27 to v3.1.0: WebviewWindow.impl.chromium.<field>), as
// Wails offers no way to it, with its holder (the chromium, made anew with
// a new WebView2); nil when the window has none yet or Wails keeps it
// elsewhere. new_window_windows.go finds the web view this way too.
func wailsChromiumPart(window *application.WebviewWindow, field, kind string) (holder unsafe.Pointer, part *comObject) {
	if window == nil {
		return nil, nil
	}
	value := reflect.ValueOf(window).Elem().FieldByName("impl")
	for _, name := range []string{"chromium", field} {
		if value.Kind() == reflect.Interface {
			value = value.Elem()
		}
		if value.Kind() != reflect.Pointer || value.IsNil() || value.Elem().Kind() != reflect.Struct {
			return nil, nil
		}
		holder = value.UnsafePointer()
		value = value.Elem().FieldByName(name)
	}
	if value.Kind() != reflect.Pointer || value.IsNil() || value.Type().String() != kind {
		return nil, nil
	}
	return holder, (*comObject)(value.UnsafePointer())
}

// controllerOf is a window's WebView2 controller, which places it.
func controllerOf(window *application.WebviewWindow) *comObject {
	_, controller := wailsChromiumPart(window, "controller", "*edge.ICoreWebView2Controller")
	return controller
}

// chromiumPadding is the room Wails leaves around a window's WebView2 as it
// places it — each time the window changes size, its scale or its state —
// where Wails keeps it, unexported (v3.1.0: WebviewWindow.impl.chromium.padding,
// four int32s as a RECT's), as Wails offers no way to it for a window with
// a frame; nil when the window has no WebView2 yet or Wails keeps it
// elsewhere.
func chromiumPadding(window *application.WebviewWindow) *w32.RECT {
	if window == nil {
		return nil
	}
	value := reflect.ValueOf(window).Elem().FieldByName("impl")
	for _, name := range []string{"chromium", "padding"} {
		if value.Kind() == reflect.Interface {
			value = value.Elem()
		}
		if value.Kind() != reflect.Pointer || value.IsNil() || value.Elem().Kind() != reflect.Struct {
			return nil
		}
		value = value.Elem().FieldByName(name)
	}
	if !value.IsValid() || value.Kind() != reflect.Struct || value.NumField() != 4 || !value.CanAddr() ||
		value.Type().Size() != unsafe.Sizeof(w32.RECT{}) {
		return nil
	}
	for index, name := range []string{"Left", "Top", "Right", "Bottom"} {
		if field := value.Type().Field(index); field.Name != name || field.Type.Kind() != reflect.Int32 {
			return nil
		}
	}
	return (*w32.RECT)(unsafe.Pointer(value.UnsafeAddr()))
}

// call calls the method at place; what a pointer given as one of args
// points to stays where it is through the call.
//
//go:uintptrescapes
func (object *comObject) call(place int, args ...uintptr) uintptr {
	result, _, _ := syscall.SyscallN(object.method(place), append([]uintptr{uintptr(unsafe.Pointer(object))}, args...)...)
	return result
}

// putBounds places a WebView2 in its window: a RECT goes by value, in two
// registers on arm64 and by its address on amd64 (as Wails' own SetSize).
func putBounds(controller *comObject, rect w32.RECT) {
	if runtime.GOARCH == "arm64" {
		words := (*[2]uintptr)(unsafe.Pointer(&rect))
		controller.call(controllerPutBounds, words[0], words[1])
		return
	}
	controller.call(controllerPutBounds, uintptr(unsafe.Pointer(&rect)))
}

// viewBounds is where a WebView2 is in its window.
func viewBounds(controller *comObject) w32.RECT {
	var rect w32.RECT
	controller.call(controllerGetBounds, uintptr(unsafe.Pointer(&rect)))
	return rect
}

func hwndOf(window *application.WebviewWindow) w32.HWND {
	if window == nil {
		return 0
	}
	return w32.HWND(uintptr(window.NativeWindow()))
}

// dpiScale is the window's pixels per CSS pixel.
func dpiScale(hwnd w32.HWND) float64 {
	if dpi := w32.GetDpiForWindow(hwnd); dpi > 0 {
		return float64(dpi) / 96
	}
	return 1
}

// openConsole opens the window's page in WebView2's developer tools.
func openConsole(window *application.WebviewWindow) { window.OpenDevTools() }
