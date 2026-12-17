//go:build windows

package main

import (
	"runtime"
	"slices"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows' spell checker lives on a thread of its own, away from the
// window's. Its factory is a free-threaded COM object (ThreadingModel Free):
// a thread of the multithreaded apartment makes it and calls it directly,
// where the window's thread, a single-threaded apartment, would reach it
// through COM's marshalling and hold the window while it is made — a few
// hundred milliseconds on a slow computer. It is made as a page says it
// draws its own menu (Draws), before any press asks, and a press's word is
// read on it while the web view's verdict on that word is still on its way
// (Spelling), so a right press waits on neither.

var (
	spellingJobs   = make(chan func())
	spellingThread sync.Once
)

// onSpellingThread runs work on the spell checker's thread and returns once
// it is done; spellCheckers are touched there alone.
func onSpellingThread(work func()) {
	spellingThread.Do(func() {
		go func() {
			runtime.LockOSThread()
			_ = windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
			for job := range spellingJobs {
				job()
			}
		}()
	})
	done := make(chan struct{})
	spellingJobs <- func() {
		defer close(done)
		work()
	}
	<-done
}

// readySpellCheckers makes Windows' checkers, once, behind the caller.
func readySpellCheckers() {
	go onSpellingThread(func() { makeSpellCheckers() })
}

// windowsSpelling is how Windows' checkers read a word: whether any reads
// it (it is in their letters), whether all that read it find it wrong, and
// their corrections for it.
type windowsSpelling struct {
	read, wrong bool
	guesses     []string
}

// readSpelling is how Windows' checkers read a word, in every language the
// person reads that is written in its letters.
func readSpelling(word string) windowsSpelling {
	found := windowsSpelling{guesses: []string{}}
	onSpellingThread(func() {
		var checkers []spellChecker
		for _, checker := range makeSpellCheckers() {
			if checker.reads(word) {
				checkers = append(checkers, checker)
			}
		}
		found.read, found.wrong = len(checkers) > 0, len(checkers) > 0
		for _, checker := range checkers {
			if !misspelt(checker.object, word) {
				found.wrong = false
			}
		}
		for _, checker := range checkers {
			for _, guess := range spellingGuesses(checker.object, word) {
				if len(found.guesses) < maxSpellingGuesses && !slices.Contains(found.guesses, guess) {
					found.guesses = append(found.guesses, guess)
				}
			}
		}
	})
	return found
}

// learnSpelling adds a word to Windows' dictionary, for the first language
// the person reads that is written in its letters.
func learnSpelling(word string) {
	onSpellingThread(func() {
		for _, checker := range makeSpellCheckers() {
			if checker.reads(word) {
				comCall(checker.object, checkerAdd, uintptr(unsafe.Pointer(wideText(word))))
				return
			}
		}
	})
}
