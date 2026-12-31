package app

import (
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A row page's property values are written through the database's page, as
// the database's own edits are, with the row page's authority: someone a
// row page is shared with for editing writes its values without access to
// the rest of the database. Values the database computes are not written,
// and relations only by people who edit the database's page itself, since a
// relation reaches rows the row page's share does not.

const databaseRowPageValuesLimit = 100

var errDatabaseRowPageValuesInvalid = errors.New("database row page values invalid")

var databaseRowPageComputedValueTypes = map[string]bool{
	"formula": true, "rollup": true, "created_time": true, "created_by": true,
	"last_edited_time": true, "last_edited_by": true, "unique_id": true, "button": true,
	"last_visited_time": true, graphValueTypeRelation: true,
}

// databaseRowPageMutationAuthorization authorizes a change to a row through
// the database's page: by that page's role, or else by the row page's own
// share, carrying the page's record for the change's bookkeeping.
func databaseRowPageMutationAuthorization(
	app core.App, principalID, rowID string, requirement permissionRequirement,
) (databaseRowPageAuthority, pageAuthorization, error) {
	authority, err := authorizeDatabaseRowPage(app, principalID, rowID, requirement)
	if err != nil {
		return databaseRowPageAuthority{}, pageAuthorization{}, err
	}
	page, _, err := authorizeRowChange(app, principalID, authority, requirement)
	if isPermissionDenied(err) {
		// Read but not changed: the row is there, only not theirs to change.
		if requirement != permissionWorkspaceRead {
			return databaseRowPageAuthority{}, pageAuthorization{}, errDatabaseRowPageReadOnly
		}
		return databaseRowPageAuthority{}, pageAuthorization{}, errDatabaseRowPageNotFound
	}
	if err != nil {
		return databaseRowPageAuthority{}, pageAuthorization{}, err
	}
	return authority, page, nil
}

// authorizeRowChange authorizes a change of a row whose authority is read —
// its values, or its going to the trash and back — through the database's
// page: by that page's role, or else by the row page's own share
// (byOwnShare), carrying the page's record for the change's bookkeeping. The
// row's own share reaches that row alone: a copy of it, made in the
// database, or a move of it there still takes the database's
// (authorizeRowDatabase), and its sub-items are each their own
// (database_row_trash_by_share.go).
func authorizeRowChange(
	app core.App, principalID string, authority databaseRowPageAuthority, requirement permissionRequirement,
) (page pageAuthorization, byOwnShare bool, err error) {
	page, err = authorizeRowDatabase(app, principalID, authority, requirement)
	if isPermissionDenied(err) {
		byOwnShare = true
		page, err = authorizeDatabaseRowPageGrant(app, principalID, authority, pageAccessRoleForWorkspaceRequirement(requirement))
		if err == nil {
			page.Page, err = app.FindRecordById(pagesCollection, authority.ContainerPageID)
		}
	}
	return page, byOwnShare, err
}

// databaseRowValuesCountRefusal refuses a write of no values, or of too many.
func databaseRowValuesCountRefusal() error {
	return refuse(errDatabaseRowPageValuesInvalid, "values holds 1–%d properties, by property name or ID", databaseRowPageValuesLimit)
}

// planDatabaseRowPageValues checks the values a request writes against the
// row's properties. Its relations are written by whoever may change the row,
// the rows they name being ones the writer may open
// (database_relation_target_authority.go).
func planDatabaseRowPageValues(
	app core.App, writerID string, authority databaseRowPageAuthority, values map[string]graphRowValue,
) (map[string]graphRowValue, error) {
	if len(values) == 0 || len(values) > databaseRowPageValuesLimit {
		return nil, databaseRowValuesCountRefusal()
	}
	properties, err := loadDatabaseRowPageProperties(app, authority, authority.ContainerPageID, authority.DataSourceID)
	if err != nil {
		return nil, err
	}
	// By its property's ID or name (database_row_values_named.go).
	keys, err := newDatabaseRowPropertyKeys(app, writerID, authority, properties)
	if err != nil {
		return nil, err
	}
	if values, err = databaseRowValuesByID(keys, "values", values); err != nil {
		return nil, err
	}
	types, names := make(map[string]string, len(properties)), make(map[string]string, len(properties))
	for _, property := range properties {
		types[property.ID], names[property.ID] = property.Type, property.Name
	}
	planned, sight := make(map[string]graphRowValue, len(values)), newDatabaseValueSight(app, writerID)
	for propertyID, value := range values {
		// One whose value the writer doesn't see is refused before what is wrong
		// with theirs, which would tell its name and type, or its options.
		if shown, err := sight.shows(authority.RowID, propertyID); err != nil {
			return nil, err
		} else if !shown {
			return nil, propertyAccessDeniedError()
		}
		propertyType := types[propertyID]
		value = databaseRowValueTyped(value, propertyType)
		switch {
		case value.Type != propertyType:
			return nil, refuse(errDatabaseRowPageValuesInvalid, "values.%s (column %q).type is %q, the property's type",
				propertyID, names[propertyID], propertyType)
		case databaseRowPageComputedValueTypes[propertyType] && propertyType != graphValueTypeRelation:
			return nil, refuse(errDatabaseRowPageValuesInvalid, "values.%s (column %q) is a %s property, which isn't written here",
				propertyID, names[propertyID], propertyType)
		}
		planned[propertyID] = value
	}
	return planned, nil
}

func writeDatabaseRowPageValues(ygo *pocketBaseYgoPersistence) func(*core.RequestEvent) error {
	return func(event *core.RequestEvent) error {
		user, ok := authenticatedUser(event)
		if !ok {
			return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
		}
		input := databaseRowPageValuesInput{}
		rowID := strings.TrimSpace(event.Request.PathValue("rowId"))
		if err := event.BindBody(&input); err != nil {
			return apiError(event, http.StatusBadRequest, errorCodeDatabaseRowPageInvalid,
				refusalMessage("Check the database row values.", databaseRowPageValuesBodyReason(err)))
		}
		// The server makes one left out (native_api_body_mutation_id.go).
		mutationID := strings.TrimSpace(input.MutationID)
		if rowID == "" || mutationID == "" || len(mutationID) > 128 {
			return apiError(event, http.StatusBadRequest, errorCodeDatabaseRowPageInvalid, refusalMessage("Check the database row values.",
				"mutationId is a new id of yours, 1–128 bytes, so the same change sent again isn't made twice"))
		}
		authority, _, err := databaseRowPageMutationAuthorization(event.App, user.Id, rowID, permissionWorkspaceWrite)
		// A row's writes one after another, each by its own ID (database_row_page_values_in_turn.go).
		writes, reason := databaseRowPageValuesWrites(input)
		if errors.Is(err, errDatabaseRowPageInTrash) && reason == "" {
			// Taken before the row went to the trash and sent again, they are answered as taken (database_row_changes_known.go).
			if taken, found, err := databaseRowWritesTaken(event.App, user.Id, rowID, writes); err != nil {
				return databaseRowPageValuesError(event, err)
			} else if found {
				return event.JSON(http.StatusOK, taken)
			}
		}
		if answered, answer := answerItemWriteRefusal(event, user.Id, rowID, err, "database-row-values"); answered {
			return answer
		}
		if err != nil {
			return databaseRowPageValuesError(event, err)
		}
		if reason != "" {
			return apiError(event, http.StatusBadRequest, errorCodeDatabaseRowPageInvalid, refusalMessage("Check the database row values.", reason))
		}
		var receipt graphMutationReceipt
		for _, input := range writes {
			// The change it becomes, written over the value it was written over when asRead.
			prepare := func(txApp core.App, asRead bool) (contentGraphMutationPreparation, error) {
				if input.RestoreDateCommand != "" {
					if len(input.Values) > 0 || len(input.Options) > 0 {
						return contentGraphMutationPreparation{}, refuse(errDatabaseRowPageValuesInvalid, "restoreDateCommand goes without values or options")
					}
					return contentGraphMutationPreparation{Operations: []graphOperation{{
						Kind:        graphOperationKindRestoreDateCommand,
						DateRestore: &graphDateCommandRestore{MutationID: input.RestoreDateCommand, Forward: input.Redo},
					}}}, nil
				}
				change, err := databaseRowValuesChange(txApp, user.Id, rowID, input.Values, input.Expected, input.Options, asRead)
				return change, err
			}
			receipt, err = takeDatabaseRowValuesWrite(ygo, event, user.Id, rowID, authority, input, prepare)
			if err != nil {
				return databaseRowValuesWriteError(event, user.Id, rowID, err, "")
			}
		}
		current, err := authorizeDatabaseRowPage(event.App, user.Id, rowID, permissionWorkspaceRead)
		if err != nil {
			return databaseRowPageValuesError(event, err)
		}
		return event.JSON(http.StatusOK, databaseRowPageActionResponse{
			RowID: current.RowID, ContainerPageID: current.ContainerPageID, AuthorityRevision: current.AuthorityRevision,
			DateCommand: receipt.DateCommand, Duplicate: receipt.Duplicate,
			DependencyShifts: receipt.DependencyShifts, DependencyShiftTasks: receipt.DependencyShiftTasks,
			DependencyShiftsDenied: receipt.DependencyShiftsDenied,
		})
	}
}

// databaseRowValuesChange is the change a write of a row's values becomes, by
// property name or ID: over what its writer read (expected) when asRead.
func databaseRowValuesChange(
	txApp core.App, userID, rowID string, values, expected map[string]graphRowValue, options map[string][]databaseRowPageNewOption, asRead bool,
) (contentGraphMutationPreparation, error) {
	current, _, err := databaseRowPageMutationAuthorization(txApp, userID, rowID, permissionWorkspaceWrite)
	if err != nil {
		return contentGraphMutationPreparation{}, err
	}
	if len(values) == 0 {
		return contentGraphMutationPreparation{}, databaseRowValuesCountRefusal()
	}
	// A value sent with the one its writer read is written only over
	// that; both, and new options, by property name or ID.
	read := databaseRowPageValuesInput{Expected: expected, Options: options}
	if err := databaseRowPageReadByID(txApp, userID, current, &read); err != nil {
		return contentGraphMutationPreparation{}, err
	}
	if asRead {
		if err := databaseRowValuesAsRead(txApp, userID, current, read.Expected); err != nil {
			return contentGraphMutationPreparation{}, err
		}
	}
	planned, err := planDatabaseRowPageValues(txApp, userID, current, values)
	if err != nil {
		return contentGraphMutationPreparation{}, err
	}
	// The options a value adds come first, so the value names
	// them; a database its own lock holds keeps the options it
	// has, from a row page's editor too (databaseLockedFor),
	// who hears whether they can unlock it (lock_refusal.go).
	operations, err := planDatabaseRowPageNewOptions(txApp, current, read.Options, planned)
	if locked := false; err == nil && len(operations) > 0 {
		if locked, err = databaseRowPageDatabaseLockedFor(txApp, userID, current); err == nil && locked {
			err = databaseLockedRefusal(txApp, userID, current.ContainerPageID)
		}
	}
	if err != nil {
		return contentGraphMutationPreparation{}, err
	}
	written := graphMutationInput{Operations: append(operations, graphOperation{
		Kind: graphOperationKindUpsertRow,
		Row: &graphDatabaseRow{
			ID: current.RowID, DataSourceID: current.DataSourceID,
			SubitemParentID: optionalDatabaseRowParent(current.SubitemParentID),
			Position:        current.Position, Values: planned,
		},
	})}
	// A value written as its writer read it — a title from its
	// rename box or heading, a mention they can't open in marks —
	// keeps the mention as stored, as a graph write does
	// (content_graph_writer_mentions.go).
	if err := restoreGraphWriteAsStored(txApp, userID, &written); err != nil {
		return contentGraphMutationPreparation{}, err
	}
	return contentGraphMutationPreparation{Operations: written.Operations}, nil
}

// takeDatabaseRowValuesWrite takes one write of a row's values, by itself, in
// its turn of a request of the row's (database_row_page_values_in_turn.go) or
// of its page's changes (content_graph_row_values_turn.go), known by its own
// ID; prepare is the change it becomes, over what it expects when asRead.
func takeDatabaseRowValuesWrite(
	ygo *pocketBaseYgoPersistence, event *core.RequestEvent, userID, rowID string, authority databaseRowPageAuthority,
	write databaseRowPageValuesInput, prepare func(txApp core.App, asRead bool) (contentGraphMutationPreparation, error),
) (graphMutationReceipt, error) {
	changeID := databaseRowValuesChangeID(rowID, write.MutationID)
	// Known by what it asks, wherever the row sits when it comes again (database_row_values_request_hash.go).
	requestHash, err := databaseRowValuesRequestHash("row", databaseRowValuesWriteRequest(rowID, write))
	if err != nil {
		return graphMutationReceipt{}, err
	}
	return ygo.applyContentGraphMutationContext(
		event.Request.Context(), userID, authority.ContainerPageID,
		graphMutationInput{MutationID: changeID},
		contentGraphMutationHooks{
			// A locked database page keeps its values.
			EnforcePageLock: true, BesideHeldDatabase: true,
			DateCommandRowID: rowID,
			// Its options checked; an agent's values name options their columns have (database_option_values.go).
			CheckOperations: databaseOptionChangesChecked(event.Get(userKeyAuthorityKey) != nil),
			Authorize: func(txApp core.App) (pageAuthorization, error) {
				current, page, err := databaseRowPageMutationAuthorization(txApp, userID, rowID, permissionWorkspaceWrite)
				if err == nil && current.ContainerPageID != authority.ContainerPageID {
					err = errDatabaseRowPageConflict
				}
				return page, err
			},
			ResolveRequestHash: func(txApp core.App, page pageAuthorization, _ *crdt.Doc) (string, error) {
				return databaseRowValuesKnownHash(txApp, page, changeID, requestHash, func() (contentGraphMutationPreparation, error) {
					return prepare(txApp, false)
				})
			},
			// One taken already is answered by its receipt before this
			// reads the row again, so it is read over the value it was
			// written over only when it is new.
			Prepare: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) (contentGraphMutationPreparation, error) {
				return prepare(txApp, true)
			},
		},
	)
}

