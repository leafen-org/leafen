package platform

import (
	"context"
	"errors"
)

// A run may end before what it asked for does: its own time is up, or it is
// cut off, as whoever asked for it closes the screen or the server stops. A
// worker that goes on for a moment is told which of the two it was, so that
// no one looks for a slow statement or a server that is down where there was
// none. Only the words say it: the reason's name an app goes by is the one it
// was before the two were told apart.

// ended is how a run ended, and when ("during the statement"), "" for one that
// goes on. One whose time is up ends by its deadline (appengine's Child.Run).
func ended(ctx context.Context, when string) string {
	switch err := ctx.Err(); {
	case err == nil:
		return ""
	case errors.Is(err, context.DeadlineExceeded):
		return "the run's time was up " + when
	}
	return "the run was cut off " + when + ": whoever asked for it went away, or the server is stopping"
}

// cutShort is a host function's error as its worker is told it: where the run
// ended meanwhile, and nothing else is known to have stood in the way, that it
// did; and where its time was up, what it still waited for.
func cutShort(ctx context.Context, host string, err error) error {
	words, no := ended(ctx, "during "+host), (*hostNo)(nil)
	switch named := errors.As(err, &no); {
	case words == "" || named && (no.Reason != reasonFailed || no.Cause != ""):
		return err
	case !named:
		return saysNo(reasonFailed, "%s", words)
	}
	told := *no
	if told.Message = words; errors.Is(ctx.Err(), context.DeadlineExceeded) {
		told.Message += " (" + no.Message + ")"
	}
	return &told
}

// outOfTurn is a call whose turn at the app's data didn't come while its run lasted.
func outOfTurn(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errDataBusy
	}
	return failure(failedBusy, "%s", ended(ctx, "as it waited for the app's data"))
}
