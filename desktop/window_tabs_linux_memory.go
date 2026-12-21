//go:build linux && !android

package main

import "C"

import (
	"bufio"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// What the tabs' pages use of a Linux computer's memory, as the kernel counts
// it (/proc). WebKitGTK draws each web view in a process of its own and
// doesn't say which, so the app finds it out as a page has loaded: the
// processes of no known web view are given, in the order WebKit started them,
// to the web views that have none yet, in the order their first pages came.
// WebKit also starts a process ahead of time, and keeps one a page left for
// another site: where there are more than are waited for, those that worked
// the least are such.

// drawnView is a web view of the app's — a tab's, by its id, or a window's
// own — and the process that draws it, 0 for one not known.
type drawnView struct {
	name    string
	site    string
	process int
	// moved: its page went to another site since the last count, which WebKit may draw in another process.
	moved bool
}

var drawnViews struct {
	mu    sync.Mutex
	views []*drawnView
	// left are the processes pages went on from.
	left map[int]bool
}

// leafenViewCame notes a page come in a web view.
//
//export leafenViewCame
func leafenViewCame(name, address *C.char) {
	site := ""
	if parsed, err := url.Parse(C.GoString(address)); err == nil {
		site = parsed.Scheme + "://" + parsed.Hostname()
	}
	drawnViews.mu.Lock()
	defer drawnViews.mu.Unlock()
	called := C.GoString(name)
	for _, view := range drawnViews.views {
		if view.name == called {
			view.moved = view.moved || view.site != site
			view.site = site
			return
		}
	}
	drawnViews.views = append(drawnViews.views, &drawnView{name: called, site: site})
}

// leafenViewGone notes a web view let go of.
//
//export leafenViewGone
func leafenViewGone(name *C.char) {
	drawnViews.mu.Lock()
	defer drawnViews.mu.Unlock()
	called := C.GoString(name)
	drawnViews.views = slices.DeleteFunc(drawnViews.views, func(view *drawnView) bool { return view.name == called })
}

// pageProcess is a process that draws pages: its number, the one WebKit
// counts it by, which goes up with each it starts, and how long it has worked.
type pageProcess struct{ number, started, worked int }

// pageProcesses are the processes WebKit draws this app's pages in, those of
// their name under this one, through the sandbox each is started in, in the
// order they were started.
func pageProcesses() []pageProcess {
	parents, pages := map[int]int{}, []pageProcess{}
	folders, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, path := range folders {
		stat, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		// "123 (a name, which may hold anything) S 1 …"
		text := string(stat)
		open, shut := strings.IndexByte(text, '('), strings.LastIndexByte(text, ')')
		if open < 0 || shut < open {
			continue
		}
		rest := strings.Fields(text[shut+1:])
		number, err := strconv.Atoi(strings.TrimSpace(text[:open]))
		if err != nil || len(rest) < 13 {
			continue
		}
		parents[number], _ = strconv.Atoi(rest[1])
		if text[open+1:shut] == "WebKitWebProces" {
			own, _ := strconv.Atoi(rest[11])
			system, _ := strconv.Atoi(rest[12])
			pages = append(pages, pageProcess{number: number, worked: own + system})
		}
	}
	own, ours := os.Getpid(), []pageProcess{}
	for _, page := range pages {
		for above, steps := parents[page.number], 0; above > 1 && steps < 8; above, steps = parents[above], steps+1 {
			if above == own {
				page.started = webKitCount(page.number)
				ours = append(ours, page)
				break
			}
		}
	}
	slices.SortFunc(ours, func(a, b pageProcess) int { return a.started - b.started })
	return ours
}

// webKitCount is the number WebKit starts a process with, its first argument.
func webKitCount(number int) int {
	line, _ := os.ReadFile("/proc/" + strconv.Itoa(number) + "/cmdline")
	if words := strings.Split(string(line), "\x00"); len(words) > 1 {
		count, _ := strconv.Atoi(words[1])
		return count
	}
	return 0
}

// leafenViewDrawn has the web views whose pages have loaded find their
// processes, off the main thread.
//
//export leafenViewDrawn
func leafenViewDrawn() {
	go func() {
		processes := pageProcesses()
		drawnViews.mu.Lock()
		defer drawnViews.mu.Unlock()
		findDrawnViews(processes)
	}()
}

// findDrawnViews gives the web views of no known process one each of those of
// no known web view, and returns what is left of both where there are fewer
// processes; called with drawnViews held.
func findDrawnViews(processes []pageProcess) (waiting []*drawnView, fresh []pageProcess) {
	runs, known := map[int]bool{}, map[int]bool{}
	for _, process := range processes {
		runs[process.number] = true
	}
	for _, view := range drawnViews.views {
		if !runs[view.process] {
			view.process = 0
		}
		known[view.process] = true
	}
	left := []pageProcess{}
	for _, process := range processes {
		switch {
		case known[process.number]:
		case drawnViews.left[process.number]:
			left = append(left, process)
		default:
			fresh = append(fresh, process)
		}
	}
	for _, view := range drawnViews.views {
		if view.moved && view.process != 0 && len(fresh) > 0 {
			if drawnViews.left == nil {
				drawnViews.left = map[int]bool{}
			}
			drawnViews.left[view.process] = true
			view.process = 0
		}
		view.moved = false
		if view.process == 0 {
			waiting = append(waiting, view)
		}
	}
	// A page may come back to a process one like it left.
	for len(fresh) < len(waiting) && len(left) > 0 {
		last := left[len(left)-1]
		left = left[:len(left)-1]
		delete(drawnViews.left, last.number)
		fresh = append(fresh, last)
	}
	for len(fresh) > len(waiting) {
		least := 0
		for at, process := range fresh {
			if process.worked < fresh[least].worked {
				least = at
			}
		}
		fresh = slices.Delete(fresh, least, least+1)
	}
	if len(fresh) < len(waiting) {
		return waiting, fresh
	}
	for at, view := range waiting {
		view.process = fresh[at].number
	}
	return nil, nil
}

// tabMemory is what each tab's page's process uses, in bytes, by the tab's
// id; where fewer processes are new than web views wait for one, what those
// use is divided between them.
func tabMemory(*application.WebviewWindow) map[string]uint64 {
	processes := pageProcesses()
	drawn, waiting := map[string]int{}, []string{}
	drawnViews.mu.Lock()
	unnamed, fresh := findDrawnViews(processes)
	for _, view := range drawnViews.views {
		if view.process != 0 {
			drawn[view.name] = view.process
		}
	}
	for _, view := range unnamed {
		waiting = append(waiting, view.name)
	}
	drawnViews.mu.Unlock()
	// Read with nothing held: the kernel takes its time to count a large
	// process, and the main thread notes each page that comes meanwhile.
	memory := map[string]uint64{}
	for name, process := range drawn {
		memory[name] = processMemory(process)
	}
	var rest uint64
	for _, process := range fresh {
		rest += processMemory(process.number)
	}
	for _, name := range waiting {
		memory[name] = rest / uint64(len(waiting))
	}
	for name, size := range memory {
		if size == 0 || name == tabRow || strings.HasPrefix(name, windowViewName) {
			delete(memory, name)
		}
	}
	return memory
}

// windowViewName starts the name of a window's own page's web view
// (web_view_linux.c), which no tab's id does.
const windowViewName = "window "

// processMemory is what a process uses alone and its part of what it shares,
// in bytes; what it holds of its own where the kernel doesn't say that. 0 for
// one that ended.
func processMemory(number int) uint64 {
	folder := "/proc/" + strconv.Itoa(number)
	if used := procNumbers(folder+"/smaps_rollup", "Pss:", "SwapPss:"); used > 0 {
		return used
	}
	return procNumbers(folder+"/status", "RssAnon:", "RssShmem:", "VmSwap:")
}

// procNumbers adds up the lines of a file of the kernel's that start with one
// of some names ("MemTotal: 1024 kB"), in bytes.
func procNumbers(path string, names ...string) uint64 {
	file, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer file.Close()
	var sum uint64
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		if fields := strings.Fields(lines.Text()); len(fields) > 1 && slices.Contains(names, fields[0]) {
			number, _ := strconv.ParseUint(fields[1], 10, 64)
			sum += number << 10
		}
	}
	return sum
}

const memoryFile = "/proc/meminfo"

// computerMemory is this computer's, in bytes.
func computerMemory() uint64 { return procNumbers(memoryFile, "MemTotal:") }

// memoryLook is how often the computer's memory left is read.
const memoryLook = 10 * time.Second

// watchMemoryShort tells as the computer runs short of memory — less than a
// twelfth of it left to give — and as it has an eighth again.
func watchMemoryShort(short func(short bool)) {
	go func() {
		runsShort, all := false, computerMemory()
		for {
			left := procNumbers(memoryFile, "MemAvailable:")
			if now := left < all/12 || runsShort && left < all/8; left > 0 && now != runsShort {
				runsShort = now
				short(now)
			}
			time.Sleep(memoryLook)
		}
	}()
}