// databaseRowValuesWriteError answers one write of a row's values refused:
// the page holding its database in the trash refuses its values as it
// refuses its body. at is the write's place in a request holding others
// ("inTurn[1].rowValues."), which what to fix names; "" for one alone.
func databaseRowValuesWriteError(event *core.RequestEvent, userID, rowID string, err error, at string) error {
	if refused, answer := answerItemWriteRefusal(event, userID, rowID, err, "database-row-values"); refused {
		return answer
	}
	return databaseRowPageValuesErrorAt(event, err, at)
}

// databaseRowPageValuesBodyReason is why a body of a row's values doesn't
// read — the field and what it takes — and, for a value, how one is
// written: never its mutationId, which it may well hold (2026-11-26: a
// select given as its option's name, {"values":{"Category":"Category 47"}},
// was told "mutationId is a new id of yours", and the agent gave up).
func databaseRowPageValuesBodyReason(err error) string {
	reason := bodyRefusalReason("row's values", err)
	if strings.HasPrefix(reason, "values.") || strings.HasPrefix(reason, "expected.") {
		reason += `; each is an object, {"value": …} with a select's option ID, as row.values of GET /database-rows/{rowId}/page holds it`
	}
	return reason
}

func databaseRowPageValuesError(event *core.RequestEvent, err error) error {
	return databaseRowPageValuesErrorAt(event, err, "")
}

