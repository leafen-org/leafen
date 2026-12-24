package app

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// pageMarkdownMovedAttempts is how many times a body change that names no
// version its writer read is planned on the page as it is then, when a
// writer that doesn't wait for the page's turn — a person's edit, a block
// written on its own — saved between its read and its write.
const pageMarkdownMovedAttempts = 5

// replacePageMarkdown writes a change of a page's body, read and planned on
// the body as it is when read (replacePageMarkdownAsRead). Changes of one
// page's body by its Markdown take the page's turn (takePageMarkdownTurn), so
// each is read, planned and written before the next is read: agents adding
// to one log page at once each find the page as the one before left it, and
// every append is kept however many come at once, as Notion takes each
// (2026-11-29: three appends sent at once kept one; 2026-12-01: under load
// six sent at once kept five, when each was planned again at most five
// times). One that names no version its writer read (BaseVersion,
// BasePageCursor, BaseGraphRevision) is the writer's change to the page as it
// is: another writer's change saved between its read and its write has it
// read and planned again, rather than refused as a page changed since it was
// read, which its writer never read. A change named on a version keeps to it.
func (p *pocketBaseYgoPersistence) replacePageMarkdown(
	ctx context.Context,
	app core.App,
	request pageMarkdownReplacement,
) (pageMarkdownReplaced, error) {
	leave, err := takePageMarkdownTurn(ctx, app, request)
	if err != nil {
		return pageMarkdownReplaced{}, err
	}
	defer leave()
	ctx = context.WithValue(ctx, pageMarkdownTurnHeld{}, true)
	asWritten := request.BaseVersion == nil && request.BasePageCursor == nil && request.BaseGraphRevision == nil
	for attempt := 1; ; attempt++ {
		result, err := p.replacePageMarkdownAsRead(ctx, app, request)
		if asWritten && attempt >= pageMarkdownMovedAttempts && pageMarkdownMovedUnder(err) {
			return result, pageMarkdownKeptMoving{err}
		}
		if !asWritten || attempt >= pageMarkdownMovedAttempts || !pageMarkdownMovedUnder(err) || ctx.Err() != nil {
			return result, err
		}
	}
}

// pageMarkdownKeptMoving is a change of a page's body as it is that lost to
// another writer's change of the page on each of its plans: people are
// changing the page right now. Its refusal says so, and to send it again in
// a moment, rather than that the page changed since it was read, which its
// agent had read just before (2026-12-03: an agent read the page again five
// times and was told so each time).
type pageMarkdownKeptMoving struct{ error }

func (moving pageMarkdownKeptMoving) Unwrap() error { return moving.error }

// mcpPageKeptMoving is the MCP's refusal of a change of the page's body as
// it is that kept losing to other changes, or its cursor conflict as it was.
// Either carries what refused it: a page being replaced is said so
// (mcpHeldPageFailure).
func mcpPageKeptMoving(err error) error {
	if !errors.As(err, &pageMarkdownKeptMoving{}) {
		return failedBecause(errMCPCursorConflict, err)
	}
	return failedBecause(fmt.Errorf("%w: the page kept changing while this change was planned on it, %d times over — someone "+
		"is editing it now; nothing was changed. Send the same call again in a few seconds: it reads the page again then, "+
		"with no need to fetch it first", errMCPCursorConflict, pageMarkdownMovedAttempts), err)
}

// pageMarkdownTurnHeld marks a change made inside a page's turn — a synced
// block's original its Markdown writes on another page — which takes no turn
// of its own, so that two pages whose references write each other's
// originals never wait on each other.
type pageMarkdownTurnHeld struct{}

// pageMarkdownTurns holds, by page, the turn its body changes wait for, while
// one waits or writes.
var pageMarkdownTurns = struct {
	sync.Mutex
	pages map[string]*pageMarkdownTurn
}{pages: map[string]*pageMarkdownTurn{}}

type pageMarkdownTurn struct {
	held    chan struct{}
	waiting int
}

// takePageMarkdownTurn waits for the turn of the page a body change writes,
// in the order they come, and gives what ends it; one whose page isn't found
// or allowed, or made inside another's turn, takes none and goes on to say so
// as it would. A change whose request ends while it waits is not made.
func takePageMarkdownTurn(ctx context.Context, app core.App, request pageMarkdownReplacement) (func(), error) {
	if held, _ := ctx.Value(pageMarkdownTurnHeld{}).(bool); held || request.Authorize == nil {
		return func() {}, nil
	}
	current, err := request.Authorize(app)
	// dropped read: unread, the change takes no turn; its own read refuses or fails as itself
	if err != nil || current.Page == nil {
		return func() {}, nil
	}
	pageID := current.Page.Id
	pageMarkdownTurns.Lock()
	turn := pageMarkdownTurns.pages[pageID]
	if turn == nil {
		turn = &pageMarkdownTurn{held: make(chan struct{}, 1)}
		pageMarkdownTurns.pages[pageID] = turn
	}
	turn.waiting++
	pageMarkdownTurns.Unlock()
	leave := func() {
		pageMarkdownTurns.Lock()
		turn.waiting--
		if turn.waiting == 0 {
			delete(pageMarkdownTurns.pages, pageID)
		}
		pageMarkdownTurns.Unlock()
	}
	select {
	case turn.held <- struct{}{}:
		return func() { <-turn.held; leave() }, nil
	case <-ctx.Done():
		leave()
		return nil, ctx.Err()
	}
}

// pageMarkdownMovedUnder is a write refused because the page or its body
// changed after it was read for the change.
func pageMarkdownMovedUnder(err error) bool {
	requestError := &graphRequestError{}
	return errors.As(err, &requestError) &&
		(requestError.code == errorCodeGraphPageCursorConflict || requestError.code == errorCodeGraphRevisionConflict)
}
