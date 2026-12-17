package app

import (
	"encoding/base64"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A block moved or copied on the server leaves with the text the server has
// stored, and what was typed a moment before may still be on its way there
// over the page's socket (2026-11-05: a line moved a second after typing it
// lost the words, and one a second after clearing its words brought them back).
// The client names what its copy of the page holds; this answers once the stored
// text holds all of it. What the page's open room took and hasn't stored yet —
// it gathers typing for 2–10 s before it stores it — it stores at once, as a
// change of the page's blocks does (storeRoomTypingAhead): left to the room, a
// line put in another page right after it was typed waited 1.5–2 s for its
// words to be stored before it went (2026-11-30, NAS-class server), where the
// change that made it a page there first had stored them with it.
const (
	pageTextStoredPath    = "/pages/{id}/text-stored"
	pageTextStoredWait    = 15 * time.Second
	pageTextStoredMaxPoll = 500 * time.Millisecond
)

func registerPageTextStoredRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+pageTextStoredPath, waitForPageTextStored)
}

// pageTextStateProblem is why what a client says its copy of the page holds
// can't be read.
const pageTextStateProblem = "state is a Yjs snapshot of the page's document, encoded (encodeSnapshot), in base64"

func waitForPageTextStored(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("id"))
	if _, err := authorizePage(event.App, user.Id, pageID, permissionWorkspaceRead); err != nil {
		return writeGraphError(event, refusedUnlessStorage(graphNotFoundError(), err), "read", errorCodeGraphReadFailed, "Could not read the page.")
	}
	input := struct {
		State string `json:"state"`
	}{}
	_ = event.BindBody(&input)
	if input.State == "" {
		return refuseMissingInput(event, errorCodeInvalidInput, "state", "the page's text state as the screen's editor holds it, in base64.")
	}
	raw, err := base64.StdEncoding.DecodeString(input.State)
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the page's state.", pageTextStateProblem))
	}
	snapshot, err := crdt.DecodeSnapshot(raw)
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the page's state.", pageTextStateProblem))
	}
	held, err := textHeldBySnapshot(snapshot)
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the page's state.", pageTextStateProblem))
	}
	deadline := time.Now().Add(pageTextStoredWait)
	for poll, first := 50*time.Millisecond, true; ; poll, first = min(poll*2, pageTextStoredMaxPoll), false {
		// Read from what the stored text holds, kept up to date with each
		// update stored (collaboration_stored_text_summary.go).
		stored := false
		if err := withStoredTextSummary(event.App, pageID, func(summary *storedTextHeld) error {
			stored = summary.holds(held)
			return nil
		}); err != nil {
			return writeGraphError(event, err, "read", errorCodeGraphReadFailed, "Could not read the page.")
		}
		if !stored && first {
			storeRoomTypingAhead(event.Request.Context(), event.App, pageID)
			continue
		}
		if stored || time.Now().After(deadline) {
			event.Response.Header().Set("Cache-Control", "no-store")
			return event.JSON(http.StatusOK, map[string]bool{"stored": stored})
		}
		select {
		case <-event.Request.Context().Done():
			return event.Request.Context().Err()
		case <-time.After(poll):
		}
	}
}
