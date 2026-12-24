// Package tryapps is what a server started to try apps on keeps apart from
// every other: `leafen serve --try-apps`, which `leafen app dev` starts for
// whoever makes an app. There the apps' clock can be put ahead, so what an app
// does tomorrow is seen today, and the server's mail and pushes are kept to be
// read instead of leaving it.
//
// A server is one because it was started as one, and in no other way: nothing
// here is read from a setting, an environment variable or the data folder, and
// nothing a request or an app does turns it on. The folder it works on has a
// mark, which only takes away: a server started to try apps refuses a folder
// without one that holds data, as someone's real data isn't to be tried on;
// and an ordinary server that opens a marked folder makes it an ordinary one,
// letting go of the mail that waited there.
package tryapps

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// MarkName is the mark's file, in the data folder.
const MarkName = ".leafen-tries-apps"

// Flag is what `leafen serve` is started with to try apps.
const Flag = "try-apps"

// MarkPath is the script that marks every page of such a server; the platform answers it.
const MarkPath = "/a/_platform/try/mark.js"

// Usage is what `leafen app try` takes, which asks such a server from another terminal.
const Usage = `app try                          what the app is to do next, and how the clock stands
app try time <+3d | +2h | 2026-12-24T09:00>   put the apps' clock ahead, running all that comes due
app try run <action> ['<input as JSON>'] [--as developer | colleague | guest] [--link <address>] [--allow]
                                 run an action: as a guest, by the app's address or by a link it made
app try sent                     the mail, pushes and notices it sent
app try sent <id>                one of them whole
app try runs                     what ran, what it printed (println), and what failed why
app try language <developer | colleague> <ko, ja, …>   the language one of the made-up people reads`

// mostJumps is how many moves of the clock are remembered, the latest.
const mostJumps = 1000

// mark is what the folder keeps.
type mark struct {
	// Jumps are the moves of the apps' clock, the earliest first: from At on
	// it stood so far ahead of the wall's, in milliseconds.
	Jumps []jump `json:"jumps"`
	// Ended is when an ordinary server first opened the folder, "" before.
	Ended string `json:"ended,omitempty"`
	// LetGo names the parts of the server that let go of what the tries left
	// them, since Ended.
	LetGo []string `json:"letGo,omitempty"`
}

type jump struct {
	At    int64 `json:"at"`
	Ahead int64 `json:"ahead"`
}

// Server is this server, where it was started to try apps.
type Server struct {
	folder string
	ahead  atomic.Int64

	mu    sync.Mutex
	jumps []jump
	// under says the last jump is of the move under way, whose next step it takes in.
	under bool
	sent  []Sent
	count int
	// awaited are what waits for a time on the apps' clock (When).
	awaited map[*awaited]struct{}
}

var (
	here atomic.Pointer[Server]
	left atomic.Pointer[formerly]
)

// Here is this server where it was started to try apps, nil for every other.
func Here() *Server { return here.Load() }

// Now is the time apps go by: the wall's, but on a server started to try apps,
// where it is as far ahead as it was put.
func Now() time.Time {
	if server := here.Load(); server != nil {
		return server.Now()
	}
	return time.Now()
}

// ErrOrdinary is a folder whose data isn't a try's.
var ErrOrdinary = errors.New("the folder holds an ordinary server's data")

// Begin makes this server one to try apps on, for as long as it runs. holds
// says whether the folder has a server's data in it already.
func Begin(folder string, holds bool) error {
	kept, marked, err := read(folder)
	switch {
	case err != nil:
		return err
	case marked && kept.Ended != "", !marked && holds:
		return fmt.Errorf("%w, and --%s is for one of its own: name a new folder with --dir, or start it without --%s", ErrOrdinary, Flag, Flag)
	case !marked:
		if err := write(folder, kept); err != nil {
			return err
		}
	}
	server := &Server{folder: folder, jumps: kept.Jumps}
	if last := len(kept.Jumps); last > 0 {
		server.ahead.Store(kept.Jumps[last-1].Ahead)
	}
	here.Store(server)
	return nil
}

// Ahead is how far ahead of the wall's the apps' clock stands.
func (server *Server) Ahead() time.Duration {
	return time.Duration(server.ahead.Load()) * time.Millisecond
}

// Now is the time on the apps' clock.
func (server *Server) Now() time.Time { return time.Now().Add(server.Ahead()) }

// At is what the apps' clock said at a moment of the wall's.
func (server *Server) At(wall time.Time) time.Time {
	server.mu.Lock()
	defer server.mu.Unlock()
	ahead := int64(0)
	for _, each := range server.jumps {
		if each.At > wall.UnixMilli() {
			break
		}
		ahead = each.Ahead
	}
	return wall.Add(time.Duration(ahead) * time.Millisecond)
}

// Wall is the moment of the wall's at which the apps' clock said a time: for
// one it passed over as it was put ahead, when that was.
func (server *Server) Wall(said time.Time) time.Time {
	server.mu.Lock()
	defer server.mu.Unlock()
	ahead := int64(0)
	for _, each := range server.jumps {
		if said.UnixMilli()-ahead < each.At {
			break
		}
		if said.UnixMilli()-each.Ahead < each.At {
			return time.UnixMilli(each.At)
		}
		ahead = each.Ahead
	}
	return said.Add(-time.Duration(ahead) * time.Millisecond)
}

