//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework WebKit -framework CoreText -framework UniformTypeIdentifiers

#include <stdbool.h>
#include <stdlib.h>

void leafenPdfChoose(void *window, const char *name, long token);
bool leafenPdfArm(void *window, const char *path, double width, double height, const char *sheets);
char *leafenPdfTake(void *window, int *state);
*/
import "C"

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// pdfPapers are the export's papers in points, as macOS sizes them.
var pdfPapers = map[string][2]float64{
	"A4": {595.28, 841.89}, "A3": {841.89, 1190.55}, "Letter": {612, 792}, "Legal": {612, 1008}, "Tabloid": {792, 1224},
}

// pdfPaper is the paper named in points, A4 for one the app doesn't know.
func pdfPaper(name string) [2]float64 {
	if paper, known := pdfPapers[name]; known {
		return paper
	}
	return pdfPapers["A4"]
}

// PdfFile saves a page's PDF export straight to a file:
// the page asks where (Choose), arms its window with the paper and
// the title each sheet carries (Save), prints its printable export's frame,
// whose print() the app answers by saving it there (print_file_darwin.m),
// and then asks how it went (Finished). The path chosen stays in the app.
type PdfFile struct {
	mu     sync.Mutex
	next   int64
	asked  map[int64]chan string
	chosen map[application.Window]string
}

// PdfSheets is the paper a PDF is saved on and the titles at its sheets'
// feet: Sheets[i] is the index in Titles of the title sheet i+1 carries.
type PdfSheets struct {
	Paper  string   `json:"paper"`
	Titles []string `json:"titles"`
	Sheets []int    `json:"sheets"`
}

var desktopPdfFile = &PdfFile{}

// pageServices are what the pages shown in the app's window ask of the app
// beside what every window does (service_window.go).
func pageServices() []application.Service {
	return []application.Service{application.NewService(desktopPdfFile), application.NewService(&PageKeys{}),
		application.NewService(&Pasteboard{}), application.NewService(&TextMenu{})}
}

// callingWindow is the window whose page asks.
func callingWindow(ctx context.Context) (application.Window, error) {
	window, _ := ctx.Value(application.WindowKey).(application.Window)
	if window == nil {
		return nil, errors.New("no window asked")
	}
	return window, nil
}

// Choose asks where to save the PDF named name, over the asking window, and
// says whether a place was chosen.
func (f *PdfFile) Choose(ctx context.Context, name string) (bool, error) {
	window, err := callingWindow(ctx)
	if err != nil {
		return false, err
	}
	answer := make(chan string, 1)
	f.mu.Lock()
	if f.asked == nil {
		f.asked = map[int64]chan string{}
	}
	f.next++
	token := f.next
	f.asked[token] = answer
	f.mu.Unlock()
	opened := false
	application.InvokeSync(func() {
		native := window.NativeWindow()
		if native == nil {
			return
		}
		text := C.CString(name)
		defer C.free(unsafe.Pointer(text))
		C.leafenPdfChoose(native, text, C.long(token))
		opened = true
	})
	if !opened {
		f.answer(token, "")
		return false, errors.New("the window is gone")
	}
	var path string
	select {
	case path = <-answer:
	case <-ctx.Done():
		return false, ctx.Err()
	}
	f.mu.Lock()
	if f.chosen == nil {
		f.chosen = map[application.Window]string{}
	}
	if path == "" {
		delete(f.chosen, window)
	} else {
		f.chosen[window] = path
	}
	f.mu.Unlock()
	return path != "", nil
}

func (f *PdfFile) answer(token int64, path string) {
	f.mu.Lock()
	answer := f.asked[token]
	delete(f.asked, token)
	f.mu.Unlock()
	if answer != nil {
		answer <- path
	}
}

// leafenPdfFileChosen is the save panel's answer: the path, or none.
//
//export leafenPdfFileChosen
func leafenPdfFileChosen(token C.long, path *C.char) {
	chosen := ""
	if path != nil {
		chosen = C.GoString(path)
	}
	desktopPdfFile.answer(int64(token), chosen)
}

// Save makes the asking window's next print() save to the place chosen.
func (f *PdfFile) Save(ctx context.Context, sheets PdfSheets) error {
	window, err := callingWindow(ctx)
	if err != nil {
		return err
	}
	paper := pdfPaper(sheets.Paper)
	f.mu.Lock()
	path := f.chosen[window]
	delete(f.chosen, window)
	f.mu.Unlock()
	if path == "" {
		return errors.New("no place was chosen")
	}
	spec, err := json.Marshal(struct {
		Titles []string `json:"titles"`
		Sheets []int    `json:"sheets"`
	}{sheets.Titles, sheets.Sheets})
	if err != nil {
		return err
	}
	armed := false
	application.InvokeSync(func() {
		native := window.NativeWindow()
		if native == nil {
			return
		}
		where, said := C.CString(path), C.CString(string(spec))
		defer C.free(unsafe.Pointer(where))
		defer C.free(unsafe.Pointer(said))
		armed = bool(C.leafenPdfArm(native, where, C.double(paper[0]), C.double(paper[1]), said))
	})
	if !armed {
		return errors.New("the window can't save a PDF")
	}
	return nil
}

// Finished says how the asking window's PDF went once its print() is over:
// "" when the file is saved, else what failed. A print() WebKit answers
// without waiting is waited for here.
func (f *PdfFile) Finished(ctx context.Context) (string, error) {
	window, err := callingWindow(ctx)
	if err != nil {
		return "", err
	}
	for {
		var state C.int
		failure := ""
		application.InvokeSync(func() {
			native := window.NativeWindow()
			if native == nil {
				return
			}
			said := C.leafenPdfTake(native, &state)
			failure = C.GoString(said)
			C.free(unsafe.Pointer(said))
		})
		switch state {
		case 2:
			return failure, nil
		case 0:
			return "The PDF wasn't printed.", nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}