func databaseRowPageValuesErrorAt(event *core.RequestEvent, err error, at string) error {
	if pageID, busy := namedPageHeld(event, err); busy != "" {
		return answerPageHeld(event, pageID, busy)
	}
	if held, answer := answerNamedPageHeld(event, err); held {
		return answer
	}
	switch {
	case errors.Is(err, errDatabaseRowPageReadOnly):
		return apiError(event, http.StatusForbidden, errorCodePermissionDenied, "You can view this database row but not change it.")
	case errors.Is(err, errDatabaseRowPageNotFound):
		return apiError(event, http.StatusNotFound, errorCodeDatabaseRowPageNotFound, "Database row not found.")
	case errors.Is(err, errDatabaseRowPageInTrash):
		return apiError(event, http.StatusConflict, errorCodeDatabaseRowPageInTrash, "Restore the database row before editing it.")
	case errors.Is(err, errDatabaseRowPageValuesInvalid):
		return apiError(event, http.StatusBadRequest, errorCodeDatabaseRowPageInvalid, refusalMessage("Check the database row values.", refusalReason(refusalAt(err, at))))
	case errors.Is(err, errDatabaseRowPageConflict):
		return apiError(event, http.StatusConflict, errorCodeDatabaseRowPageConflict, "The database row changed. Try again.")
	case errors.Is(err, errDatabaseRowPageValueChanged):
		return apiError(event, http.StatusConflict, errorCodeDatabaseRowPageValueChanged, "The value changed since it was read.")
	}
	graphError := &graphRequestError{}
	// A conflict the change met — its ID one a different change of the
	// page's took — is said as it is, the caller's to send anew, not as the
	// server's failure (answered 500 "Couldn't save", a write the editor kept
	// was dropped as failed).
	if errors.As(err, &graphError) && graphError.status == http.StatusConflict && graphError.reference == "" {
		return apiError(event, http.StatusConflict, graphError.code, graphError.told())
	}
	if errors.As(err, &graphError) && graphError.status == http.StatusNotFound {
		return apiError(event, http.StatusNotFound, errorCodeDatabaseRowPageNotFound, "Database row not found.")
	}
	// A value its property's rule keeps from them.
	if errors.As(err, &graphError) && graphError.code == errorCodeGraphPropertyAccessDenied {
		return apiError(event, graphError.status, graphError.code, graphError.told())
	}
	if errors.As(err, &graphError) && graphError.status == http.StatusBadRequest {
		// The row's values as this request names them, not as the content
		// change it became does.
		reason := graphError.reason
		if from := strings.Index(reason, ".row."); strings.HasPrefix(reason, "operations[") && from > 0 {
			reason = reason[from+len(".row."):]
		}
		return apiError(event, http.StatusBadRequest, errorCodeDatabaseRowPageInvalid, refusalMessage("Check the database row values.", at+reason))
	}
	if isLockRefusal(err) {
		return answerLockRefusal(event, err)
	}
	return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeDatabaseRowPageFailed,
		"Couldn't save the database row.", "database_row_page_values", "write", errorCodeDatabaseRowPageFailed, err)
}
