package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A form's save that comes again under its ID is known by what it asks — the
// form as its builder has it and the one its changes were made on — never by
// the view it became, which others' changes of the form since are part of.
// A page going sends its unanswered saves once more, in the order made. Known
// by the view, one the server had taken, another person's change after it, was
// another change under the same ID: refused, it stopped the builder's next
// save behind it, which waited on that device until Leafen was opened again in
// that browser. Known by what it asks, it is answered as taken with the form
// as it is now, however late it lands, and writes nothing over what came after
// it.

// formSaveRequestHash is the request hash a form's save is known by.
func formSaveRequestHash(input formConfigureRequest) (string, error) {
	input.Action, input.MutationID = "", ""
	asked, err := json.Marshal(input)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(append([]byte("form-save\x00"), asked...))
	return hex.EncodeToString(digest[:]), nil
}

// formSaveTaken says whether the page took this save before under its ID. One
// that joins words was taken as its builder made it again on the form's by
// then (errFormWordsChanged), and its first making, sent again with that
// answer lost, is another change under the ID: joined again, its words stood
// there twice.
func formSaveTaken(app core.App, principalID string, input formConfigureRequest, asked string) (bool, error) {
	authorization, err := authorizePageBody(app, principalID, input.PageID, permissionWorkspaceWrite)
	if isPermissionDenied(err) {
		return false, errFormNotFound
	}
	if err != nil {
		return false, err
	}
	stored, found, err := storedGraphMutationRequestHash(app, authorization.Workspace.OwnerID, input.PageID, input.MutationID)
	if err == nil && found && stored != asked && input.Base != nil && input.Base.JoinsWords {
		return false, graphConflictError(errorCodeGraphMutationIDReused, "This ID was used for a different content change.")
	}
	return found && stored == asked, err
}

// formSaveTries is how many times a save is written over a form that changed
// between its read and its write.
const formSaveTries = 4

// configureForm saves a form for its builder. One with the form its changes
// were made on is made over the form as it is now, so a change that got in
// between its read and its write has it read again: refused then, the saves a
// page going sent behind it stopped with it, until Leafen was opened again in
// that browser.
func configureForm(
	ctx context.Context, persistence *pocketBaseYgoPersistence, app core.App, principalID string, input formConfigureRequest,
) (formConfigureResponse, error) {
	input, err := normalizeFormConfigureRequest(input)
	if err != nil {
		return formConfigureResponse{}, err
	}
	asked, err := formSaveRequestHash(input)
	if err != nil {
		return formConfigureResponse{}, err
	}
	for tries := 1; ; tries++ {
		taken, err := formSaveTaken(app, principalID, input, asked)
		if err != nil {
			return formConfigureResponse{}, err
		}
		if taken {
			result, err := readConfiguredForm(app, principalID, input.PageID, input.ViewID)
			result.Replayed = true
			return result, err
		}
		result, err := writeFormSave(ctx, persistence, app, principalID, input, asked)
		if !errors.Is(err, errFormConflict) || input.Base == nil || tries == formSaveTries {
			return result, err
		}
	}
}
