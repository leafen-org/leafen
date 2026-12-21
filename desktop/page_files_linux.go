//go:build linux && !android

package main

/*
#cgo pkg-config: gtk4 webkitgtk-6.0

#include <stdbool.h>
#include <stdlib.h>

void leafenGiveFiles(const char *name, const char **paths);
void leafenAskFiles(void *window, void *request, bool folder);
void leafenAnswerFolder(void *request, const char **paths);
void leafenEditInPage(void *window, const char *command);
*/
import "C"

import (
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// WebKitGTK gives a page no files (2.44 and later; https://webkit.org/b/271957):
// one dropped on it or copied in the file manager and pasted says only that
// something came, a picture copied says nothing, and a field that asks for a
// folder picks files. The app takes them from GTK (page_files_linux.c) and
// gives the page what any browser's has: the drag's and the paste's events,
// with the files in them (page_files_linux.js).

//go:embed page_files_linux.js
var pageFilesScript string

// givenFile is a file or a folder given to the page, as the script reads it:
// a file by its place among those the page gets, a folder by the name it is
// read under as the page asks (page_files_folders_linux.go).
type givenFile struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	File   int    `json:"file"`
	Folder bool   `json:"folder,omitempty"`
	ID     string `json:"id,omitempty"`
}

// toldOfFiles is what the script is told with each thing asked of it.
type toldOfFiles struct {
	X       float64           `json:"x"`
	Y       float64           `json:"y"`
	Name    string            `json:"name,omitempty"`
	Count   int               `json:"count"`
	Given   []givenFile       `json:"given"`
	Listed  []folderListing   `json:"listed,omitempty"`
	Texts   map[string]string `json:"texts,omitempty"`
	Picture string            `json:"picture,omitempty"`
	Paths   []string          `json:"paths,omitempty"`
}

// askPageOfFiles runs the script in the window's page, and says whether it
// answered yes.
func askPageOfFiles(window *application.WebviewWindow, ask string, told toldOfFiles) bool {
	answer, ran := pageOfFiles(window, ask, told)
	return ran && answer == "true"
}

// pageOfFiles runs the script in the window's page and gives its answer, as
// JSON.
func pageOfFiles(window *application.WebviewWindow, ask string, told toldOfFiles) (string, bool) {
	if told.Given == nil {
		told.Given = []givenFile{}
	}
	written, err := json.Marshal(told)
	if err != nil {
		return "", false
	}
	return runPageScript(window, "("+strings.TrimSpace(pageFilesScript)+")("+`"`+ask+`", `+string(written)+")")
}

// filePathsOf are the paths on this computer of files GTK names by their
// addresses, one a line.
func filePathsOf(addresses string) []string {
	var paths []string
	for _, line := range strings.Split(addresses, "\n") {
		if address, err := url.Parse(line); err == nil && address.Scheme == "file" && address.Path != "" {
			paths = append(paths, filepath.Clean(address.Path))
		}
	}
	return paths
}

// givenOf reads the files and folders at some paths: what the page is told
// of them, and the files themselves in the order it counts them. A folder is
// named by named, to be read as the page asks for what is in it.
func givenOf(paths []string, named func(path string) string) ([]givenFile, []string) {
	given, files := []givenFile{}, []string{}
	for _, path := range paths {
		about, err := os.Stat(path)
		if err != nil {
			continue
		}
		name := filepath.Base(path)
		switch {
		case about.IsDir():
			folder := givenFile{Name: name, Folder: true}
			if named != nil {
				folder.ID = named(path)
			}
			given = append(given, folder)
		case about.Mode().IsRegular():
			given = append(given, givenFile{Name: name, Type: typeByName(name), File: len(files)})
			files = append(files, path)
		}
	}
	return given, files
}

