package organization

import (
	"errors"
	"net/http"
	"strings"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// A database's "속성 사용 권한": someone with full access to a database sets, for one of its
// properties, the level for everyone who opens it and exceptions for
// people, groups, the people a person property names and apps' accounts,
// and previews what a person gets. The core keeps the rules and applies
// them wherever the property or its values leave the server; a change takes
// effect for everyone with the workspace open at once.

const (
	databasePropertyAccessPath         = "/data-sources/{dataSourceId}/properties/{propertyId}/access"
	databasePropertyAccessPreviewPath  = databasePropertyAccessPath + "/preview"
	databasePagePropertyAccessPath     = "/pages/{pageId}/property-access"
	databasePropertyAccessMaxBodyBytes = 64 << 10
	maxDatabasePropertyAccessIDLength  = 128
)

type databasePropertyAccessInput struct {
	DefaultLevel string                                   `json:"defaultLevel"`
	Exceptions   []leafen.DatabasePropertyAccessException `json:"exceptions"`
}

// A preview says why the person gets the level, under it:
// reason is noDatabaseAccess, fullAccess, personException, groupException
// (with groupName, empty for a group gone), defaultAccess or inherited; via
// how the database gave it (teamspace, group with viaGroupName, workspace or
// database); comment a level the database gives only to comment; conditions
// the person-property exceptions that would give more.
type databasePropertyAccessPreview struct {
	UserID       string                                   `json:"userId"`
	Level        string                                   `json:"level"`
	Inherited    bool                                     `json:"inherited"`
	Reason       string                                   `json:"reason"`
	GroupName    string                                   `json:"groupName,omitempty"`
	Via          string                                   `json:"via,omitempty"`
	ViaGroupName string                                   `json:"viaGroupName,omitempty"`
	Comment      bool                                     `json:"comment,omitzero"`
	Conditions   []leafen.DatabasePropertyAccessCondition `json:"conditions,omitempty"`
}

func registerDatabasePropertyAccessRoutes(event *core.ServeEvent, rooms leafen.WorkspaceRoomInvalidator) {
	event.Router.GET(leafen.APIRoot+databasePropertyAccessPath, readDatabasePropertyAccess)
	event.Router.GET(leafen.APIRoot+databasePagePropertyAccessPath, readDatabasePagePropertyAccess)
	event.Router.PUT(leafen.APIRoot+databasePropertyAccessPath, func(request *core.RequestEvent) error {
		return updateDatabasePropertyAccess(request, rooms)
	}).Bind(leafen.RouteBodyLimit(databasePropertyAccessMaxBodyBytes))
	event.Router.POST(leafen.APIRoot+databasePropertyAccessPreviewPath, previewDatabasePropertyAccessRoute).
		Bind(leafen.RouteBodyLimit(databasePropertyAccessMaxBodyBytes))
}

func databasePropertyAccessRequestTarget(event *core.RequestEvent) (string, string, bool) {
	dataSourceID := strings.TrimSpace(event.Request.PathValue("dataSourceId"))
	propertyID := strings.TrimSpace(event.Request.PathValue("propertyId"))
	return dataSourceID, propertyID, dataSourceID != "" && propertyID != "" &&
		len(dataSourceID) <= maxDatabasePropertyAccessIDLength && len(propertyID) <= maxDatabasePropertyAccessIDLength
}

// errDatabasePropertyAccessPath is a path whose database or property isn't an ID.
var errDatabasePropertyAccessPath = leafen.Refuse(leafen.ErrDatabasePropertyAccessInvalid,
	"the database's and the property's IDs in the path are 1 to %d characters", maxDatabasePropertyAccessIDLength)

func databasePropertyAccessError(event *core.RequestEvent, err error, step string) error {
	switch {
	case errors.Is(err, leafen.ErrDatabasePropertyAccessNotFound) || leafen.IsPermissionDenied(err):
		return leafen.APIError(event, http.StatusNotFound, err.Error(), "Property not found.")
	case errors.Is(err, leafen.ErrDatabasePropertyAccessInvalid):
		return leafen.APIError(event, http.StatusBadRequest, leafen.ErrDatabasePropertyAccessInvalid.Error(),
			leafen.RefusalMessage("Check the property's access rule.", leafen.RefusalReason(err)))
	}
	return leafen.APIErrorWithCause(event, http.StatusInternalServerError, leafen.ErrorCodeInvalidInput,
		"Couldn't change the property's access.", "database_property_access", step, leafen.ErrorCodeInvalidInput, err)
}

func readDatabasePropertyAccess(event *core.RequestEvent) error {
	user, ok := leafen.AuthenticatedUser(event)
	if !ok {
		return leafen.APIError(event, http.StatusUnauthorized, leafen.ErrorCodeUnauthorized, "Login required.")
	}
	dataSourceID, propertyID, valid := databasePropertyAccessRequestTarget(event)
	if !valid {
		return databasePropertyAccessError(event, errDatabasePropertyAccessPath, "read")
	}
	rule, err := leafen.LoadDatabasePropertyAccessRule(event.App, user.Id, dataSourceID, propertyID)
	if err != nil {
		return databasePropertyAccessError(event, err, "read")
	}
	return event.JSON(http.StatusOK, rule)
}

// readDatabasePagePropertyAccess lists a database page's rules for its share
// window's "고급", or with ?database= those of one of its databases, opened on
// its own.
func readDatabasePagePropertyAccess(event *core.RequestEvent) error {
	user, ok := leafen.AuthenticatedUser(event)
	if !ok {
		return leafen.APIError(event, http.StatusUnauthorized, leafen.ErrorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	if pageID == "" || len(pageID) > maxDatabasePropertyAccessIDLength {
		return databasePropertyAccessError(event, leafen.Refuse(leafen.ErrDatabasePropertyAccessInvalid,
			"the page ID in the path is 1 to %d characters", maxDatabasePropertyAccessIDLength), "page")
	}
	access, err := leafen.LoadDatabasePagePropertyAccess(event.App, user.Id, pageID, strings.TrimSpace(event.Request.URL.Query().Get("database")))
	if err != nil {
		return databasePropertyAccessError(event, err, "page")
	}
	return event.JSON(http.StatusOK, access)
}

// propertyAccessAuditMetadata is what a change of a property's rule says of
// it on the audit log, read before the change: the property and its database
// by name, everyone's level before and after, and how many people and groups
// have one of their own now.
func propertyAccessAuditMetadata(app core.App, rule leafen.DatabasePropertyAccessRule) (map[string]any, error) {
	named := struct {
		Name     string `db:"name"`
		Database string `db:"database"`
		Level    string `db:"level"`
	}{}
	err := app.DB().NewQuery(`SELECT COALESCE((SELECT [[name]] FROM {{leafen_database_properties}} WHERE [[id]]={:propertyId} AND [[data_source_id]]={:sourceId}), '') AS [[name]],
		COALESCE((SELECT [[title]] FROM {{leafen_data_sources}} WHERE [[id]]={:sourceId}), '') AS [[database]],
		COALESCE((SELECT [[default_level]] FROM {{leafen_database_property_access}} WHERE [[data_source_id]]={:sourceId} AND [[property_id]]={:propertyId}), 'inherit') AS [[level]]`).
		Bind(dbx.Params{"sourceId": rule.DataSourceID, "propertyId": rule.PropertyID}).One(&named)
	return map[string]any{"name": named.Name, "database": named.Database, "from": named.Level, "to": rule.DefaultLevel, "exceptions": len(rule.Exceptions)}, err
}

func updateDatabasePropertyAccess(event *core.RequestEvent, rooms leafen.WorkspaceRoomInvalidator) error {
	user, ok := leafen.AuthenticatedUser(event)
	if !ok {
		return leafen.APIError(event, http.StatusUnauthorized, leafen.ErrorCodeUnauthorized, "Login required.")
	}
	dataSourceID, propertyID, valid := databasePropertyAccessRequestTarget(event)
	input := databasePropertyAccessInput{}
	if err := event.BindBody(&input); err != nil {
		return databasePropertyAccessError(event, leafen.BodyRefusal(leafen.ErrDatabasePropertyAccessInvalid, "property's access rule", err), "bind")
	}
	if !valid {
		return databasePropertyAccessError(event, errDatabasePropertyAccessPath, "bind")
	}
	if input.Exceptions == nil {
		input.Exceptions = []leafen.DatabasePropertyAccessException{}
	}
	rule := leafen.DatabasePropertyAccessRule{DataSourceID: dataSourceID, PropertyID: propertyID,
		DefaultLevel: strings.TrimSpace(input.DefaultLevel), Exceptions: input.Exceptions}
	workspaceID := ""
	changed := false
	change := func(txApp core.App) error {
		now := time.Now().UTC().UnixMilli()
		metadata, err := propertyAccessAuditMetadata(txApp, rule)
		if err != nil {
			return err
		}
		workspaceID, changed, err = leafen.SetDatabasePropertyAccessRule(txApp, user.Id, rule, now)
		if err != nil || !changed {
			return err
		}
		authorization, err := leafen.AuthorizeWorkspace(txApp, user.Id, workspaceID, leafen.PermissionWorkspaceRead)
		if leafen.IsPermissionDenied(err) {
			// A guest with full access to the database keeps no audit trail of their own.
			return nil
		}
		if err != nil {
			return err
		}
		return leafen.RecordOrganizationAuditEvent(txApp, leafen.OrganizationAuditEvent{
			ID: security.RandomString(15), OrganizationID: authorization.Organization.OrganizationID,
			WorkspaceID: workspaceID, ActorID: user.Id, Action: "database.property.access_changed",
			TargetType: "database_property", TargetID: dataSourceID + "/" + propertyID, OccurredAt: now,
			Metadata: metadata,
		})
	}
	// A key's call asks its person only for a change that would be made
	// (internal/app/user_key_acting_ask.go).
	err := leafen.RehearseBeforeAsking(event, change)
	if err == nil {
		if asked, askErr := leafen.AskBeforeActing(event); asked {
			return askErr
		}
		err = event.App.RunInTransaction(change)
	}
	if err != nil {
		return databasePropertyAccessError(event, err, "update")
	}
	// Whoever has the workspace open reads its databases again under the rule.
	if changed && rooms != nil {
		_ = rooms.InvalidateWorkspace(workspaceID)
	}
	saved, err := leafen.LoadDatabasePropertyAccessRule(event.App, user.Id, dataSourceID, propertyID)
	if err != nil {
		return databasePropertyAccessError(event, err, "read-back")
	}
	return event.JSON(http.StatusOK, saved)
}

func previewDatabasePropertyAccessRoute(event *core.RequestEvent) error {
	user, ok := leafen.AuthenticatedUser(event)
	if !ok {
		return leafen.APIError(event, http.StatusUnauthorized, leafen.ErrorCodeUnauthorized, "Login required.")
	}
	dataSourceID, propertyID, valid := databasePropertyAccessRequestTarget(event)
	input := struct {
		UserID string                       `json:"userId"`
		Rule   *databasePropertyAccessInput `json:"rule"`
	}{}
	if err := event.BindBody(&input); err != nil {
		return databasePropertyAccessError(event, leafen.BodyRefusal(leafen.ErrDatabasePropertyAccessInvalid, "access preview", err), "preview")
	}
	personID := strings.TrimSpace(input.UserID)
	if !valid {
		return databasePropertyAccessError(event, errDatabasePropertyAccessPath, "preview")
	}
	if personID == "" || len(personID) > maxDatabasePropertyAccessIDLength {
		return databasePropertyAccessError(event, leafen.Refuse(leafen.ErrDatabasePropertyAccessInvalid,
			"userId is whose view to show, an ID of 1 to %d characters", maxDatabasePropertyAccessIDLength), "preview")
	}
	// The preview reads the rule being drafted, or the saved one.
	var draft *leafen.DatabasePropertyAccessRule
	if input.Rule != nil {
		exceptions := input.Rule.Exceptions
		if exceptions == nil {
			exceptions = []leafen.DatabasePropertyAccessException{}
		}
		draft = &leafen.DatabasePropertyAccessRule{DataSourceID: dataSourceID, PropertyID: propertyID,
			DefaultLevel: strings.TrimSpace(input.Rule.DefaultLevel), Exceptions: exceptions}
	}
	preview, err := leafen.PreviewDatabasePropertyAccess(event.App, user.Id, dataSourceID, propertyID, personID, draft)
	if err != nil {
		return databasePropertyAccessError(event, err, "preview")
	}
	return event.JSON(http.StatusOK, databasePropertyAccessPreview{UserID: personID, Level: preview.Level,
		Inherited: preview.Inherited(), Reason: preview.Reason, GroupName: preview.GroupName, Via: preview.Via,
		ViaGroupName: preview.ViaGroupName, Comment: preview.Comment, Conditions: preview.Conditions})
}
