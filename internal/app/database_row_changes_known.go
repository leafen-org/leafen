package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A change of a row that comes again under its ID is answered as taken,
// however the row stands when it comes. A page going sends its unanswered
// changes once more, as the server holds the row (asHeld), beside the one on
// its way, and each kept on the device goes again by itself as Leafen next
// opens there, on the row as it reads then. Known by the revision it was sent
// on, the row's going to the trash was then another request under the same ID:
// refused, the ⌘Z behind it was left out with it, and sent again under a new
// ID after the next opening it put the row in the trash for a moment.

// databaseRowsInTrashConflict is the refusal of a page's change for a row of
// it in the trash, told only once the change isn't one taken before the row
// went there; conflict is the one found already, or nil.
func databaseRowsInTrashConflict(txApp core.App, operations []graphOperation, conflict error) (error, error) {
	err := enforceDatabaseRowTrashBoundary(txApp, operations)
	if databaseRowTrashRefused(err) {
		return err, nil
	}
	return conflict, err
}

// databaseRowActionKnownHash is the request hash a row's trash, restore or
// copy is matched with its page's receipt by: what it asks, without the
// revision it was sent on. The receipt's ID names the action, the row, the
// person and their request already (databaseRowPageActionIdentity), and a
// trash or a restore asks nothing else: the receipt under its ID is its own,
// one an earlier build kept by the revision too. A copy asks its place.
func databaseRowActionKnownHash(
	txApp core.App, page pageAuthorization, action, changeID, rowID string, input databaseRowPageActionInput,
) (string, error) {
	asked := input
	asked.ExpectedAuthorityRevision, asked.AsHeld = 0, false
	known := databaseRowPageActionRequestHash(action, rowID, asked)
	stored, found, err := storedGraphMutationRequestHash(txApp, page.Workspace.OwnerID, page.Page.Id, changeID)
	if err != nil || !found || stored == known {
		return known, err
	}
	if action != "duplicate" || stored == databaseRowPageActionRequestHash(action, rowID, input) {
		return stored, nil
	}
	return known, nil
}

// databaseRowValuesChangeID is the ID a write of a row's values is known by
// on the page holding its database.
func databaseRowValuesChangeID(rowID, mutationID string) string {
	return "database-row-values:" + rowID + ":" + strings.TrimSpace(mutationID)
}

// databaseRowWritesTaken answers writes of a row's values sent again, the row
// in the trash by now, as taken when each was: a page going sent a value
// typed and the row's trash behind it. Any not taken, none is answered here
// (false): the row is restored before it is written.
func databaseRowWritesTaken(
	app core.App, principalID, rowID string, writes []databaseRowPageValuesInput,
) (databaseRowPageActionResponse, bool, error) {
	row, err := authorizeDatabaseRowPageInTrash(app, principalID, rowID, permissionWorkspaceWrite)
	if err != nil {
		return databaseRowPageActionResponse{}, false, err
	}
	for _, write := range writes {
		_, found, err := storedGraphMutationRequestHash(app, row.OwnerID, row.ContainerPageID, databaseRowValuesChangeID(rowID, write.MutationID))
		if err != nil || !found {
			return databaseRowPageActionResponse{}, false, err
		}
	}
	return databaseRowPageActionResponse{
		RowID: rowID, ContainerPageID: row.ContainerPageID, AuthorityRevision: row.AuthorityRevision, Duplicate: true,
	}, true, nil
}

// databaseRowCopyMade answers a row's copy asked again, the row in the trash
// by now, as made: a page going sent the copy and the row's trash behind it.
// One not made isn't answered here (false).
func databaseRowCopyMade(
	app core.App, principalID, rowID, copyID, requestID string,
) (databaseRowPageActionResponse, bool, error) {
	source, err := authorizeDatabaseRowPageInTrash(app, principalID, rowID, permissionWorkspaceRead)
	if err != nil {
		return databaseRowPageActionResponse{}, false, err
	}
	_, found, err := storedGraphMutationRequestHash(app, source.OwnerID, source.ContainerPageID,
		databaseRowPageActionIdentity("duplicate", principalID, rowID, requestID))
	if err != nil || !found {
		return databaseRowPageActionResponse{}, false, err
	}
	made, err := authorizeDatabaseRowPageInTrash(app, principalID, copyID, permissionWorkspaceRead)
	if err != nil {
		return databaseRowPageActionResponse{}, false, err
	}
	return databaseRowPageActionResponse{
		RowID: copyID, ContainerPageID: made.ContainerPageID, AuthorityRevision: made.AuthorityRevision, Duplicate: true,
	}, true, nil
}

