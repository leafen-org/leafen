package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a refused block move or copy says to fix (request_refusal.go): the
// field as the request names it and why, after "Check the block move or copy
// request.".

// blockMoveRefused refuses a block move or copy for the reason given.
func blockMoveRefused(format string, args ...any) error {
	return refuse(errBlockMoveInvalid, format, args...)
}

// refuseMoveTurnsThatLose refuses a move whose own changes turn one of its
// blocks into a kind that loses what the block holds, as a content change of
// the page it leaves is refused (refuseBlockTurnsThatLose). A page turned
// back into its line is the way back of the move that made it a page.
func refuseMoveTurnsThatLose(app core.App, sourcePageID string, operations []graphOperation) error {
	turned := slices.DeleteFunc(slices.Clone(operations), func(operation graphOperation) bool {
		return operation.Block != nil && operation.Block.RestorePageConversion
	})
	err := refuseBlockTurnsThatLose(app, sourcePageID, turned)
	var refusal *graphRequestError
	if errors.As(err, &refusal) {
		return blockMoveRefused("%s", refusal.reason)
	}
	return err
}

const (
	blockMoveArrivalShape = "arrivalChange is the JSON text of a list of content changes, each a moveBlock or an upsertBlock of one of the moved blocks, " +
		"or a deleteBlock of one that gives way to them"
	blockMoveRowsBackShape = "arrivalChange is the JSON text of a list of content changes, each a moveBlock, an upsertBlock (not of a page) or a deleteBlock " +
		"of one of the rows going back to the page as blocks, each row placed once and made once"
	blockMoveDepartureShape = "departureChange is the JSON text of a list of upsertBlock changes, each a link_to_page block to one of the pages arrivalChange makes, one link a page"
	blockMoveRowsShape      = "departureChange is the JSON text of a list of content changes: for each line moved, an upsertBlock of it as a child_page block, " +
		"or that of a new page and a moveBlock of the block into it"
	blockMoveFollowingShape = "followingBlockIds names each block once, blockId not among them, and none inside another of them"
)

// blockMoveRequestProblem is why a block move's own fields can't be used, or
// "".
func blockMoveRequestProblem(sourcePageID, blockID string, input blockMoveInput) string {
	if input.RequestID == "" || len([]rune(input.RequestID)) > maxBlockMoveRequestIDRunes {
		return fmt.Sprintf("requestId is a new id of yours, 1–%d characters, so the same request sent again isn't done twice", maxBlockMoveRequestIDRunes)
	}
	for _, field := range []struct {
		name, value string
		most        int
		required    bool
	}{
		{"the page ID in the path", sourcePageID, maxWorkspacePermissionIdentifierLength, true},
		{"the block ID in the path", blockID, maxGraphBlockIdentifierLength, true},
		{"destinationPageId", input.DestinationPageID, maxWorkspacePermissionIdentifierLength, true},
		{"placeAfter", input.PlaceAfter, maxGraphBlockIdentifierLength, false},
		{"placeParent", input.PlaceParent, maxGraphBlockIdentifierLength, false},
		{"dataSourceId", input.DataSourceID, maxGraphIdentifierLength, false},
		{"checkedPropertyId", input.CheckedPropertyID, maxGraphIdentifierLength, false},
	} {
		if problem := identifierFieldProblem(field.name, field.value, field.most, field.required); problem != "" {
			return problem
		}
	}
	return ""
}

// blockMoveFollowingProblem is why the blocks that go with the move's own
// can't be read.
func blockMoveFollowingProblem(sourcePageID, blockID string, input blockMoveInput) string {
	for index, id := range input.FollowingBlockIDs {
		if problem := identifierFieldProblem(fmt.Sprintf("followingBlockIds[%d]", index), strings.TrimSpace(id), maxGraphBlockIdentifierLength, true); problem != "" {
			return problem
		}
	}
	if len(input.CarriedBlockIDs) > 1+len(input.FollowingBlockIDs) {
		return "carriedBlockIds names those of the blocks copied, the path's or followingBlockIds', whose copies keep their names"
	}
	return blockMoveRequestProblem(sourcePageID, blockID, input)
}

// blockMovePartProblem is why a part of a move's request can't be kept.
func blockMovePartProblem(sourcePageID, blockID string, input blockMovePartInput) string {
	switch {
	case input.Part < 0:
		return fmt.Sprintf("part is the part's number, from 0, not %d", input.Part)
	case input.Text == "":
		return "text is empty: the part's piece of the move's request, as JSON"
	}
	return blockMoveRequestProblem(sourcePageID, blockID, blockMoveInput{RequestID: input.RequestID, DestinationPageID: sourcePageID})
}

// blockMoveOperationProblem is why a move's operation can't be one, or
// another field can't go with it.
func blockMoveOperationProblem(input blockMoveInput) string {
	operation, known := normalizeBlockMoveOperation(input.Operation)
	switch {
	case !known:
		return fmt.Sprintf("operation is %s or %s, not %.80q", blockMoveOperationMove, blockMoveOperationCopy, input.Operation)
	case operation == blockMoveOperationCopy:
		return "dataSourceId, arrivalChange and departureChange go with operation " + blockMoveOperationMove + ", not a copy"
	case input.WithoutContent:
		return "withoutContent goes with operation " + blockMoveOperationCopy
	}
	return ""
}
