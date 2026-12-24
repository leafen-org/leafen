package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// A move of any size goes, as one move: a request is held to
// blockMoveMaxBodyBytes, and a move larger than that — the blocks of a long
// page chosen whole, lines made pages with their words — goes as its
// request's JSON in parts (`text`, in order from part 0), each sent to
// move/parts under the move's request ID, and then the move naming only that
// ID and how many parts there were (`parts`). The move is the request its
// parts make, taken in as any other: all its blocks or, refused, none. Parts
// do nothing till then — left before the move was sent, nothing moved — and
// those no move took go an hour on (sweepBlockMoveParts). Before, a move of
// 1,000 blocks or more, or one past 1 MiB, was refused whole with no reason
// said, where a block each had gone as its own request.

const (
	blockMovePartsTable = "leafen_block_move_parts"
	// How long parts no move took are kept.
	blockMovePartsKept = time.Hour
)

// errBlockMovePartsMissing is a move naming parts that are not all there,
// gone an hour on or never sent: its parts are to be sent again.
var errBlockMovePartsMissing = &blockMoveFailure{code: errorCodeBlockMovePartsMissing}

func registerBlockMovePartRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+blockMovePartSendPath, sendBlockMovePart).Bind(blockMoveBodyLimit())
	// Parts no move took go an hour on, looked at the start and every hour,
	// behind both and stopped with the server (server_background.go).
	sweep := func() {
		serverBackgroundOf(event.App).run("block move parts", func(context.Context) {
			if err := sweepBlockMoveParts(event.App, time.Now().UTC()); err != nil {
				event.App.Logger().Warn("block moves: couldn't let go of parts no move took", "error", err)
			}
		})
	}
	sweep()
	event.App.Cron().MustAdd("leafenBlockMoveParts", "41 * * * *", sweep)
}

// blockMoveBodyLimit holds a move's request, and a part's, to one request's
// bytes, and says past them how a larger move goes, where the server's own
// limit answered only that the request was too large — by its length or as
// it was read alike.
func blockMoveBodyLimit() *hook.Handler[*core.RequestEvent] {
	return bodyLimitRefusing(blockMoveMaxBodyBytes, func(event *core.RequestEvent) error {
		return apiError(event, http.StatusRequestEntityTooLarge, errorCodeBlockMoveInvalid, fmt.Sprintf(
			"A block move's request is at most %d bytes: a larger move goes as its request's JSON in parts of at most that size "+
				"(POST %s with requestId, part from 0, and text), then as the move with only its requestId and parts.",
			blockMoveMaxBodyBytes, apiRoot+blockMovePartSendPath))
	})
}

// sendBlockMovePart keeps a part of a move's request, from a person who may
// change the page it leaves; sent again, the part is replaced.
func sendBlockMovePart(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	sourcePageID := strings.TrimSpace(event.Request.PathValue("sourcePageId"))
	blockID := strings.TrimSpace(event.Request.PathValue("blockId"))
	input := blockMovePartInput{}
	if err := event.BindBody(&input); err != nil {
		return blockMoveError(event, bodyRefusal(errBlockMoveInvalid, "part of a block move", err), "bind-part")
	}
	input.RequestID = strings.TrimSpace(input.RequestID)
	if sourcePageID == "" || blockID == "" || input.RequestID == "" || input.Part < 0 || input.Text == "" ||
		len([]rune(input.RequestID)) > maxBlockMoveRequestIDRunes ||
		len(sourcePageID) > maxWorkspacePermissionIdentifierLength || len(blockID) > maxGraphBlockIdentifierLength {
		return blockMoveError(event, blockMoveRefused("%s", blockMovePartProblem(sourcePageID, blockID, input)), "validate-part")
	}
	if _, err := authorizePageBody(event.App, user.Id, sourcePageID, permissionWorkspaceWrite); err != nil {
		return blockMoveError(event, err, "authorize-part")
	}
	if _, err := event.App.DB().NewQuery(`
		INSERT INTO {{leafen_block_move_parts}}
			([[actor_id]],[[request_id]],[[part]],[[source_page_id]],[[block_id]],[[text]],[[created_at]])
		VALUES ({:actor},{:request},{:part},{:page},{:block},{:text},{:now})
		ON CONFLICT([[actor_id]],[[request_id]],[[part]]) DO UPDATE SET
			[[source_page_id]]=excluded.[[source_page_id]],[[block_id]]=excluded.[[block_id]],
			[[text]]=excluded.[[text]],[[created_at]]=excluded.[[created_at]]
	`).Bind(dbx.Params{
		"actor": user.Id, "request": input.RequestID, "part": input.Part, "page": sourcePageID,
		"block": blockID, "text": input.Text, "now": time.Now().UTC().UnixMilli(),
	}).Execute(); err != nil {
		return blockMoveError(event, err, "keep-part")
	}
	return event.JSON(http.StatusAccepted, map[string]any{"requestId": input.RequestID, "part": input.Part})
}

// blockMoveInputOfParts is the move a request naming its parts makes: their
// texts in order, read as a move's request under the same request ID.
func blockMoveInputOfParts(app core.App, actorID, sourcePageID, blockID string, input blockMoveInput) (blockMoveInput, error) {
	if input.Parts < 0 || input.RequestID == "" {
		return input, blockMoveRefused("parts is how many parts the request was sent in, 1 or more, with the requestId they were sent under")
	}
	parts := []struct {
		Part int    `db:"part"`
		Text string `db:"text"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[part]],[[text]] FROM {{leafen_block_move_parts}}
		WHERE [[actor_id]]={:actor} AND [[request_id]]={:request}
			AND [[source_page_id]]={:page} AND [[block_id]]={:block} AND [[part]] < {:parts}
		ORDER BY [[part]]
	`).Bind(dbx.Params{
		"actor": actorID, "request": input.RequestID, "page": sourcePageID, "block": blockID, "parts": input.Parts,
	}).All(&parts); err != nil {
		return input, err
	}
	// Each part once, numbered from 0: all of them are there when as many are.
	if len(parts) < input.Parts {
		return input, errBlockMovePartsMissing
	}
	text := strings.Builder{}
	for _, part := range parts {
		text.WriteString(part.Text)
	}
	whole := blockMoveInput{}
	if json.Unmarshal([]byte(text.String()), &whole) != nil ||
		strings.TrimSpace(whole.RequestID) != input.RequestID || whole.Parts != 0 {
		return input, blockMoveRefused("the parts joined in their order are one block move's request in JSON, with the same requestId and no parts")
	}
	whole.RequestID = input.RequestID
	return whole, nil
}

// forgetBlockMoveParts lets a move's parts go once the move has been asked:
// taken in, it is answered by its job when asked again; refused, it is not.
func forgetBlockMoveParts(app core.App, actorID, requestID string) {
	if _, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_block_move_parts}} WHERE [[actor_id]]={:actor} AND [[request_id]]={:request}
	`).Bind(dbx.Params{"actor": actorID, "request": requestID}).Execute(); err != nil {
		app.Logger().Warn("block moves: couldn't let go of a move's parts", "error", err)
	}
}

// sweepBlockMoveParts lets go of parts no move took within blockMovePartsKept.
func sweepBlockMoveParts(app core.App, now time.Time) error {
	_, err := app.DB().NewQuery(`DELETE FROM {{leafen_block_move_parts}} WHERE [[created_at]] < {:before}`).
		Bind(dbx.Params{"before": now.Add(-blockMovePartsKept).UnixMilli()}).Execute()
	return err
}
