package app

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's page layout, as Notion's "레이아웃 사용자 지정" (seen
// 2026-10-12, its help "Layouts"): one per data source, for every page in
// it. The heading pins up to 15 properties under the title; the page and the
// details panel hold modules in order — the one property group (with its
// sections and order), a property of its own, the page comments and the
// content; the structure is simple or tabbed (the content tab, with its
// own name, icon and description, and tabs of other data sources); and the options set inline comments, the page
// comments, property icons, full width and the templates. Anyone who may
// edit the database applies it; anyone who may read it, or one of its pages,
// reads it.

const (
	databasePageLayoutPath         = "/pages/{pageId}/data-sources/{dataSourceId}/page-layout"
	databasePageLayoutMaxBodyBytes = 512 << 10
	// A tab's view settings, as a database view's, its order apart.
	databasePageLayoutMaxViewBytes = 16 << 10
	databasePageLayoutMaxPinned    = 15
	databasePageLayoutMaxName      = 100
	// A content tab's description and icon, as a database view's.
	databasePageLayoutMaxDescription = 2000
	databasePageLayoutMaxIcon        = 256
	databasePageLayoutMaxID          = 64

	errorCodeDatabasePageLayoutInvalid  = "LEAFEN_DATABASE_PAGE_LAYOUT_INVALID"
	errorCodeDatabasePageLayoutConflict = "LEAFEN_DATABASE_PAGE_LAYOUT_CONFLICT"
	errorCodeDatabasePageLayoutNotFound = "LEAFEN_DATABASE_PAGE_LAYOUT_NOT_FOUND"
	errorCodeDatabasePageLayoutFailed   = "LEAFEN_DATABASE_PAGE_LAYOUT_FAILED"
)

var (
	errDatabasePageLayoutInvalid  = errors.New(errorCodeDatabasePageLayoutInvalid)
	errDatabasePageLayoutConflict = errors.New(errorCodeDatabasePageLayoutConflict)
	errDatabasePageLayoutNotFound = errors.New(errorCodeDatabasePageLayoutNotFound)
)

type databasePageLayout struct {
	Heading       databasePageLayoutHeading     `json:"heading"`
	Page          []databasePageLayoutModule    `json:"page"`
	Panel         []databasePageLayoutModule    `json:"panel"`
	PanelOpen     bool                          `json:"panelOpen"`
	PropertyGroup []databasePageLayoutGroupItem `json:"propertyGroup"`
	Structure     string                        `json:"structure"`
	Tabs          []databasePageLayoutTab       `json:"tabs"`
	ContentTab    *databasePageLayoutContentTab `json:"contentTab,omitempty"`
	Options       databasePageLayoutOptions     `json:"options"`
}

type databasePageLayoutHeading struct {
	Pinned []string `json:"pinned"`
	Labels bool     `json:"labels"`
	// Backlinks is "show", "hover" or "off"; empty follows each page's own.
	Backlinks string `json:"backlinks"`
}

type databasePageLayoutModule struct {
	ID string `json:"id"`
	// Kind is "properties" (the property group), "property", "relations"
	// (Notion's "관계형 그룹", seen 2026-11-06), "comments" or "content".
	Kind       string `json:"kind"`
	PropertyID string `json:"propertyId,omitempty"`
	// Relations are a relations group's relation properties in order, each
	// shown minimized (one line) or as a section of the page.
	Relations []databasePageLayoutRelation `json:"relations,omitempty"`
	// Style is how a property's own card draws its value, as Notion's card
	// setting "스타일" (seen 2026-12-06): a files value's tiles "landscape"
	// (the default when empty), "portrait" or "square"; a number "large"
	// (the default when empty) or "small". Kept whatever the property's type,
	// so a card keeps it across a type change; a style of the other kind
	// reads as that type's default.
	Style string `json:"style,omitempty"`
}

type databasePageLayoutRelation struct {
	PropertyID string `json:"propertyId"`
	Display    string `json:"display"`
}

// A property group lists sections and properties in order; a property the
// list leaves out (one made later) comes at its end.
type databasePageLayoutGroupItem struct {
	Kind       string `json:"kind"`
	ID         string `json:"id,omitempty"`
	Name       string `json:"name,omitempty"`
	PropertyID string `json:"propertyId,omitempty"`
}

// A tab shows a data source's pages: those the open page relates to through
// one of its relation properties, or all of them (Notion's "보기 추가"), in a
// view of their own — its layout and settings, as a database view's.
type databasePageLayoutTab struct {
	ID                 string                     `json:"id"`
	DataSourceID       string                     `json:"dataSourceId"`
	RelationPropertyID string                     `json:"relationPropertyId,omitempty"`
	Name               string                     `json:"name,omitempty"`
	View               *databasePageLayoutTabView `json:"view,omitempty"`
}

type databasePageLayoutTabView struct {
	Type   string          `json:"type"`
	Config json.RawMessage `json:"config"`
}

// databasePageLayoutTabViewTypes are the layouts a tab shows its pages in;
// a form or a dashboard isn't a list of them.
var databasePageLayoutTabViewTypes = []string{
	graphViewTypeTable, graphViewTypeBoard, graphViewTypeList, graphViewTypeGallery, graphViewTypeCalendar,
	graphViewTypeTimeline, graphViewTypeChart, graphViewTypeMap, graphViewTypeFeed,
}

type databasePageLayoutOptions struct {
	InlineComments string `json:"inlineComments"`
	PageComments   bool   `json:"pageComments"`
	PropertyIcons  bool   `json:"propertyIcons"`
	FullWidth      bool   `json:"fullWidth"`
	Templates      bool   `json:"templates"`
}

type databasePageLayoutResponse struct {
	DataSourceID string              `json:"dataSourceId"`
	Revision     int                 `json:"revision"`
	Layout       *databasePageLayout `json:"layout"`
	UpdatedBy    string              `json:"updatedBy,omitempty"`
	UpdatedAt    int64               `json:"updatedAt,omitzero"`
}

type databasePageLayoutInput struct {
	ExpectedRevision *int            `json:"expectedRevision"`
	Layout           json.RawMessage `json:"layout"`
}

type storedDatabasePageLayout struct {
	Layout    string `db:"layout"`
	Revision  int    `db:"revision"`
	UpdatedBy string `db:"updated_by"`
	UpdatedAt int64  `db:"updated_at"`
}

func registerDatabasePageLayoutRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+databasePageLayoutPath, readDatabasePageLayout)
	event.Router.PUT(apiRoot+databasePageLayoutPath, func(request *core.RequestEvent) error {
		return writeDatabasePageLayout(request, false)
	}).Bind(apis.BodyLimit(databasePageLayoutMaxBodyBytes))
	event.Router.DELETE(apiRoot+databasePageLayoutPath, func(request *core.RequestEvent) error {
		return writeDatabasePageLayout(request, true)
	}).Bind(apis.BodyLimit(databasePageLayoutMaxBodyBytes))
}

