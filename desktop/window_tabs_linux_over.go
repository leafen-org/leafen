//go:build linux && !android

package main

/*
#include <stdlib.h>

void leafenShowTabMenu(void *window, unsigned int asked, const char **lines, int count, double x, double y);
void leafenAskOver(void *window, unsigned int asked, const char *title, const char *detail, const char *yes, const char *no);
*/
import "C"

import (
	"strings"
	"sync"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// What opens over the window's pages for the row of tabs: a tab's menu and
// the question before one closes, each GTK's own (window_tabs_linux_over.c),
// waited for by a number.

// overAnswers are the answers waited for.
var overAnswers = struct {
	mu      sync.Mutex
	asked   uint32
	waiting map[uint32]chan string
}{waiting: map[uint32]chan string{}}

// askOver opens something over the window, under the number its answer comes
// by, and waits for that; "" where the window is gone.
func askOver(window *application.WebviewWindow, open func(native unsafe.Pointer, asked C.uint)) string {
	answer := make(chan string, 1)
	overAnswers.mu.Lock()
	overAnswers.asked++
	asked := overAnswers.asked
	overAnswers.waiting[asked] = answer
	overAnswers.mu.Unlock()
	onMain(func() {
		if native := window.NativeWindow(); native != nil {
			open(native, C.uint(asked))
			return
		}
		overAnswered(asked, "")
	})
	return <-answer
}

func overAnswered(asked uint32, said string) {
	overAnswers.mu.Lock()
	answer := overAnswers.waiting[asked]
	delete(overAnswers.waiting, asked)
	overAnswers.mu.Unlock()
	if answer != nil {
		answer <- said
	}
}

//export leafenTabMenuChose
func leafenTabMenuChose(asked C.uint, does *C.char) { overAnswered(uint32(asked), C.GoString(does)) }

//export leafenTabAsked
func leafenTabAsked(asked C.uint, yes C.int) {
	said := ""
	if yes != 0 {
		said = "yes"
	}
	overAnswered(uint32(asked), said)
}

// showTabMenu shows a tab's menu as GTK's own at a place in the row's page,
// waits for it to close and gives what the line chosen does, "" for none.
func showTabMenu(window *application.WebviewWindow, parts [][]TabMenuLine, x, y float64) string {
	texts := menuTexts(parts)
	if len(texts) == 0 {
		return ""
	}
	return askOver(window, func(native unsafe.Pointer, asked C.uint) {
		lines, free := cPaths(texts)
		defer free()
		C.leafenShowTabMenu(native, asked, lines, C.int(len(texts)/4), C.double(x), C.double(y))
	})
}

// askOverWindow asks over the window and waits for the answer.
func askOverWindow(window *application.WebviewWindow, ask TabAsk) bool {
	return askOver(window, func(native unsafe.Pointer, asked C.uint) {
		texts, free := cPaths([]string{ask.Title, ask.Detail, ask.Yes, ask.No})
		defer free()
		each := unsafe.Slice(texts, 4)
		C.leafenAskOver(native, asked, each[0], each[1], each[2], each[3])
	}) != ""
}

// gtkKeys writes keys as GTK reads them ("Alt+Shift+B" is "<Alt><Shift>b").
func gtkKeys(keys string) string {
	parts := strings.Split(keys, "+")
	written := ""
	for at, part := range parts {
		switch {
		case at < len(parts)-1:
			written += "<" + strings.Replace(part, "Ctrl", "Control", 1) + ">"
		case len(part) == 1:
			written += strings.ToLower(part)
		case part == "PageUp", part == "PageDown":
			written += "Page_" + part[len("Page"):]
		default:
			written += part
		}
	}
	return written
}

// menuTexts are a menu's lines as C reads them, four texts each.
func menuTexts(parts [][]TabMenuLine) (texts []string) {
	for at, part := range parts {
		if at > 0 {
			texts = append(texts, "", "", "", "")
		}
		for _, line := range part {
			off := ""
			if line.Off {
				off = "off"
			}
			keys := ""
			if line.Keys != "" {
				keys = gtkKeys(line.Keys)
			}
			texts = append(texts, line.Does, line.Words, keys, off)
		}
	}
	return texts
}
