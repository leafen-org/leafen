//go:build windows

package main

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf16"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// TextMenu is what the pages in the Windows app's window ask of the app for
// the right press's menu they draw themselves (web/src/lib/desktopTextMenu.ts)
// — a misspelt word's corrections, "사전에 추가" and "맞춤법 검사
// 비활성화"; "잘라내기 Ctrl+X", "복사 Ctrl+C", and "붙여넣기" only with
// something to paste: whether a word is misspelt as the web view's own
// checker, the one that draws its red underline, found it at the press
// (text_menu_windows_press.go); its corrections and dictionary by Windows'
// own spell checker (its ISpellChecker, in each language the person reads),
// the web view's checker for those languages, on a thread of its own
// (text_menu_windows_checker.go); and the page's own cut, copy and paste.
// WebView2's own menu never shows over such a page. What the window holds
// is read on the main thread.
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

// textMenuChecking says spelling is checked as one types; "맞춤법 검사
// 비활성화" turns it off in the window's pages until it is turned on again.
var textMenuChecking = true

// The corrections a misspelt word's menu offers at most.
const maxSpellingGuesses = 5

// spellcheckEvent tells the pages whether spelling is checked as one types.
const spellcheckEvent = "leafen:spellcheck"

// Windows' spell checker (spellcheck.h).
var (
	clsidSpellCheckerFactory = windows.GUID{Data1: 0x7ab36653, Data2: 0x1796, Data3: 0x484b, Data4: [8]byte{0xbd, 0xfa, 0xe7, 0x4f, 0x1d, 0xb7, 0xc1, 0xdc}}
	iidSpellCheckerFactory   = windows.GUID{Data1: 0x8e018a9d, Data2: 0x2415, Data3: 0x4677, Data4: [8]byte{0xbf, 0x08, 0x79, 0x4e, 0xa6, 0x1f, 0x94, 0xbb}}
	procCoCreateInstance     = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	procIsClipboardFormat    = windows.NewLazySystemDLL("user32.dll").NewProc("IsClipboardFormatAvailable")
	procSendInput            = windows.NewLazySystemDLL("user32.dll").NewProc("SendInput")
)

// Places in the method tables of spellcheck.h and objidl.h, and the
// clipboard's formats a paste takes.
const (
	factoryIsSupported      = 4
	factoryCreateSpellCheck = 5
	checkerCheck            = 4
	checkerSuggest          = 5
	checkerAdd              = 6
	enumNext                = 3
	clipboardUnicodeText    = 13
	clipboardBitmap         = 2
)

// spellChecker is Windows' checker for one language, with the letters that
// language is written in: it judges only a word of those letters, as the web
// view's own underline leaves a word of other letters alone (a Hangul word
// is no English word misspelt).
type spellChecker struct {
	object  unsafe.Pointer
	letters []*unicode.RangeTable
}

// spellCheckers are a checker for each language the person reads that
// Windows can check, made once on the spell checker's thread.
var spellCheckers []spellChecker

// languageLetters are the letters of the languages written in other than
// Latin ones, by their language code; a script named in the tag
// ("sr-Cyrl-RS") goes before it.
var languageLetters = map[string][]*unicode.RangeTable{
	"ko": {unicode.Hangul, unicode.Han}, "ja": {unicode.Hiragana, unicode.Katakana, unicode.Han}, "zh": {unicode.Han},
	"ru": {unicode.Cyrillic}, "uk": {unicode.Cyrillic}, "bg": {unicode.Cyrillic}, "be": {unicode.Cyrillic},
	"mk": {unicode.Cyrillic}, "sr": {unicode.Cyrillic}, "kk": {unicode.Cyrillic}, "mn": {unicode.Cyrillic},
	"el": {unicode.Greek}, "ar": {unicode.Arabic}, "fa": {unicode.Arabic}, "ur": {unicode.Arabic},
	"he": {unicode.Hebrew}, "th": {unicode.Thai}, "hi": {unicode.Devanagari}, "mr": {unicode.Devanagari},
	"ne": {unicode.Devanagari}, "bn": {unicode.Bengali}, "ta": {unicode.Tamil}, "te": {unicode.Telugu},
	"kn": {unicode.Kannada}, "ml": {unicode.Malayalam}, "gu": {unicode.Gujarati}, "pa": {unicode.Gurmukhi},
	"hy": {unicode.Armenian}, "ka": {unicode.Georgian}, "am": {unicode.Ethiopic}, "km": {unicode.Khmer},
	"lo": {unicode.Lao}, "my": {unicode.Myanmar}, "si": {unicode.Sinhala},
}

