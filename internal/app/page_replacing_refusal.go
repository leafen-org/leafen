package app

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page whose content a Markdown replacement holds takes no other change
// until the replacement is done (workspace_import_replace.go), and stays
// open to read: the text it has until then, and the new one from then on, for
// both change in one write (workspace_import_replace_swap.go). It takes away
// every block the page held as it began and puts its own in, so what is
// written into the page meanwhile would go with them:
// a suggestion accepted, a line another page's move brings, words typed. One
// rule says so on every road:
//
//   - Its readers hear it can't be edited nor suggested on for now, and what
//     holds it (pageAcceptsContentEdits, pageAcceptsSuggestions,
//     pageHoldForMember), so a screen showing it takes nothing it would lose,
//     says why, and takes edits again by itself once it is done. Its room, a
//     database item's too, lets no one in (evaluateRoomAccessAs).
//   - A write that meets it is refused as any page an operation holds
//     (page_busy.go): 423 LEAFEN_PAGE_BUSY, "replacing" its cause, which the
//     same write sent again gets past once the replacement ends; the
//     Notion-compatible API says it as a write that met another, 409
//     conflict_error, and an agent's tool as mcpPageReplacing. It is never the
//     server's failure: a road whose error switch doesn't know it, and sends
//     it to its 500, still says it (failureAnswer).
//   - Blocks another page's move or copy brings into it wait for it, as they
//     wait their turn behind another move (block_move_turns.go); blocks of its
//     own don't leave it meanwhile, as they are what is being replaced.
//
// What stands beside its blocks is taken and kept: comments and reactions,
// sub-pages and their own content, a database's items' own bodies, comments
// and look, which go where their database goes.

// pageReplacingError is a change refused while a replacement holds its page.
func pageReplacingError() error {
	return pageBusyError(pageBusyReplacing)
}

// pageReplacingRefused reports whether err is, or carries, a change refused
// while a replacement holds its page.
func pageReplacingRefused(err error) bool {
	return pageHeldRefusal(err) == pageBusyReplacing
}

// pageReplacingAnswer is the answer of a failure whose cause is a change
// refused while a replacement holds its page, or a page not taken whole while
// its text comes in (page_text_coming_in.go): the refusal's; any other keeps
// the route's.
func pageReplacingAnswer(event *core.RequestEvent, status int, code, message string, cause error) (int, string, string) {
	reason := pageHeldRefusal(cause)
	if status < http.StatusInternalServerError || reason != pageBusyReplacing && reason != pageBusyAdding {
		return status, code, message
	}
	if event != nil {
		apiErrorBecause(event, "", reason)
	}
	return http.StatusLocked, errorCodePageBusy, pageBusyMessage(reason)
}

// pageReplacingFor is pageBusyReplacing where a replacement alone keeps the
// person from changing the page or suggesting on it, "" for anyone else: to
// one who reads it alone nothing changes.
func pageReplacingFor(app core.App, principalID, pageID string) string {
	// dropped read: a notice on the page only; unread, the page shows no hold
	if replacing, err := workspaceMarkdownReplacePageLeased(app, pageID, ""); err != nil || !replacing {
		return ""
	}
	// dropped read: a notice on the page only; unread, the page shows no hold
	if apart, err := pageAcceptsSuggestionsApart(app, principalID, pageID); err != nil || !apart {
		return ""
	}
	return pageBusyReplacing
}
