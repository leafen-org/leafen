//go:build (darwin && !ios) || windows

package main

import (
	"context"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The strip's tab bar goes away with the shown page's top bar while one
// writes in the page, and comes back with it, as Notion 7.44.1's tab bar
// (its Windows app, measured by pictures 2026-12-04 with its sidebar open
// and folded): the page puts its chrome away at a key and back as the
// pointer moves (web lib/typingFade.ts) and tells the app each time
// (web lib/desktopTabPage.ts), and the app tells its window's strip while
// that page shows (tab_strip_typing.js). The pointer moving on the strip's
// tabs or buttons brings the strip back by itself, the page's top bar only
// if the pointer is somewhere else than where the page saw it last
// (tab_strip_pointer.js).

// Typing takes whether a tab's page has its chrome away for writing now,
// and when it said so (at, a time of its page's that only grows, a page
// loaded later saying later): calls that pass each other on the way are
// taken in the order the page made them.
func (*WindowTabs) Typing(ctx context.Context, typing bool, at float64) {
	caller, _ := ctx.Value(application.WindowKey).(application.Window)
	if caller == nil {
		return
	}
	onMain(func() {
		frame, tab := desktopTabs.frameOf(caller)
		if frame == nil || tab == nil || tab.window == nil || tab.window.ID() != caller.ID() || at < tab.typedAt {
			return
		}
		tab.typedAt = at
		if tab.typing == typing {
			return
		}
		tab.typing = typing
		if tab == frame.active {
			typeStrip(frame)
		}
	})
}

// typeStrip tells the frame's strip whether its shown tab's page has its
// chrome away for writing, without drawing the strip again: what the
// pointer rests on keeps its card or tip as it was.
func typeStrip(frame *tabFrame) {
	if !frame.adopted || frame.window == nil {
		return
	}
	typing := frame.active != nil && frame.active.typing
	frame.window.ExecJS("window.leafenStripTyping&&leafenStripTyping(" + strconv.FormatBool(typing) + ")")
	// The tab bar's line under the window's buttons too (Windows).
	fadeCaptionLine(frame.window, typing)
}

// untypeStrip brings back the frame's strip, away for writing in its shown
// page, as the pointer moves on its tabs or buttons, whether or not the
// page's top bar comes back with it: Notion's tab bar then stays through
// the next keys, till its page has put its chrome away again after it came
// back (its Windows app, measured by pictures 2026-12-04).
func untypeStrip(frame *tabFrame) {
	if tab := frame.active; tab != nil && tab.typing {
		tab.typing = false
		typeStrip(frame)
	}
}

var (
	// pageKeyAt is when a tab's page last took a key, as it told (Keys), in
	// UnixNano: the keys still reaching a page count as typing
	// (inputRested).
	pageKeyAt atomic.Int64
	// keysToldLate is how late the pages' words of keys have come lately
	// (keysToldLateFor), and keysToldLateAt when that was heard, in
	// UnixNano.
	keysToldLate, keysToldLateAt atomic.Int64
)

// keysToldLateFor is how long a page's word of a key is counted to come late
// once heard so: the words of a busy computer's keys come late together.
const keysToldLateFor = 2 * time.Second

// Keys hears a tab's page take a key typed (web lib/desktopTabPage.ts
// tellKeys): took is when it took its last one and sent when it said so,
// in Unix milliseconds. The word comes through the browser and the window's
// thread, both busy on a busy computer: on the Windows VM (2026-12-07, 52
// keys typed at once after two quick Ctrl+N "새 페이지") a word came about
// 20 ms after it was sent at the median, but one in ten 0.4 s or more
// after, and up to 15 s after while the window's thread was held. Heard as
// they came, the keys looked rested as words still came, and the keyboard
// went to a new page's tab as four keys were on their way to the page it
// left: they reached neither.
func (*WindowTabs) Keys(took, sent float64) {
	now := time.Now()
	at := time.UnixMilli(int64(took))
	if at.After(now) || now.Sub(at) > time.Minute {
		at = now
	}
	for {
		last := pageKeyAt.Load()
		if last >= at.UnixNano() || pageKeyAt.CompareAndSwap(last, at.UnixNano()) {
			break
		}
	}
	late := min(max(now.Sub(time.UnixMilli(int64(sent))), 0), keysStillComingAtMost)
	if late >= time.Duration(keysToldLate.Load()) || now.Sub(time.Unix(0, keysToldLateAt.Load())) > keysToldLateFor {
		keysToldLate.Store(int64(late))
		keysToldLateAt.Store(now.UnixNano())
	}
}

// pageKeysRested says whether no tab's page has taken a key for rest, and
// as long again as the pages' words of keys have come late lately: a word
// still on its way may tell of a key taken since.
func pageKeysRested(rest time.Duration) bool {
	return time.Since(time.Unix(0, pageKeyAt.Load())) >= rest+pageWordsLate()
}

// pageWordsLate is how late the pages' words of keys have come lately, and
// so a page's other words, which come the same way (spareGoneAstray).
func pageWordsLate() time.Duration {
	if time.Since(time.Unix(0, keysToldLateAt.Load())) > keysToldLateFor {
		return 0
	}
	return time.Duration(keysToldLate.Load())
}