func readDatabasePageLayout(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID, dataSourceID := databasePageLayoutTarget(event)
	var response databasePageLayoutResponse
	err := runReadSnapshot(event.Request.Context(), event.App, func(txApp core.App) error {
		if _, err := authorizeDatabasePageLayout(txApp, user.Id, pageID, dataSourceID, pageAccessRoleView); err != nil {
			// Someone reading one of its pages alone reads how it is laid out
			// (database_page_layout_page_readers.go).
			reads, readErr := readsDatabasePageLaidOut(txApp, user.Id, pageID, dataSourceID, err)
			if readErr != nil || !reads {
				return cmp.Or(readErr, err)
			}
		}
		var err error
		response, err = loadDatabasePageLayout(txApp, dataSourceID)
		return err
	})
	if err != nil {
		return databasePageLayoutError(event, err, "read")
	}
	return event.JSON(http.StatusOK, response)
}

func storeDatabasePageLayout(app core.App, dataSourceID, workspaceID string, encoded []byte, revision int, actor string, now int64) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_database_page_layouts}}
			([[data_source_id]],[[workspace_id]],[[layout]],[[revision]],[[updated_by]],[[updated_at]])
		VALUES ({:dataSourceId},{:workspaceId},{:layout},{:revision},{:actor},{:now})
		ON CONFLICT ([[data_source_id]]) DO UPDATE SET [[layout]]=excluded.[[layout]],
			[[revision]]=excluded.[[revision]],[[updated_by]]=excluded.[[updated_by]],[[updated_at]]=excluded.[[updated_at]]
	`).Bind(dbx.Params{
		"dataSourceId": dataSourceID, "workspaceId": workspaceID, "layout": string(encoded),
		"revision": revision, "actor": actor, "now": now,
	}).Execute()
	return err
}

func databasePageLayoutTarget(event *core.RequestEvent) (string, string) {
	return strings.TrimSpace(event.Request.PathValue("pageId")), strings.TrimSpace(event.Request.PathValue("dataSourceId"))
}

// authorizeDatabasePageLayout checks the person's role on the database's
// page and that the data source is that database's; it returns the
// workspace.
func authorizeDatabasePageLayout(app core.App, principalID, pageID, dataSourceID string, minimum pageAccessRole) (string, error) {
	if pageID == "" || dataSourceID == "" || len(pageID) > databasePageLayoutMaxID || len(dataSourceID) > databasePageLayoutMaxID {
		return "", errDatabasePageLayoutNotFound
	}
	authorization, err := authorizePageAccessRole(app, principalID, pageID, minimum)
	if err != nil {
		return "", err
	}
	var workspaceID string
	err = app.DB().NewQuery(`SELECT [[workspace_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id} AND [[page_id]] = {:page}`).
		Bind(dbx.Params{"id": dataSourceID, "page": pageID}).Row(&workspaceID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && workspaceID != authorization.Page.GetString("workspace") {
		return "", errDatabasePageLayoutNotFound
	}
	return workspaceID, err
}

func loadDatabasePageLayout(app core.App, dataSourceID string) (databasePageLayoutResponse, error) {
	stored := storedDatabasePageLayout{}
	err := app.DB().NewQuery(`SELECT [[layout]],[[revision]],[[updated_by]],[[updated_at]] FROM {{leafen_database_page_layouts}}
		WHERE [[data_source_id]] = {:dataSourceId}`).Bind(dbx.Params{"dataSourceId": dataSourceID}).One(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		// A Sprints database starts from Notion's sprint layout (database_sprint_database.go).
		sprint, sprintErr := databaseSprintDefaultPageLayout(app, dataSourceID)
		return databasePageLayoutResponse{DataSourceID: dataSourceID, Layout: sprint}, sprintErr
	}
	if err != nil {
		return databasePageLayoutResponse{}, err
	}
	layout := databasePageLayout{}
	if err := json.Unmarshal([]byte(stored.Layout), &layout); err != nil {
		return databasePageLayoutResponse{}, err
	}
	return databasePageLayoutResponse{
		DataSourceID: dataSourceID, Revision: stored.Revision, Layout: &layout,
		UpdatedBy: stored.UpdatedBy, UpdatedAt: stored.UpdatedAt,
	}, nil
}

// databasePageLayoutRefused refuses a page layout for the reason given,
// the field named under layout.
func databasePageLayoutRefused(format string, args ...any) error {
	return refuse(errDatabasePageLayoutInvalid, "layout."+format, args...)
}

func layoutID(id string) bool {
	return id != "" && len(id) <= databasePageLayoutMaxID
}

func oneOf(value string, choices ...string) bool {
	for _, choice := range choices {
		if value == choice {
			return true
		}
	}
	return false
}

func databasePageLayoutError(event *core.RequestEvent, err error, stage string) error {
	switch {
	case isPermissionDenied(err) || errors.Is(err, errDatabasePageLayoutNotFound):
		return apiError(event, http.StatusNotFound, errorCodeDatabasePageLayoutNotFound, "Database not found.")
	case errors.Is(err, errDatabasePageLayoutInvalid):
		return apiError(event, http.StatusBadRequest, errorCodeDatabasePageLayoutInvalid, refusalMessage("Check the page layout.", refusalReason(err)))
	case errors.Is(err, errDatabasePageLayoutConflict):
		return apiError(event, http.StatusConflict, errorCodeDatabasePageLayoutConflict, "The page layout changed. Load it again.")
	default:
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeDatabasePageLayoutFailed,
			"Couldn't change the page layout.", "database_page_layout", stage, errorCodeDatabasePageLayoutFailed, err)
	}
}
