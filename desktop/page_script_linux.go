//go:build linux && !android

package main

/*
#cgo pkg-config: gtk4 webkitgtk-6.0

#include <stdbool.h>
#include <stdlib.h>

bool leafenRunScript(void *window, const char *script, unsigned int asked);
*/
import "C"

import (
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A script the app runs in its window's page, drawn by WebKitGTK, for an
// answer (page_files_linux.go).

// pageAnswerWait is the most the app waits for the page to answer one.
const pageAnswerWait = 2 * time.Second

// The scripts' answers waited for, by the number each was asked under.
var scriptAnswers = struct {
	mu      sync.Mutex
	asked   uint32
	waiting map[uint32]chan string
}{waiting: map[uint32]chan string{}}

// runPageScript runs a script in the window's page and gives its value as
// JSON, false where it didn't run or didn't answer by pageAnswerWait.
func runPageScript(window *application.WebviewWindow, script string) (string, bool) {
	answer := make(chan string, 1)
	scriptAnswers.mu.Lock()
	scriptAnswers.asked++
	asked := scriptAnswers.asked
	scriptAnswers.waiting[asked] = answer
	scriptAnswers.mu.Unlock()
	defer func() {
		scriptAnswers.mu.Lock()
		delete(scriptAnswers.waiting, asked)
		scriptAnswers.mu.Unlock()
	}()
	started := application.InvokeSyncWithResult(func() bool {
		native := window.NativeWindow()
		if native == nil {
			return false
		}
		text := C.CString(script)
		defer C.free(unsafe.Pointer(text))
		return bool(C.leafenRunScript(native, text, C.uint(asked)))
	})
	if !started {
		return "", false
	}
	select {
	case said := <-answer:
		return said, said != ""
	case <-time.After(pageAnswerWait):
		return "", false
	}
}

//export leafenScriptAnswered
func leafenScriptAnswered(asked C.uint, answer *C.char) {
	scriptAnswers.mu.Lock()
	waiting := scriptAnswers.waiting[uint32(asked)]
	scriptAnswers.mu.Unlock()
	if waiting != nil {
		waiting <- C.GoString(answer)
	}
}
