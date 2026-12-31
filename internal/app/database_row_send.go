package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Sending a database item to someone (Leafen's own): passing it inside the
// workspace makes no
// mail or chat. It names them in one of the item's person properties — its
// first, unless another is chosen — so they hear of it as a person property
// tells anyone it names, and leaves the word as a comment on the item; it
// can also make a task, in a database the sender names, for them to look at
// it. Someone the item doesn't open to is given it by a share of their own,
// as its share menu does, and only by someone who may share it (full
// access), from the screen: a key or an agent shares through the share
// itself first, which asks its own scope and confirmation. Someone who only
// reads it is given to answer on it the same way, and by anyone else is sent
// it as they are (database_row_send_opens.go). It works on any
// database with a person property; people do it from an item's menu, agents
// with leafen_send.

var (
	errRowSendInvalid     = errors.New(errorCodeRowSendInvalid)
	errRowSendNoProperty  = errors.New("the item's database has no person property to name them in")
	errRowSendNoTarget    = errors.New("send to a member of the workspace")
	errRowSendUnseen      = errors.New("they can't open this item, and only someone with full access to it can share it with them: put it where they can open it, or ask for it to be shared")
	errRowSendKeyShare    = errors.New("they can't open this item, and a key's or an agent's send doesn't share it: share it with them first, which asks its own scope and confirmation, or put it where they can open it")
	rowSendMessageRunes   = 2000
	rowSendTaskTitleRunes = 200
	// rowSendTargetsWindow is how many of the workspace's people the list
	// gives at a time; its nextCursor reads on to the last.
	rowSendTargetsWindow = 200
)

func registerRowSendRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+rowSendTargetsPath, readRowSendTargets)
	event.Router.POST(apiRoot+rowSendPath, sendRowRoute).Bind(requestBodyLimit(16 << 10))
}

// rowSendProperties are the item's database's person properties, in its order,
// that show whoever sends it; a deleted one names nobody.
func rowSendProperties(app core.App, readerID, dataSourceID string) ([]rowSendPropertyWire, error) {
	properties := []rowSendPropertyWire{}
	err := app.DB().NewQuery(`
		SELECT [[id]], [[name]] FROM {{leafen_database_properties}}
		WHERE [[data_source_id]] = {:sourceId} AND [[type]] = {:person} AND ` + databasePropertyNotTrashedSQL("[[id]]") + `
		ORDER BY [[position]], [[id]]
	`).Bind(dbx.Params{"sourceId": dataSourceID, "person": graphValueTypePerson}).All(&properties)
	if err != nil {
		return nil, err
	}
	return shownProperties(app, readerID, properties, func(property rowSendPropertyWire) string { return property.ID })
}

