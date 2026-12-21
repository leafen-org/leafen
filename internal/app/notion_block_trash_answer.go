package app

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A block sent to the trash through Notion's API (PATCH /v1/blocks/{id}
// with in_trash true, alone or with a change, or DELETE /v1/blocks/{id})
// is answered as a read of it in the trash reads it, as Notion's API
// answers (seen 2026-12-02 through its API, twice, a minute and more after
// the blocks were made: the answer and the read after both last edited at
// the minute it went to the trash, made as before). The trash entry holds
// who sent it there and when (persistRecoverableBlockTrash), which the read
// names as its last edit (notionTrashedBlockObject); the answer had been
// the block as it stood before, last edited as it was then. Taking it back
// out of the trash keeps the block's making the same way
// (block_trash_restore_makers.go).

// serveNotionBlockTrashAnswer answers a block the request sent to the trash:
// as the trash reads it, or, were its entry not found, as captured before.
func serveNotionBlockTrashAnswer(
	event *core.RequestEvent,
	identity notionOAuthBearerIdentity,
	blockID string,
	fileIssuer *notionBlockFileCapabilityIssuer,
	captured map[string]any,
) error {
	if len(captured) == 0 {
		return readNotionBlockTrashAnswer(event, identity, blockID, fileIssuer, captured)
	}
	return answerKeptNotionWrite(event, func() map[string]any {
		captured["in_trash"] = true
		return captured
	}, func() error { return readNotionBlockTrashAnswer(event, identity, blockID, fileIssuer, captured) })
}

func readNotionBlockTrashAnswer(
	event *core.RequestEvent,
	identity notionOAuthBearerIdentity,
	blockID string,
	fileIssuer *notionBlockFileCapabilityIssuer,
	captured map[string]any,
) error {
	read, found, err := loadNotionTrashedBlockRead(event.App, identity, blockID)
	if err != nil {
		return notionRequestNotCompleted(event, err)
	}
	if !found {
		if len(captured) == 0 {
			return notionRequestNotCompleted(event, nil)
		}
		captured["in_trash"] = true
		return event.JSON(http.StatusOK, captured)
	}
	answer, err := notionTrashedBlockObject(event.App, read, fileIssuer)
	if err != nil {
		return notionBlockProjectionError(event, err)
	}
	return event.JSON(http.StatusOK, answer)
}