// filesIn are the files in a folder and the folders in it, all through.
func filesIn(folder string) []string {
	files := []string{}
	var read func(path string)
	read = func(path string) {
		inside, _ := os.ReadDir(path)
		for _, each := range inside {
			within := filepath.Join(path, each.Name())
			about, err := os.Stat(within)
			if err != nil {
				continue
			}
			switch {
			// A folder linked from inside itself would never end.
			case about.IsDir() && each.Type()&os.ModeSymlink == 0:
				read(within)
			case about.Mode().IsRegular():
				files = append(files, within)
			}
		}
	}
	read(folder)
	return files
}

func typeByName(name string) string {
	kind, _, _ := strings.Cut(mime.TypeByExtension(strings.ToLower(filepath.Ext(name))), ";")
	return kind
}

// fileFieldName is a new name a file field is given files under: a frame in the
// page that knew it could ask for them itself.
func fileFieldName() string {
	random := make([]byte, 16)
	_, _ = rand.Read(random)
	return "application/x-leafen-" + hex.EncodeToString(random)
}

// cPaths are paths as C reads a list of them, with what frees them.
func cPaths(paths []string) (**C.char, func()) {
	size := C.size_t(len(paths)+1) * C.size_t(unsafe.Sizeof((*C.char)(nil)))
	list := (**C.char)(C.calloc(1, size))
	each := unsafe.Slice(list, len(paths)+1)
	for place, path := range paths {
		each[place] = C.CString(path)
	}
	return list, func() {
		for _, path := range each {
			C.free(unsafe.Pointer(path))
		}
		C.free(unsafe.Pointer(list))
	}
}

// giveFiles has a file field of a name answered with files.
func giveFiles(name string, files []string) {
	application.InvokeSync(func() {
		field := C.CString(name)
		defer C.free(unsafe.Pointer(field))
		list, free := cPaths(files)
		defer free()
		C.leafenGiveFiles(field, list)
	})
}

// ---- Files dropped ----

// filesDragged are the steps of the drags over the windows, done one after
// another: a page that answers slowly gets the place the files are over now,
// not every place they were over.
var filesDragged struct {
	mu      sync.Mutex
	running bool
	waiting []draggedStep
	// What was over the page last, read once.
	addresses string
	given     []givenFile
}

type draggedStep struct {
	ask       string
	window    *application.WebviewWindow
	addresses string
	x, y      float64
}

func filesDrag(step draggedStep) {
	if step.window == nil {
		return
	}
	dragged := &filesDragged
	dragged.mu.Lock()
	defer dragged.mu.Unlock()
	if last := len(dragged.waiting) - 1; step.ask == "over" && last >= 0 && dragged.waiting[last].ask == "over" {
		dragged.waiting[last] = step
	} else {
		dragged.waiting = append(dragged.waiting, step)
	}
	if !dragged.running {
		dragged.running = true
		go filesDragOn()
	}
}

func filesDragOn() {
	dragged := &filesDragged
	for {
		dragged.mu.Lock()
		if len(dragged.waiting) == 0 {
			dragged.running = false
			dragged.mu.Unlock()
			return
		}
		step := dragged.waiting[0]
		dragged.waiting = dragged.waiting[1:]
		dragged.mu.Unlock()
		if step.addresses != "" && step.addresses != dragged.addresses {
			dragged.addresses = step.addresses
			dragged.given, _ = givenOf(filePathsOf(step.addresses), nil)
		}
		told := toldOfFiles{X: step.x, Y: step.y, Given: dragged.given}
		if step.ask != "drop" {
			askPageOfFiles(step.window, step.ask, told)
			continue
		}
		// What is dropped is given at once, a folder by its name: what is in
		// it follows as the page reads it.
		named, reads := newFolderReads()
		var files []string
		told.Given, files = givenOf(filePathsOf(step.addresses), named)
		told.Name, told.Count = fileFieldName(), len(files)
		if len(files) > 0 {
			giveFiles(told.Name, files)
		}
		if askPageOfFiles(step.window, step.ask, told) && foldersAmong(told.Given) {
			go followFolderReads(step.window, reads)
		}
	}
}

//export leafenFilesOver
func leafenFilesOver(number C.uint, addresses *C.char, x, y C.double) {
	filesDrag(draggedStep{ask: "over", window: windowNumbered(number), addresses: C.GoString(addresses), x: float64(x), y: float64(y)})
}