// databaseRowLookHash is what a row page's icon, cover or style change asks,
// without how it holds to the row as read.
func databaseRowLookHash(rowID string, input databaseRowPagePresentationInput) (string, error) {
	input.ExpectedAuthorityRevision, input.AsHeld, input.MutationID = 0, false, ""
	asked, err := json.Marshal(input)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(append([]byte("database-row-look\x00"+rowID+"\x00"), asked...))
	return hex.EncodeToString(digest[:]), nil
}

// databaseRowLookTaken answers a row page's icon, cover or style change its
// person's device sent before under the same ID as taken, whatever was set
// since: sent again, it would stand over a look set after it. One the server
// doesn't know, or with no ID, isn't answered here (false).
func databaseRowLookTaken(
	txApp core.App, principalID, rowID string, input databaseRowPagePresentationInput,
) (databaseRowPageActionResponse, bool, error) {
	asked, err := databaseRowLookHash(rowID, input)
	if err != nil {
		return databaseRowPageActionResponse{}, false, err
	}
	if taken, err := databaseRowChangeTaken(txApp, principalID, rowID, input.MutationID, asked); err != nil || !taken {
		return databaseRowPageActionResponse{}, false, err
	}
	authority, err := authorizeDatabaseRowPageInTrash(txApp, principalID, rowID, permissionWorkspaceRead)
	if errors.Is(err, errDatabaseRowPageNotFound) {
		authority, err = authorizeDatabaseRowOrTemplatePage(txApp, principalID, rowID, permissionWorkspaceRead)
	}
	if err != nil {
		return databaseRowPageActionResponse{}, false, err
	}
	return databaseRowPageActionResponse{
		RowID: rowID, ContainerPageID: authority.ContainerPageID, AuthorityRevision: authority.AuthorityRevision, Duplicate: true,
	}, true, nil
}

// keepDatabaseRowLookReceipt keeps the receipt of a look taken under its
// device's ID, in the same write, with the row's revision after it.
func keepDatabaseRowLookReceipt(
	txApp core.App, principalID, rowID string, input databaseRowPagePresentationInput, revision int,
) error {
	asked, err := databaseRowLookHash(rowID, input)
	if err != nil {
		return err
	}
	return keepDatabaseRowChangeReceipt(txApp, principalID, rowID, input.MutationID, asked, revision)
}

// databaseRowStateHash is what a change of a row page's lock or archive
// asks, whenever it was made.
func databaseRowStateHash(rowID string, part pageStatePart, on bool) string {
	digest := sha256.Sum256([]byte("database-row-state\x00" + rowID + "\x00" + string(part) + "\x00" + strconv.FormatBool(on)))
	return hex.EncodeToString(digest[:])
}

// databaseRowChangeTaken reports whether the person's device sent a change
// of a row's page that asks the same under this ID before, and it was taken;
// an ID of another change is refused.
func databaseRowChangeTaken(txApp core.App, principalID, rowID, mutationID, asked string) (bool, error) {
	if mutationID == "" {
		return false, nil
	}
	receipts, err := txApp.FindRecordsByFilter(receiptsCollection, "owner = {:owner} && mutation_id = {:mutationId}", "", 1, 0,
		dbx.Params{"owner": principalID, "mutationId": mutationID})
	if err != nil || len(receipts) == 0 {
		return false, err
	}
	if receipts[0].GetString("page") != rowID || receipts[0].GetString("request_hash") != asked {
		return false, errDatabaseRowPageConflict
	}
	return true, nil
}

// keepDatabaseRowChangeReceipt keeps the receipt of a change of a row's page
// taken under its device's ID, with the row's revision after it.
func keepDatabaseRowChangeReceipt(txApp core.App, principalID, rowID, mutationID, asked string, revision int) error {
	if mutationID == "" {
		return nil
	}
	collection, err := txApp.FindCollectionByNameOrId(receiptsCollection)
	if err != nil {
		return err
	}
	receipt := core.NewRecord(collection)
	receipt.Set("owner", principalID)
	receipt.Set("page", rowID)
	receipt.Set("mutation_id", mutationID)
	receipt.Set("request_hash", asked)
	receipt.Set("cursor", max(revision, 1))
	return txApp.Save(receipt)
}

// databaseRowLookIDFits cuts the spaces around a look's ID, and says whether
// a receipt can keep it.
func databaseRowLookIDFits(input *databaseRowPagePresentationInput) bool {
	input.MutationID = strings.TrimSpace(input.MutationID)
	return len(input.MutationID) <= 128
}
