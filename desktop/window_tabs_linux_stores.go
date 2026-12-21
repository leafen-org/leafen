//go:build linux && !android

package main

/*
#include <stdlib.h>
#include "window_tabs_linux.h"
*/
import "C"

import (
	"errors"
	"log"
	"os"
	"regexp"
	"time"
	"unsafe"
)

// The stores of a server's other accounts (window_tab_stores.go): each is a
// WebKitNetworkSession with a folder of its own, beside what the window's
// pages keep (window_tabs_linux_stores.c).

// tabStoreName is a store's name as it is made up (newStoreName): what names
// a folder that is removed whole is nothing else, whatever the file that
// keeps the names says.
var tabStoreName = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// tabStoresApart says whether web views' stores can be kept apart by name:
// WebKitGTK 6.0 has them so in every version of it.
func tabStoresApart() bool { return true }

// tabStoresGoing are those asking whether a store is removed, by its name; the
// main thread's.
var tabStoresGoing = map[string]func(removed bool){}

// removeTabStore removes a store no web view is in any more, and says whether
// it went: done is called once, on the main thread, false for one still in
// use or written to again.
func removeTabStore(store string, done func(removed bool)) {
	if !tabStoreName.MatchString(store) {
		done(true)
		return
	}
	tabStoresGoing[store] = done
	name := C.CString(store)
	defer C.free(unsafe.Pointer(name))
	C.leafenLetStoreGo(name)
}

// leafenStoreLetGo hears that a store's session is let go of, its folder left
// to remove, or that a web view is in it yet.
//
//export leafenStoreLetGo
func leafenStoreLetGo(name *C.char, gone C.int) {
	store := C.GoString(name)
	done := tabStoresGoing[store]
	delete(tabStoresGoing, store)
	if done == nil {
		return
	}
	if gone == 0 {
		done(false)
		return
	}
	kept := C.leafenStoreFolder(name)
	folder := C.GoString(kept)
	C.free(unsafe.Pointer(kept))
	go func() {
		if err := os.RemoveAll(folder); err != nil {
			log.Printf("tabs: a store of an account that left isn't removed yet: %v", err)
		}
		time.Sleep(tabStoreSettles)
		_, err := os.Lstat(folder)
		onMain(func() { done(errors.Is(err, os.ErrNotExist)) })
	}()
}

// tabStoreSettles is how long a removed store is watched: WebKit's network
// process still writes the answers it had last into its cache, within four
// seconds of the session's end, and makes the folder again for them.
const tabStoreSettles = 5 * time.Second