//export leafenFilesLeave
func leafenFilesLeave(number C.uint) {
	filesDrag(draggedStep{ask: "leave", window: windowNumbered(number)})
}

//export leafenFilesDropped
func leafenFilesDropped(number C.uint, addresses *C.char, x, y C.double) {
	filesDrag(draggedStep{ask: "drop", window: windowNumbered(number), addresses: C.GoString(addresses), x: float64(x), y: float64(y)})
}

// ---- Files and pictures pasted ----

//export leafenFilesPasted
func leafenFilesPasted(number C.uint, addresses *C.char) {
	window, paths := windowNumbered(number), filePathsOf(C.GoString(addresses))
	if window == nil {
		return
	}
	go func() {
		named, reads := newFolderReads()
		given, files := givenOf(paths, named)
		told := toldOfFiles{Name: fileFieldName(), Count: len(files), Given: given}
		if len(files) > 0 {
			giveFiles(told.Name, files)
		}
		switch {
		case len(given) == 0 || !askPageOfFiles(window, "paste", told):
			pasteInPage(window)
		case foldersAmong(given):
			go followFolderReads(window, reads)
		}
	}()
}

//export leafenPicturePasted
func leafenPicturePasted(number C.uint, kind *C.char, bytes unsafe.Pointer, length C.size_t, html *C.char) {
	window := windowNumbered(number)
	if window == nil {
		return
	}
	picture, kindName, page := C.GoBytes(bytes, C.int(length)), C.GoString(kind), C.GoString(html)
	go func() {
		name := "image." + strings.TrimPrefix(kindName, "image/")
		told := toldOfFiles{Count: 1, Given: []givenFile{{Name: name, Type: kindName}}, Picture: base64.StdEncoding.EncodeToString(picture)}
		if page != "" {
			told.Texts = map[string]string{"text/html": page}
		}
		// What no part of the page took is pasted as WebKit does.
		if !askPageOfFiles(window, "paste", told) {
			pasteInPage(window)
		}
	}()
}

// pasteInPage has WebKit paste the clipboard into the window's page.
func pasteInPage(window *application.WebviewWindow) {
	application.InvokeSync(func() {
		if native := window.NativeWindow(); native != nil {
			command := C.CString("Paste")
			defer C.free(unsafe.Pointer(command))
			C.leafenEditInPage(native, command)
		}
	})
}

// ---- A field that asks for a folder ----

// leafenFolderAsked answers a page's file field with what the person picks:
// files, or a folder's files where the field asks for a folder.
//
//export leafenFolderAsked
func leafenFolderAsked(number C.uint, request unsafe.Pointer) {
	window := windowNumbered(number)
	go func() {
		folder := window != nil && askPageOfFiles(window, "folder", toldOfFiles{})
		application.InvokeSync(func() {
			var native unsafe.Pointer
			if window != nil {
				native = window.NativeWindow()
			}
			C.leafenAskFiles(native, request, C.bool(folder))
		})
	}()
}

// leafenFolderPicked gives a field the files of the folder picked for it,
// each with its path from that folder, as a browser does.
//
//export leafenFolderPicked
func leafenFolderPicked(number C.uint, request unsafe.Pointer, path *C.char) {
	window, folder := windowNumbered(number), C.GoString(path)
	go func() {
		// A field that asks for a folder is given all its files at once.
		files := filesIn(folder)
		told := toldOfFiles{}
		for _, file := range files {
			within, err := filepath.Rel(filepath.Dir(folder), file)
			if err != nil {
				within = filepath.Base(file)
			}
			told.Paths = append(told.Paths, filepath.ToSlash(within))
		}
		if window != nil && len(files) > 0 {
			askPageOfFiles(window, "chosen", told)
		}
		application.InvokeSync(func() {
			list, free := cPaths(files)
			defer free()
			C.leafenAnswerFolder(request, list)
		})
	}()
}