// rowSendStoredValue is a row's stored value of a property, nil for none;
// err is that not read — the people a property names aren't written over
// with the one added.
func rowSendStoredValue(app core.App, rowID, propertyID string) (json.RawMessage, error) {
	var value sql.NullString
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[value]] FROM {{leafen_database_row_values}} WHERE [[row_id]] = {:rowId} AND [[property_id]] = {:propertyId}`).
		Bind(dbx.Params{"rowId": rowID, "propertyId": propertyID}), &value); err != nil || !value.Valid {
		return nil, err
	}
	return json.RawMessage(value.String), nil
}

// rowSendKorean is whether the sender's words a send writes — its task's
// title, its comment — are Korean, as the server names what it makes for
// them (generatedNameLanguage): a screen's send in its request's language
// for one following their device, an agent's as with no request.
func rowSendKorean(ctx context.Context, app core.App, userID string) bool {
	return generatedNameLanguage(ctx, app, userID) == accountLanguageKo
}

// rowSendTask is the task a send makes for its recipient to look at the
// item: in the database named, titled after the item; and the property of
// that database's first person property, which names them once they can open it.
func rowSendTask(ctx context.Context, app core.App, actorID, account string, item databaseRowPageAuthority, sourceID, title string, now time.Time) (graphOperation, string, string, string, error) {
	source := struct {
		WorkspaceID string `db:"workspace_id"`
		PageID      string `db:"page_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[workspace_id]], [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:sourceId}`).
		Bind(dbx.Params{"sourceId": sourceID}).One(&source); err != nil || source.WorkspaceID != item.WorkspaceID || source.PageID == "" {
		return graphOperation{}, "", "", "", refusedUnlessStorage(errRowSendInvalid, err)
	}
	properties, err := rowSendProperties(app, actorID, sourceID)
	if err != nil {
		return graphOperation{}, "", "", "", err
	}
	var titleID string
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_database_properties}} WHERE [[data_source_id]] = {:sourceId} AND [[type]] = 'title' LIMIT 1`).
		Bind(dbx.Params{"sourceId": sourceID}).Row(&titleID); err != nil {
		return graphOperation{}, "", "", "", refusedUnlessStorage(errRowSendInvalid, err)
	}
	taskTitle := "Look at: " + title
	if rowSendKorean(ctx, app, actorID) {
		taskTitle = "확인: " + title
	}
	if runes := []rune(taskTitle); len(runes) > rowSendTaskTitleRunes {
		taskTitle = string(runes[:rowSendTaskTitleRunes])
	}
	encodedTitle, _ := json.Marshal(taskTitle)
	values := map[string]graphRowValue{titleID: {Type: graphValueTypeTitle, Value: encodedTitle}}
	person := ""
	if len(properties) > 0 {
		person = properties[0].ID
	}
	taskID := newPageID()
	return graphOperation{Kind: graphOperationKindUpsertRow, Row: &graphDatabaseRow{
		ID: taskID, DataSourceID: sourceID, Position: "zsend" + taskID, Values: values,
	}}, taskID, source.PageID, person, nil
}

// sendRow sends a database item to a member: names them in a person
// property, as the sender's own change of that value would, shares it with
// them first when they can't open or answer on it and the sender may share
// it, makes the task to look at it when asked, and leaves the word as a
// comment.
func sendRow(ctx context.Context, app core.App, actorID, rowID string, input rowSendRequest, way rowSendWay, now time.Time) (rowSendResponse, error) {
	item, err := authorizeDatabaseRowPage(app, actorID, strings.TrimSpace(rowID), permissionWorkspaceWrite)
	if err != nil {
		return rowSendResponse{}, err
	}
	message := strings.TrimSpace(input.Message)
	if len([]rune(message)) > rowSendMessageRunes {
		return rowSendResponse{}, refuse(errRowSendInvalid, "%s", textFieldProblem("message", message, rowSendMessageRunes, false))
	}
	properties, err := rowSendProperties(app, actorID, item.DataSourceID)
	if err != nil {
		return rowSendResponse{}, err
	}
	property := ""
	for _, candidate := range properties {
		if property == "" && (input.Property == "" || candidate.ID == input.Property || candidate.Name == input.Property) {
			property = candidate.ID
		}
	}
	if property == "" {
		return rowSendResponse{}, errRowSendNoProperty
	}
	account, name, found := strings.TrimSpace(input.To), "", false
	if account != "" {
		shown, err := workspacePeopleShown(app, actorID, item.WorkspaceID)
		if err != nil {
			return rowSendResponse{}, err
		}
		members, err := rowSendMembers(app, item.WorkspaceID, account, shown, textIDCursor{}, 1)
		if err != nil {
			return rowSendResponse{}, err
		}
		for _, member := range members {
			name, found = member.Name, true
		}
	}
	if account == "" || !found {
		return rowSendResponse{}, errRowSendNoTarget
	}
	// Who can't open it is given it by someone who may share it, or by the
	// property's rule as it names them; one who only reads it is sent it
	// either way (database_row_send_opens.go).
	role, err := databaseRowPageAccessRole(app, account, item)
	if err != nil {
		return rowSendResponse{}, err
	}
	sender, err := databaseRowPageAccessRole(app, actorID, item)
	if err != nil {
		return rowSendResponse{}, err
	}
	giving, err := readRowSendGiving(app, item, way.Shares && account != actorID && sender >= pageAccessRoleFullAccess)
	if err != nil {
		return rowSendResponse{}, err
	}
	opening, err := giving.opens(app, item.RowID, account, property, role)
	if err != nil {
		return rowSendResponse{}, err
	}
	if role < pageAccessRoleView && opening.Role < pageAccessRoleView {
		if sender < pageAccessRoleFullAccess {
			return rowSendResponse{}, errRowSendUnseen
		}
		return rowSendResponse{}, errRowSendKeyShare
	}
	persistence, ok := app.Store().Get(ygoPersistenceStoreKey).(*pocketBaseYgoPersistence)
	if !ok || persistence == nil {
		return rowSendResponse{}, errors.New("collaboration storage unavailable")
	}
	// They join the people the property names.
	stored, err := rowSendStoredValue(app, item.RowID, property)
	if err != nil {
		return rowSendResponse{}, err
	}
	named := graphRelationRowIDs(stored)
	present := false
	for _, id := range named {
		present = present || id == account
	}
	if !present {
		named = append(named, account)
	}
	encoded, _ := json.Marshal(named)
	parent, err := storedRowParent(app, item.RowID)
	if err != nil {
		return rowSendResponse{}, err
	}
	operations := []graphOperation{{Kind: graphOperationKindUpsertRow, Row: &graphDatabaseRow{
		ID: item.RowID, DataSourceID: item.DataSourceID, Position: item.Position, SubitemParentID: parent,
		Values: map[string]graphRowValue{property: {Type: graphValueTypePerson, Value: encoded}},
	}}}
	// Asked before anything is shared: a value that isn't the sender's to
	// change opens the item to no one.
	if err := refuseRowValueWrites(app, actorID, way.InApp, operations); err != nil {
		return rowSendResponse{}, err
	}
	if err := refuseMentionGoingOutside(app, item.WorkspaceID, []string{account}); err != nil {
		return rowSendResponse{}, err
	}
	response := rowSendResponse{}
	if opening.Share {
		if err := changeDatabaseRowPagePermissionNotifying(app, actorID, item.RowID,
			databaseRowPagePermissionInput{Action: "grant", PrincipalID: account, Role: pageAccessRoleName(opening.Role)}, now, false); err != nil {
			return response, err
		}
		response.Shared = true
	}
	hash := ""
	apply := func(pageID string, change []graphOperation) error {
		body, _ := json.Marshal(change)
		digest := sha256.Sum256(append([]byte("leafen:row-send\x00"+actorID+"\x00"+strconv.FormatInt(now.UnixNano(), 10)+"\x00"), body...))
		changeHash := hex.EncodeToString(digest[:])
		if hash == "" {
			hash = changeHash
		}
		_, err := persistence.applyContentGraphMutationContext(ctx, actorID, pageID,
			graphMutationInput{MutationID: "row-send-" + changeHash[:32]},
			contentGraphMutationHooks{
				EnforcePageLock: way.InApp,
				// Someone the item alone is shared with to edit changes it as on its own page.
				Authorize: func(txApp core.App) (pageAuthorization, error) {
					authorization, err := authorizePageBody(txApp, actorID, pageID, permissionWorkspaceWrite)
					if isPermissionDenied(err) && pageID == item.ContainerPageID && len(change) == 1 &&
						change[0].Row != nil && change[0].Row.ID == item.RowID {
						if _, page, rowErr := databaseRowPageMutationAuthorization(txApp, actorID, item.RowID, permissionWorkspaceWrite); rowErr == nil || storageFailure(rowErr) {
							return page, rowErr
						}
					}
					return authorization, err
				},
				ResolveRequestHash: func(core.App, pageAuthorization, *crdt.Doc) (string, error) { return changeHash, nil },
				Prepare: func(core.App, pageAuthorization, *crdt.Doc) (contentGraphMutationPreparation, error) {
					return contentGraphMutationPreparation{Operations: change}, nil
				},
			})
		return err
	}
	// The task, made on its database's page: with the item's change when that is the item's page.
	changes := map[string][]graphOperation{item.ContainerPageID: operations}
	pages := []string{item.ContainerPageID}
	title := databaseRowPageTitle(app, item.RowID)
	taskSource, taskPage, taskPerson := "", "", ""
	if source := strings.TrimSpace(input.ConfirmTaskIn); source != "" {
		task, taskID, page, person, err := rowSendTask(ctx, app, actorID, account, item, source, title, now)
		if err != nil {
			return response, err
		}
		if _, known := changes[page]; !known {
			pages = append(pages, page)
		}
		changes[page] = append(changes[page], task)
		response.TaskID, taskSource, taskPage, taskPerson = taskID, source, page, person
	}
	for _, pageID := range pages {
		if err := apply(pageID, changes[pageID]); err != nil {
			return response, err
		}
	}
	response.Notified = account != actorID
	// The task too, where its database doesn't open to them, from a sender
	// who may share it, as the item; then it names them, so they hear of it.
	if response.TaskID != "" && account != actorID && way.Shares {
		task, err := authorizeDatabaseRowPage(app, actorID, response.TaskID, permissionWorkspaceRead)
		if storageFailure(err) {
			return response, err
		}
		if err == nil {
			taskRole, err := databaseRowPageAccessRole(app, account, task)
			if err != nil {
				return response, err
			}
			sender, err := databaseRowPageAccessRole(app, actorID, task)
			if err != nil {
				return response, err
			}
			if taskRole < pageAccessRoleComment && sender >= pageAccessRoleFullAccess {
				if err := changeDatabaseRowPagePermissionNotifying(app, actorID, response.TaskID,
					databaseRowPagePermissionInput{Action: "grant", PrincipalID: account, Role: "edit"}, now, false); err != nil {
					return response, err
				}
			}
		}
	}
	if response.TaskID != "" && taskPerson != "" {
		people, _ := json.Marshal([]string{account})
		if err := apply(taskPage, []graphOperation{{Kind: graphOperationKindUpsertRow, Row: &graphDatabaseRow{
			ID: response.TaskID, DataSourceID: taskSource, Position: "zsend" + response.TaskID,
			Values: map[string]graphRowValue{taskPerson: {Type: graphValueTypePerson, Value: people}},
		}}}); err != nil {
			return response, err
		}
	}
	if response.TaskID != "" && account != actorID {
		if response.TaskUnseen, err = rowSendTaskUnseen(app, actorID, account, name, response.TaskID); err != nil {
			return response, err
		}
	}
	// The word, on the item. Whoever reads the item reads it: one without a
	// name isn't told there by the address the sender is shown.
	said := firstNonEmptyString(userDisplayName(app, account, false), personWithoutName(account, generatedNameLanguage(ctx, app, actorID)))
	if message == "" {
		message = map[bool]string{true: "보냈습니다.", false: "Sent to you."}[rowSendKorean(ctx, app, actorID)]
	}
	commentBody, err := encodeNotionStoredCommentBody(notionStoredCommentBody{Type: "rich_text", Rich: []mcpCommentSpan{{Text: "→ " + said + ": " + message}}})
	if err != nil {
		return response, err
	}
	authorize := func(app core.App) (commentAuthorization, error) {
		authorization, _, err := authorizeDatabaseRowCommentTarget(app, actorID, item.RowID, permissionWorkspaceWrite)
		return authorization, err
	}
	current, err := authorize(app)
	if err != nil {
		return response, err
	}
	if _, err := createCommentRecordForTarget(app, actorID, current.Target,
		commentCreateInput{ID: hash[:15], RequestID: "send-" + hash[:20], Body: commentBody}, authorize); err != nil {
		return response, err
	}
	return response, nil
}

// rowSendTaskLike is whether an item is something to do: its database has a
// status, so one sent it gets to change it, not only to answer on it.
func rowSendTaskLike(app core.App, dataSourceID string) (bool, error) {
	var count int
	_, err := queryRow(app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_database_properties}} WHERE [[data_source_id]] = {:sourceId} AND [[type]] = 'status' AND `+databasePropertyNotTrashedSQL("[[id]]")).
		Bind(dbx.Params{"sourceId": dataSourceID}), &count)
	return count > 0, err
}

func sendRowRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := rowSendRequest{}
	if err := event.BindBody(&input); err != nil {
		return rowSendError(event, bodyRefusal(errRowSendInvalid, "send", err), "body")
	}
	_, keyed := userKeyOf(event)
	response, err := sendRow(withRequestLanguage(event.Request.Context(), event.Request), event.App, user.Id, event.Request.PathValue("rowId"), input,
		rowSendWay{Shares: !keyed, InApp: true}, time.Now().UTC())
	if err != nil {
		return rowSendError(event, err, "send")
	}
	return event.JSON(http.StatusOK, response)
}

func rowSendError(event *core.RequestEvent, err error, step string) error {
	switch {
	// The word goes on the item as a comment, which the organization's DLP
	// policy checks; a refusal says so (2026-11-06: it read "Couldn't send it").
	case isDLPPolicyDecisionError(err):
		return writeDLPPolicyError(event, err, "row-send")
	case isPermissionDenied(err), errors.Is(err, errDatabaseRowPageNotFound):
		return apiError(event, http.StatusNotFound, errorCodeRowSendNotFound, "Not found.")
	case errors.Is(err, errRowSendNoProperty), errors.Is(err, errRowSendNoTarget):
		return apiError(event, http.StatusBadRequest, errorCodeRowSendInvalid, err.Error()+".")
	case errors.Is(err, errRowSendUnseen), errors.Is(err, errRowSendKeyShare):
		return apiError(event, http.StatusForbidden, errorCodeRowSendUnseen, rowSendRefusal(err)+".")
	case errors.Is(err, errRowSendInvalid):
		return apiError(event, http.StatusBadRequest, errorCodeRowSendInvalid, refusalMessage("Check whom to send it to, the person property, the task's database and the word, at most 2,000 characters.", refusalReason(err)))
	}
	var graphErr *graphRequestError
	if errors.As(err, &graphErr) {
		return apiError(event, graphErr.status, graphErr.code, graphErr.message)
	}
	return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeRowSendFailed, "Couldn't send it.", "row-send", step, errorCodeRowSendFailed, err)
}

// rowSendRefusal is why a send that would share is refused.
func rowSendRefusal(err error) string {
	if errors.Is(err, errRowSendKeyShare) {
		return errRowSendKeyShare.Error()
	}
	return errRowSendUnseen.Error()
}
