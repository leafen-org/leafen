//go:build linux && !android

package main

/*
#cgo pkg-config: gtk4

#include <stdbool.h>
#include <stdlib.h>

char *leafenOpenAddress(const char *address, const char *dataFolders, const char *token);
*/
import "C"

import (
	"errors"
	"os"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// openAddress opens an address in the desktop's app for it — the browser,
// the mail app — as the person's press: with the desktop's token for it, a
// pressed notification's or the window's own, without which GNOME leaves the
// browser behind and only says it is ready (open_address_linux.c). Where the desktop knows no app for it, the system's
// own opener is asked.
func openAddress(address string) error {
	failed := application.InvokeSyncWithResult(func() string {
		token := ""
		if kept := frontTokenKept.Swap(nil); kept != nil {
			token = *kept
		}
		text, folders, front := C.CString(address), C.CString(os.Getenv("XDG_DATA_DIRS")), C.CString(token)
		defer C.free(unsafe.Pointer(text))
		defer C.free(unsafe.Pointer(folders))
		defer C.free(unsafe.Pointer(front))
		said := C.leafenOpenAddress(text, folders, front)
		if said == nil {
			return ""
		}
		defer C.free(unsafe.Pointer(said))
		return C.GoString(said)
	})
	if failed == "" {
		return nil
	}
	if err := application.Get().Browser.OpenURL(address); err != nil {
		return errors.Join(errors.New(failed), err)
	}
	return nil
}
