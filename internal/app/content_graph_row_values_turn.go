package app

import (
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The values of a row of one of the page's databases can take their turn
// among the page's changes (content_graph_in_turn.go, rowValues), as the
// row's values route takes them and under the same ID, so a write sent by
// that route too is taken once. A value typed in a table's cell goes by that
// route, and the value ⌘Z takes it back to, or the row's making before it,
// by the content route: in two requests as the page goes, the server took
// the value taken back first and the letter over it, or held the one made
// first alone until the page was opened again in that browser.

// takeRowValuesTurn takes inTurn[turn], which writes a row's values, as one
// write of the row's values route; refused, the request is answered already,
// with answer. The row is one of the page's databases': whoever may write by
// this route — a key held to some pages — is held to the page it names.
func (p *pocketBaseYgoPersistence) takeRowValuesTurn(
	event *core.RequestEvent, userID, pageID string, change graphMutationTurn, turn int,
) (receipt graphMutationReceipt, refused bool, answer error) {
	rowID, write := strings.TrimSpace(change.RowValues.RowID), databaseRowPageValuesInput{
		MutationID: strings.TrimSpace(change.MutationID), Values: change.RowValues.Values, Expected: change.RowValues.Expected, Options: change.RowValues.Options,
	}
	authority, _, err := databaseRowPageMutationAuthorization(event.App, userID, rowID, permissionWorkspaceWrite)
	if err == nil && authority.ContainerPageID != pageID {
		err = refuse(errDatabaseRowPageValuesInvalid, "rowId %q is no row of this page's databases", rowID)
	}
	if err == nil && len(write.MutationID) > 128 {
		err = refuse(errDatabaseRowPageValuesInvalid, "the change's mutationId is over 128 bytes")
	}
	if err == nil {
		receipt, err = takeDatabaseRowValuesWrite(p, event, userID, rowID, authority, write, func(txApp core.App, asRead bool) (contentGraphMutationPreparation, error) {
			return databaseRowValuesChange(txApp, userID, rowID, write.Values, write.Expected, write.Options, asRead)
		})
	}
	if err != nil {
		return receipt, true, databaseRowValuesWriteError(event, userID, rowID, err, fmt.Sprintf("inTurn[%d].rowValues.", turn))
	}
	receipt.MutationID = write.MutationID
	return receipt, false, nil
}