// scriptLetters are the letters of a script a language tag names.
var scriptLetters = map[string][]*unicode.RangeTable{
	"latn": {unicode.Latin}, "cyrl": {unicode.Cyrillic}, "arab": {unicode.Arabic}, "hans": {unicode.Han}, "hant": {unicode.Han},
}

// lettersOf are the letters a language (a BCP 47 tag) is written in.
func lettersOf(language string) []*unicode.RangeTable {
	parts := strings.Split(strings.ToLower(language), "-")
	for _, part := range parts[1:] {
		if letters, ok := scriptLetters[part]; ok {
			return letters
		}
	}
	if letters, ok := languageLetters[parts[0]]; ok {
		return letters
	}
	return []*unicode.RangeTable{unicode.Latin}
}

// reads says whether a checker judges the word: it has letters, all of the
// checker's language's.
func (checker spellChecker) reads(word string) bool {
	letters := false
	for _, letter := range word {
		if !unicode.IsLetter(letter) {
			continue
		}
		if !unicode.In(letter, checker.letters...) {
			return false
		}
		letters = true
	}
	return letters
}

func wideText(text string) *uint16 {
	pointer, _ := windows.UTF16PtrFromString(text)
	return pointer
}

func makeSpellCheckers() []spellChecker {
	if spellCheckers != nil {
		return spellCheckers
	}
	spellCheckers = []spellChecker{}
	var factory unsafe.Pointer
	hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidSpellCheckerFactory)), 0, uintptr(windows.CLSCTX_INPROC_SERVER),
		uintptr(unsafe.Pointer(&iidSpellCheckerFactory)), uintptr(unsafe.Pointer(&factory)))
	if hr != 0 || factory == nil {
		return spellCheckers
	}
	defer comRelease(factory)
	languages, _ := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	seen := map[string]bool{}
	for _, language := range append(languages, "en-US") {
		if seen[language] {
			continue
		}
		seen[language] = true
		var supported int32
		if comCall(factory, factoryIsSupported, uintptr(unsafe.Pointer(wideText(language))), uintptr(unsafe.Pointer(&supported))) != 0 || supported == 0 {
			continue
		}
		var checker unsafe.Pointer
		if comCall(factory, factoryCreateSpellCheck, uintptr(unsafe.Pointer(wideText(language))), uintptr(unsafe.Pointer(&checker))) == 0 && checker != nil {
			spellCheckers = append(spellCheckers, spellChecker{object: checker, letters: lettersOf(language)})
		}
	}
	return spellCheckers
}

// misspelt says whether a checker finds the word wrong.
func misspelt(checker unsafe.Pointer, word string) bool {
	var mistakes unsafe.Pointer
	if comCall(checker, checkerCheck, uintptr(unsafe.Pointer(wideText(word))), uintptr(unsafe.Pointer(&mistakes))) != 0 || mistakes == nil {
		return false
	}
	defer comRelease(mistakes)
	var found unsafe.Pointer
	if comCall(mistakes, enumNext, uintptr(unsafe.Pointer(&found))) != 0 || found == nil {
		return false
	}
	comRelease(found)
	return true
}

// spellingGuesses are a checker's corrections for a word.
func spellingGuesses(checker unsafe.Pointer, word string) []string {
	var list unsafe.Pointer
	if comCall(checker, checkerSuggest, uintptr(unsafe.Pointer(wideText(word))), uintptr(unsafe.Pointer(&list))) != 0 || list == nil {
		return nil
	}
	defer comRelease(list)
	var out []string
	for len(out) < maxSpellingGuesses {
		var text *uint16
		var fetched uint32
		if comCall(list, enumNext, 1, uintptr(unsafe.Pointer(&text)), uintptr(unsafe.Pointer(&fetched))) != 0 || fetched == 0 || text == nil {
			break
		}
		out = append(out, windows.UTF16PtrToString(text))
		windows.CoTaskMemFree(unsafe.Pointer(text))
	}
	return out
}

