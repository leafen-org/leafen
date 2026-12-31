package app

import (
	"fmt"
	"os"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/spf13/cobra"
)

// The server starts again on its data to finish what was asked of it — a
// restore, a standby taking over (replica_standby.go): its next start moves
// the data put together beside it in. A program that runs the server inside
// it (the desktop and phone apps) starts that server again itself, on the
// same data, and the program goes on; any other server starts its program
// anew on the same command line (restartProcess). Through PocketBase's own
// Restart, the desktop app on a Mac started over as a whole, and a server on
// Windows, which Restart refuses, stopped at its takeover's "starting again"
// with neither it nor the old primary taking changes until a person started
// it again (the Windows VM, 2026-12-06).
//
// The server ends once. A stop — a signal, `docker stop`, Ctrl-C, the
// desktop app quitting — and a start again each end it, and whichever began
// first ends it alone. A start again asked as the server stops gives way:
// the stop goes on, and the next start finishes what waits, which is kept
// for it. A stop that comes as the server stops to start again waits for
// that end to choose, once its parts have stopped and its data closed, right
// before the program would start anew (serverRestartGoesOn): the server then
// stops rather than start again. Both at once, a server stopped
// within the second after a restore was asked started again in place as it
// stopped, its stop's last writes cut short, and finished the restore and
// went on running (2026-12-17).
//
// The command the server runs by ends too as the server stops to start
// again: PocketBase has it wait three seconds after the listener closed, for
// the program to start anew meanwhile, and a command that returns is an end
// like a stop. A server whose data took longer than that to close took its
// own command's end for a stop, and stayed stopped with a restore or a
// takeover half done until a person started it (2026-12-30: one of three
// restores undone on a NAS). The command waits for the start again instead
// (servesUntilRestarted).

// serverRestartStoreKey keeps the way a program starts its server again.
const serverRestartStoreKey = "leafen.serverRestart"

// serverEndingStoreKey keeps how the server's one end goes (serverEnding).
const serverEndingStoreKey = "leafen.serverEnding"

// serverEndingWait is the longest a stop waits for the end begun before it,
// whose parts each stop within their own time.
const serverEndingWait = 30 * time.Second

// serverRestartWait is the longest the server's command waits for its start
// again: its data may take long to close on a slow or busy disk. Past it the
// program ends, for whatever keeps it running to start it.
const serverRestartWait = 5 * time.Minute

// serverEnding is how the server's one end goes.
type serverEnding struct {
	mu sync.Mutex
	// restarting: the first end is a start again.
	restarting bool
	// stopAsked: a stop came as the server ended already.
	stopAsked bool
	// restarts: the first end is a start again that chose to go on.
	restarts bool
	// decided closes once the first end has chosen whether it goes on — a
	// stop as it begins, a start again right before the program would start
	// anew; restartReturned once a start again returns.
	decided, restartReturned chan struct{}
	decideOnce, returnOnce   sync.Once
}

func serverEndingOf(app core.App) *serverEnding {
	ending, _ := app.Store().GetOrSet(serverEndingStoreKey, func() any {
		return &serverEnding{decided: make(chan struct{}), restartReturned: make(chan struct{})}
	}).(*serverEnding)
	return ending
}

// RestartsWith has a program that runs the server inside it start it again
// by restart, which returns once the new server answers.
func RestartsWith(pb core.App, restart func() error) {
	pb.Store().Set(serverRestartStoreKey, restart)
}

// restartServer starts the server again on its data: the program's own way
// where it gave one, else its program anew. Asked as the server stops, it
// gives way to the stop.
func restartServer(app core.App) error {
	if serverStopping(app) {
		app.Logger().Info("the server is stopping, so it doesn't start again; its next start finishes what waits")
		return nil
	}
	ending := serverEndingOf(app)
	defer ending.returnOnce.Do(func() { close(ending.restartReturned) })
	if restart, ok := app.Store().Get(serverRestartStoreKey).(func() error); ok && restart != nil {
		return restart()
	}
	return restartProcess(app)
}

// serverEndBegins marks the server stopping (server_stopping.go) and says
// whether this end is the first, which stops its parts (app.go
// leafenProductShutdown); false for one that comes as it ends already.
func serverEndBegins(event *core.TerminateEvent) bool {
	if !markServerStopping(event.App) {
		return false
	}
	ending := serverEndingOf(event.App)
	if event.IsRestart {
		ending.mu.Lock()
		ending.restarting = true
		ending.mu.Unlock()
		return true
	}
	ending.decideOnce.Do(func() { close(ending.decided) })
	return true
}

// servesUntilRestarted has the command the server runs by end, once the
// server stops to start again, only after that start again: it replaces the
// program, or returns.
func servesUntilRestarted(app core.App, serve *cobra.Command) *cobra.Command {
	run := serve.RunE
	serve.RunE = func(command *cobra.Command, args []string) error {
		err := run(command, args)
		ending := serverEndingOf(app)
		ending.mu.Lock()
		restarting := ending.restarting
		ending.mu.Unlock()
		if restarting {
			wait := time.NewTimer(serverRestartWait)
			defer wait.Stop()
			select {
			case <-ending.restartReturned:
			case <-wait.C:
			}
		}
		return err
	}
	return serve
}

// serverRestartGoesOn says, once the server's parts have stopped and its data
// closed, whether its start again starts the program anew (restartProcess): not
// where a stop came meanwhile, which then ends the program.
func serverRestartGoesOn(event *core.TerminateEvent) bool {
	ending := serverEndingOf(event.App)
	ending.mu.Lock()
	goesOn := !ending.stopAsked
	ending.restarts = goesOn
	ending.mu.Unlock()
	ending.decideOnce.Do(func() { close(ending.decided) })
	if !goesOn {
		// Said where the server's output goes: its log closed with its data.
		fmt.Fprintln(os.Stderr, "leafen: stopped as it started again, so it stops; its next start finishes what waits")
	}
	return goesOn
}

// serverEndingAlready answers an end that comes as the server ends already:
// a start again gives way; a stop waits for the first end to choose and,
// where that one starts again, for it, and then goes on — on Windows, the
// server whose program started anew beside it is stopped so as its command
// ends (server_restart_windows.go).
func serverEndingAlready(event *core.TerminateEvent) error {
	if event.IsRestart {
		return nil
	}
	ending := serverEndingOf(event.App)
	ending.mu.Lock()
	ending.stopAsked = true
	ending.mu.Unlock()
	wait := time.NewTimer(serverEndingWait)
	defer wait.Stop()
	select {
	case <-ending.decided:
	case <-wait.C:
		return event.Next()
	}
	ending.mu.Lock()
	restarts := ending.restarts
	ending.mu.Unlock()
	if restarts {
		select {
		case <-ending.restartReturned:
		case <-wait.C:
		}
	}
	return event.Next()
}
