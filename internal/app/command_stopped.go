package app

import (
	"context"
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/routine"
	"github.com/spf13/cobra"

	"leafen.org/leafen/internal/commandline"
)

// A command stopped before it was done: Ctrl-C, or the SIGTERM a time limit
// sends. PocketBase took the signal, ended the program at once and said all
// went well: a nightly `leafen backup` past its time limit made no backup,
// ended with code 0, and left what it had copied in the data folder. So a
// stopped command fails — but `serve`, for which a stop is its end — and one
// that makes something large on its way (clearsWhenStopped) first stops its
// work and takes away what it had made. One that was done by then went well.
// A second signal ends the program at once.

// errCommandStopped is a command stopped before it was done.
var errCommandStopped = errors.New("stopped before it was done")

const clearsWhenStoppedAnnotation = "leafenClearsWhenStopped"

// clearsWhenStopped marks a command that ends soon after its context does and
// takes away what it had made: a stop waits for it.
func clearsWhenStopped(command *cobra.Command) *cobra.Command {
	if command.Annotations == nil {
		command.Annotations = map[string]string{}
	}
	command.Annotations[clearsWhenStoppedAnnotation] = "true"
	return command
}

// followCommandStop has command, about to run after the server's start, told
// of the signal PocketBase takes, and gives what its end is, from what
// PocketBase made of it.
func followCommandStop(pb *pocketbase.PocketBase, command *cobra.Command) func(error) error {
	run := command.RunE
	if run == nil {
		return func(err error) error { return err }
	}
	ctx, stop := context.WithCancel(context.Background())
	started, ended := make(chan struct{}), make(chan struct{})
	// How the command ended, as it says itself.
	said := errCommandStopped
	command.RunE = func(command *cobra.Command, args []string) error {
		close(started)
		defer close(ended)
		command.SetContext(ctx)
		said = run(command, args)
		// Stopped, it was typed right: cobra needn't say how to type it.
		command.SilenceUsage = command.SilenceUsage || ctx.Err() != nil
		return said
	}
	stopped := false
	pb.OnTerminate().Bind(&hook.Handler[*core.TerminateEvent]{
		// Before the product lets its databases go (leafenProductShutdown).
		Id: "leafenCommandStopped", Priority: -20000,
		Func: func(event *core.TerminateEvent) error {
			select {
			case <-started:
			default:
				// It never ran: its help, or a line it doesn't read.
				return event.Next()
			}
			select {
			case <-ended:
				return event.Next()
			default:
			}
			stopped = true
			stop()
			if command.Annotations[clearsWhenStoppedAnnotation] != "" {
				<-ended
			}
			return event.Next()
		},
	})
	return func(err error) error {
		if !stopped {
			return err
		}
		select {
		case <-ended:
			if !errors.Is(said, context.Canceled) {
				return errors.Join(said, err)
			}
		default:
		}
		return errors.Join(fmt.Errorf("%s was %w", command.CommandPath(), errCommandStopped), err)
	}
}

// endOnConsoleStop has PocketBase's run of command, about to run after the
// server's start, end at a stop its signals don't bring
// (commandline.FollowStop) as it does at one they do: PocketBase goes on as
// if the command were over, its cleanups and what followCommandStop does
// after them the same.
func endOnConsoleStop(command *cobra.Command) {
	run := command.RunE
	if run == nil {
		return
	}
	command.RunE = func(command *cobra.Command, args []string) error {
		stopped, leave := commandline.FollowStop()
		defer leave()
		ended := make(chan error, 1)
		go func() { ended <- routine.SafeWrap(func() error { return run(command, args) })() }()
		select {
		case err := <-ended:
			return err
		case <-stopped:
			return nil
		}
	}
}

// runFollowingStop runs the command line of a command that clears what it
// made when stopped, where no server's start takes the signal.
func runFollowingStop(root *cobra.Command) error {
	ctx, release := commandline.StopContext(context.Background())
	defer release()
	// A second signal ends the program at once.
	context.AfterFunc(ctx, release)
	return root.ExecuteContext(ctx)
}

// commandStoppedSaid is why a command failed, or that it was stopped and what
// that left.
func commandStoppedSaid(ctx context.Context, err error, left string) error {
	switch {
	case err == nil || ctx.Err() == nil:
		return err
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("%w, so %s", errCommandStopped, left)
	}
	return fmt.Errorf("%w, so %s: %w", errCommandStopped, left, err)
}