// MoveTo puts the apps' clock ahead to a time; one it has passed already
// leaves it as it is, as it never goes back. The folder has it first, so a
// server that ends in the middle goes on from there.
func (server *Server) MoveTo(to time.Time) error {
	server.mu.Lock()
	defer server.mu.Unlock()
	now := time.Now()
	ahead := to.Sub(now).Milliseconds()
	if ahead <= server.ahead.Load() {
		return nil
	}
	jumps := slices.Clone(server.jumps)
	if last := len(jumps) - 1; server.under && last >= 0 {
		jumps[last].Ahead = ahead
	} else {
		jumps = append(jumps, jump{At: now.UnixMilli(), Ahead: ahead})
		jumps = jumps[max(0, len(jumps)-mostJumps):]
	}
	if err := write(server.folder, mark{Jumps: jumps}); err != nil {
		return err
	}
	server.jumps, server.under = jumps, true
	server.ahead.Store(ahead)
	for each := range server.awaited {
		each.timer.Reset(each.at.Sub(server.Now()))
	}
	return nil
}

// awaited is something that waits for a time on the apps' clock.
type awaited struct {
	at    time.Time
	timer *time.Timer
}

// When does something once the time apps go by is at, unless stop is called
// first: as that time comes, or as the clock is put past it.
func When(at time.Time, do func()) (stop func()) {
	server := here.Load()
	if server == nil {
		timer := time.AfterFunc(time.Until(at), do)
		return func() { timer.Stop() }
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	each := &awaited{at: at}
	over := func() (first bool) {
		server.mu.Lock()
		defer server.mu.Unlock()
		_, first = server.awaited[each]
		delete(server.awaited, each)
		each.timer.Stop()
		return first
	}
	each.timer = time.AfterFunc(at.Sub(server.Now()), func() {
		if over() {
			do()
		}
	})
	if server.awaited == nil {
		server.awaited = map[*awaited]struct{}{}
	}
	server.awaited[each] = struct{}{}
	return func() { over() }
}

// Moving begins a move of the clock, of as many steps as it takes.
func (server *Server) Moving() {
	server.mu.Lock()
	defer server.mu.Unlock()
	server.under = false
}

// formerly is a folder that was a try's, open to an ordinary server.
type formerly struct {
	folder string
	mu     sync.Mutex
	kept   mark
}

// Leave has an ordinary server that opens a folder of a try's take it over:
// from now on it is an ordinary one's. It says whether it was a try's until now.
func Leave(folder string) (now bool, err error) {
	kept, marked, err := read(folder)
	if err != nil || !marked {
		return false, err
	}
	if now = kept.Ended == ""; now {
		kept.Ended = time.Now().UTC().Format(time.RFC3339)
		if err := write(folder, kept); err != nil {
			return false, err
		}
	}
	left.Store(&formerly{folder: folder, kept: kept})
	return now, nil
}

// LetGo has a part of an ordinary server, by its name, let go once of what the
// tries left in its folder: before it does anything with it, and never again.
// It does nothing for a folder that never was a try's.
func LetGo(part string, do func() error) error {
	folder := left.Load()
	if folder == nil {
		return nil
	}
	folder.mu.Lock()
	defer folder.mu.Unlock()
	if slices.Contains(folder.kept.LetGo, part) {
		return nil
	}
	if err := do(); err != nil {
		return err
	}
	kept := folder.kept
	kept.LetGo = append(slices.Clone(kept.LetGo), part)
	if err := write(folder.folder, kept); err != nil {
		return err
	}
	folder.kept = kept
	return nil
}

func read(folder string) (kept mark, marked bool, err error) {
	raw, err := os.ReadFile(filepath.Join(folder, MarkName))
	if errors.Is(err, fs.ErrNotExist) {
		return mark{}, false, nil
	}
	if err != nil {
		return mark{}, false, err
	}
	if err := json.Unmarshal(raw, &kept); err != nil {
		return mark{}, false, fmt.Errorf("%s doesn't read: %w", filepath.Join(folder, MarkName), err)
	}
	return kept, true, nil
}

// write keeps the mark whole: another file takes its place.
func write(folder string, kept mark) error {
	raw, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(folder, MarkName+"-*")
	if err != nil {
		return err
	}
	_, err = file.Write(raw)
	if err = errors.Join(err, file.Close()); err == nil {
		err = os.Rename(file.Name(), filepath.Join(folder, MarkName))
	}
	if err != nil {
		_ = os.Remove(file.Name())
	}
	return err
}

// Beside has a command that works on the folder of a server apps are tried on
// keep its mail in as that server does. A folder of an ordinary server's is
// left as it is.
func Beside(folder string) error {
	kept, marked, err := read(folder)
	if err != nil || !marked || kept.Ended != "" {
		return err
	}
	server := &Server{folder: folder, jumps: kept.Jumps}
	if last := len(kept.Jumps); last > 0 {
		server.ahead.Store(kept.Jumps[last-1].Ahead)
	}
	here.Store(server)
	return nil
}

// Person is someone made up on a server apps are tried on, and their sign-in.
type Person struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Token    string `json:"token"`
}

// Start is how `leafen app dev` starts one: on the data folder within Folder,
// at Port or a free one. Administrator is who set it up, where it was before.
type Start struct {
	Folder        string
	Port          int
	Administrator Person
}

// Started is one that answers, until Stop.
type Started struct {
	// Address is where it answers, and Log its log's file.
	Address, Log  string
	Administrator Person
	Exited        <-chan error
	Stop          func()
}
