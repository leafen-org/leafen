//go:build linux && !android

package main

/*
#cgo pkg-config: gtk4 webkitgtk-6.0
#cgo LDFLAGS: -ldl

#include <stdbool.h>
#include <stdlib.h>

char *leafenSpellingLanguages(void);
bool leafenMisspelt(const char *word);
char **leafenSpellingGuesses(const char *word, size_t *count);
void leafenFreeGuesses(char **guesses);
bool leafenLearnSpelling(const char *word);
void leafenCheckSpelling(bool on);
bool leafenSpellingReads(const char *language);
void leafenEditInPage(void *window, const char *command);
bool leafenCanPaste(void);
void leafenPasteInPage(void *window);
*/
import "C"

import (
	"context"
	"errors"
	"unicode/utf16"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// TextMenu is what the pages in the Linux app's window ask of the app for
// the right press's menu they draw themselves (web/src/lib/desktopTextMenu.ts):
// a word's spelling, its corrections and the dictionary, from Enchant, the
// checker that draws the web view's red underline, in the languages it checks
// (text_menu_linux.c); and the web view's own cut, copy and paste. All of it
// is the main thread's.
type TextMenu struct{}

// TextMenuSpelling is a word's spelling: whether spelling is checked as one
// types, whether the word is misspelt, its corrections, and whether it can
// be added to the dictionary; and whether the clipboard holds anything to
// paste.
type TextMenuSpelling struct {
	Checking  bool     `json:"checking"`
	Misspelt  bool     `json:"misspelt"`
	Guesses   []string `json:"guesses"`
	Learnable bool     `json:"learnable"`
	Paste     bool     `json:"paste"`
}

// TextMenuDraws answers a page that draws its own menu: whether the app takes
// the web view's own menu for it — never on Linux, where the page keeps that
// from showing itself — and whether spelling is checked as one types.
type TextMenuDraws struct {
	Takes    bool `json:"takes"`
	Checking bool `json:"checking"`
}

// spellcheckEvent tells the pages whether spelling is checked as one types.
const spellcheckEvent = "leafen:spellcheck"

// maxSpellingGuesses is the most corrections a misspelt word's menu offers.
const maxSpellingGuesses = 5

// Whether spelling is checked as one types: textMenuChecking is the person's
// choice ("맞춤법 검사 비활성화" turns it off in the window's pages until it is
// turned on again), and textMenuReads says a dictionary here reads the
// window's language and the one the person types by an input method.
// WebKitGTK underlines every word none of its dictionaries knows, so
// English's alone underlined each word of Korean.
var textMenuChecking, textMenuReads = true, true

// followSpellingLanguage has the pages' spelling checked, or not, as the
// window's language is; on the main thread.
func followSpellingLanguage(language string) {
	if language == "" {
		return
	}
	text := C.CString(language)
	defer C.free(unsafe.Pointer(text))
	if reads := bool(C.leafenSpellingReads(text)); reads != textMenuReads {
		textMenuReads = reads
		sayChecking()
	}
}

// sayChecking has WebKit check as said, and tells the pages.
func sayChecking() {
	on := spellingChecked()
	C.leafenCheckSpelling(C.bool(on))
	application.Get().Event.Emit(spellcheckEvent, map[string]any{"on": on})
}

// spellingChecked says whether spelling is checked now: never without a
// dictionary.
func spellingChecked() bool {
	languages := C.leafenSpellingLanguages()
	defer C.free(unsafe.Pointer(languages))
	return textMenuChecking && textMenuReads && C.GoString(languages) != ""
}

// Draws: the asking page draws the right press's menu itself.
func (*TextMenu) Draws() TextMenuDraws {
	return application.InvokeSyncWithResult(func() TextMenuDraws {
		return TextMenuDraws{Checking: spellingChecked()}
	})
}

// Spelling says whether spelling is checked and whether the word at
// [at, at+length) of text (UTF-16 units) is misspelt, with its corrections,
// and whether there is anything to paste.
func (*TextMenu) Spelling(text string, at, length int) TextMenuSpelling {
	units := utf16.Encode([]rune(text))
	word := ""
	if length > 0 && at >= 0 && at+length <= len(units) {
		word = string(utf16.Decode(units[at : at+length]))
	}
	return application.InvokeSyncWithResult(func() TextMenuSpelling {
		answer := TextMenuSpelling{Checking: spellingChecked(), Guesses: []string{}, Paste: bool(C.leafenCanPaste())}
		if !answer.Checking || word == "" {
			return answer
		}
		asked := C.CString(word)
		defer C.free(unsafe.Pointer(asked))
		if !bool(C.leafenMisspelt(asked)) {
			return answer
		}
		answer.Misspelt, answer.Learnable = true, true
		var count C.size_t
		guesses := C.leafenSpellingGuesses(asked, &count)
		defer C.leafenFreeGuesses(guesses)
		for _, guess := range unsafe.Slice(guesses, int(count)) {
			if len(answer.Guesses) == maxSpellingGuesses {
				break
			}
			answer.Guesses = append(answer.Guesses, C.GoString(guess))
		}
		return answer
	})
}

// Learn adds a word to the person's dictionary ("사전에 추가").
func (*TextMenu) Learn(word string) {
	application.InvokeSync(func() {
		text := C.CString(word)
		defer C.free(unsafe.Pointer(text))
		C.leafenLearnSpelling(text)
	})
}

// The web view's own commands for the menu's edits.
var textMenuEdits = map[string]string{"cut": "Cut", "copy": "Copy", "paste": "Paste"}

// Edit cuts, copies or pastes in the asking page as Ctrl+X, Ctrl+C and
// Ctrl+V do, or turns spelling as one types off or on in the window's pages
// ("spelling").
func (*TextMenu) Edit(ctx context.Context, action string) error {
	window, _ := ctx.Value(application.WindowKey).(application.Window)
	command, known := textMenuEdits[action]
	if window == nil || (!known && action != "spelling") {
		return errors.New("no such edit, or no window asked")
	}
	application.InvokeSync(func() {
		if action == "spelling" {
			// Turned on, it is checked whichever the window's language.
			textMenuChecking = !spellingChecked()
			textMenuReads = textMenuReads || textMenuChecking
			sayChecking()
			return
		}
		if native := window.NativeWindow(); native != nil {
			if action == "paste" {
				C.leafenPasteInPage(native)
				return
			}
			name := C.CString(command)
			defer C.free(unsafe.Pointer(name))
			C.leafenEditInPage(native, name)
		}
	})
	return nil
}