// Spelling says whether spelling is checked and whether the word at
// [at, at+length) of text (UTF-16 units), the asking page's right press's,
// is misspelt — as the web view found it at the press, which its underline
// says; without its word, in every language the person reads that is
// written in the word's letters — with its corrections and whether Windows'
// dictionary takes it, and whether there is anything to paste. Windows'
// checkers read the word while the web view's verdict on it is awaited.
func (*TextMenu) Spelling(ctx context.Context, text string, at, length int) TextMenuSpelling {
	window, _ := ctx.Value(application.WindowKey).(*application.WebviewWindow)
	units := utf16.Encode([]rune(text))
	word := ""
	if length > 0 && at >= 0 && at+length <= len(units) {
		word = string(utf16.Decode(units[at : at+length]))
	}
	read := make(chan windowsSpelling, 1)
	if word != "" {
		go func() { read <- readSpelling(word) }()
	}
	var underlined, heard bool
	if length > 0 {
		underlined, heard = pressSpelling(window)
	}
	answer := application.InvokeSyncWithResult(func() TextMenuSpelling {
		return TextMenuSpelling{Checking: textMenuChecking, Guesses: []string{}, Paste: canPaste()}
	})
	if !answer.Checking || word == "" || (heard && !underlined) {
		return answer
	}
	found := <-read
	answer.Misspelt = heard
	if !found.read || (!heard && !found.wrong) {
		return answer
	}
	answer.Misspelt, answer.Learnable, answer.Guesses = true, true, found.guesses
	return answer
}

// canPaste says the clipboard holds text or a picture.
func canPaste() bool {
	text, _, _ := procIsClipboardFormat.Call(clipboardUnicodeText)
	picture, _, _ := procIsClipboardFormat.Call(clipboardBitmap)
	return text != 0 || picture != 0
}

// Learn adds a word to Windows' dictionary ("사전에 추가"), for the first
// language the person reads that is written in its letters.
func (*TextMenu) Learn(word string) {
	learnSpelling(word)
}

// The keys of the menu's edits, as the person presses them with Ctrl.
var textMenuEditKeys = map[string]uint16{"cut": 'X', "copy": 'C', "paste": 'V'}

// Edit cuts, copies or pastes in the asking page as Ctrl+X, Ctrl+C and
// Ctrl+V do — the page's own way, its paste too — or turns spelling as one
// types off or on in the window's pages ("spelling").
func (*TextMenu) Edit(ctx context.Context, action string) error {
	window, _ := ctx.Value(application.WindowKey).(application.Window)
	key, known := textMenuEditKeys[action]
	if window == nil || (!known && action != "spelling") {
		return errors.New("no such edit, or no window asked")
	}
	application.InvokeSync(func() {
		if action == "spelling" {
			textMenuChecking = !textMenuChecking
			application.Get().Event.Emit(spellcheckEvent, map[string]any{"on": textMenuChecking})
			return
		}
		sendChord(w32.VK_CONTROL, key)
	})
	return nil
}

// keyboardInput is INPUT for a key (KEYBDINPUT in INPUT's union).
type keyboardInput struct {
	kind    uint32
	_       uint32
	key     uint16
	scan    uint16
	flags   uint32
	time    uint32
	_       uint32
	extra   uintptr
	padding [8]byte
}

// sendChord presses keys together and lets them go, as the person would:
// the page in front answers them its own way (its cut, its paste).
func sendChord(keys ...uint16) {
	var inputs []keyboardInput
	for _, key := range keys {
		inputs = append(inputs, keyboardInput{kind: 1, key: key})
	}
	for index := len(keys) - 1; index >= 0; index-- {
		inputs = append(inputs, keyboardInput{kind: 1, key: keys[index], flags: w32.KEYEVENTF_KEYUP})
	}
	procSendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
}
