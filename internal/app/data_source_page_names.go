package app

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's pages by name: what a list that picks one of them shows — a
// relation's value in an automation or a button, where the screen doesn't hold
// the related database's rows. Read whole, that database's page came with
// every value of its rows, a hundred at a time; these are names and icons
// alone, thousands at a time, the last edited first, as those lists stand.
// Whoever reads the database reads them, through its page or its own shares,
// as a relation's cell offers them (relationTargetPageAccess), and someone it
// is closed to those of its pages shared with them by themselves
// (data_source_page_names_alone.go); to anyone else it isn't found, and an
// item whose sharing is unlinked from it is left out for whoever has no role
// there (database_row_unlinked_access.go), uncounted.

const dataSourcePageNamesPath = "/data-sources/{dataSourceId}/page-names"

const (
	defaultDataSourcePageNames = 500
	maxDataSourcePageNames     = 5000
	// maxDataSourcePagesNamed bounds the pages asked for by ID at once.
	maxDataSourcePagesNamed = 100
)

type dataSourcePageName struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Icon       string `json:"icon,omitempty"`
	IconType   string `json:"iconType,omitempty"`
	HasContent bool   `json:"hasContent,omitzero"`
	UpdatedAt  string `json:"updatedAt"`
	Archived   bool   `json:"archived,omitzero"`
}

type dataSourcePageNames struct {
	// Pages are the window's: those listed out of the archive, but where the
	// database is closed to the reader, whose list is what its relations name
	// to them, archived ones too, each said to be.
	Pages []dataSourcePageName `json:"pages"`
	// Alone says the database is closed to the reader, the pages those of it
	// shared with them by themselves.
	Alone bool `json:"alone,omitzero"`
	// Unseen are those of the pages asked for by ID that are there and out of
	// the reader's sight: what names one says so, apart from one that is gone.
	Unseen []string `json:"unseen,omitempty"`
	// UntitledRowName is what the database calls a page of it without a title.
	UntitledRowName string `json:"untitledRowName,omitempty"`
	NextCursor      string `json:"nextCursor,omitempty"`
}

type dataSourcePageNamesAsk struct {
	limit int
	// after is where the window before ended; ids asks for those pages alone,
	// archived ones and those in the trash too, which a value naming them goes
	// on naming.
	after *dataSourcePageNamesCursor
	ids   []string
}

type dataSourcePageNamesCursor struct {
	Edited   int64  `json:"e"`
	Position string `json:"p"`
	ID       string `json:"i"`
}

type storedDataSourcePageName struct {
	ID         string `db:"id"`
	Position   string `db:"position"`
	Edited     int64  `db:"edited"`
	Title      string `db:"title"`
	Icon       string `db:"icon"`
	IconType   string `db:"icon_type"`
	Archived   bool   `db:"archived"`
	HasContent bool   `db:"has_content"`
}

var errDataSourcePageNamesNotFound = errors.New("data source not found")

func registerDataSourcePageNamesRoute(event *core.ServeEvent) {
	event.Router.GET(apiRoot+dataSourcePageNamesPath, readDataSourcePageNames)
}

func readDataSourcePageNames(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	ask, problem := dataSourcePageNamesAsked(event)
	if problem != "" {
		return apiError(event, http.StatusBadRequest, errorCodeDatabaseDataSourceInvalid, refusalMessage("Check the pages asked for.", problem))
	}
	dataSourceID := strings.TrimSpace(event.Request.PathValue("dataSourceId"))
	var names dataSourcePageNames
	err := runReadSnapshot(event.Request.Context(), event.App, func(app core.App) error {
		var err error
		names, err = dataSourcePageNamesFor(event.Request.Context(), app, user.Id, dataSourceID, ask)
		return err
	})
	if errors.Is(err, errDataSourcePageNamesNotFound) {
		return apiError(event, http.StatusNotFound, errorCodeDatabaseDataSourceNotFound, "Data source not found.")
	}
	if err != nil {
		return workspaceSearchInternalError(
			event, err, persistentReadWorkspaceSearch, "data-source-page-names",
			errorCodeWorkspaceSearchFailed, "Couldn't read the database's pages.",
		)
	}
	return event.JSON(http.StatusOK, names)
}

func dataSourcePageNamesAsked(event *core.RequestEvent) (dataSourcePageNamesAsk, string) {
	query, ask := event.Request.URL.Query(), dataSourcePageNamesAsk{limit: defaultDataSourcePageNames}
	if raw := strings.TrimSpace(query.Get("limit")); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > maxDataSourcePageNames {
			return ask, "limit is 1–" + strconv.Itoa(maxDataSourcePageNames)
		}
		ask.limit = limit
	}
	if raw := strings.TrimSpace(query.Get("ids")); raw != "" {
		if ask.ids = strings.Split(raw, ","); len(ask.ids) > maxDataSourcePagesNamed {
			return ask, "ids names up to " + strconv.Itoa(maxDataSourcePagesNamed) + " pages, joined by commas"
		}
		ask.limit = len(ask.ids)
		return ask, ""
	}
	if raw := strings.TrimSpace(query.Get("cursor")); raw != "" {
		if ask.after = dataSourcePageNamesAfter(raw); ask.after == nil {
			return ask, "cursor is the nextCursor a window answered with"
		}
	}
	return ask, ""
}

// dataSourcePageNamesAfter is the page a window's nextCursor names, or nil for
// one no window answered with.
func dataSourcePageNamesAfter(raw string) *dataSourcePageNamesCursor {
	after := &dataSourcePageNamesCursor{}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(decoded) > maxGraphCursorBytes || json.Unmarshal(decoded, after) != nil || after.ID == "" {
		return nil
	}
	return after
}

func dataSourcePageNamesFor(ctx context.Context, app core.App, readerID, dataSourceID string, ask dataSourcePageNamesAsk) (dataSourcePageNames, error) {
	names := dataSourcePageNames{Pages: []dataSourcePageName{}}
	source := struct {
		Owner       string `db:"owner"`
		WorkspaceID string `db:"workspace_id"`
		PageID      string `db:"page_id"`
	}{}
	if dataSourceID == "" || len(dataSourceID) > maxGraphIdentifierLength {
		return names, errDataSourcePageNamesNotFound
	}
	// A list picks from no database in the trash. A value naming its pages goes
	// on naming them there, as a relation's cell does.
	listed := ""
	if ask.ids == nil {
		listed = ` AND ` + databaseSourceNotTrashedSQL("[[source]].[[id]]")
	}
	err := app.DB().NewQuery(`
		SELECT [[source]].[[owner]], [[source]].[[workspace_id]], ` + databaseReadPageSQL("[[source]].[[id]]", "[[source]].[[page_id]]") + ` AS [[page_id]] FROM {{leafen_data_sources}} AS [[source]]
		WHERE [[source]].[[id]] = {:id}` + listed).
		Bind(dbx.Params{"id": dataSourceID}).One(&source)
	if errors.Is(err, sql.ErrNoRows) {
		return names, errDataSourcePageNamesNotFound
	}
	if err != nil {
		return names, err
	}
	holder := pageAuthorization{}
	holder.Workspace.OwnerID, holder.Workspace.WorkspaceID = source.Owner, source.WorkspaceID
	access := newRelationTargetPageAccess(app, readerID, holder, "")
	readable := access.readableSource(source.PageID, dataSourceID)
	if access.failed != nil {
		return names, access.failed
	}
	// Closed to them, it names those of its pages that open for them alone.
	var alone []string
	if !readable {
		if alone, err = dataSourcePagesOpenAlone(ctx, app, readerID, source.WorkspaceID, dataSourceID, ask.ids); err != nil {
			return names, err
		}
		if len(alone) == 0 {
			return names, errDataSourcePageNamesNotFound
		}
		names.Alone = true
	}
	if ask.ids == nil {
		if trashed, err := pageInTrashPath(app, source.PageID); err != nil {
			return names, err
		} else if trashed {
			return names, errDataSourcePageNamesNotFound
		}
	}
	params := dbx.Params{"owner": source.Owner, "pageId": source.PageID, "sourceId": dataSourceID, "limit": ask.limit + 1}
	which := ""
	if ask.ids != nil {
		ids, err := json.Marshal(ask.ids)
		if err != nil {
			return names, err
		}
		params["ids"], which = string(ids), ` AND [[row]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))`
	} else {
		which = ` AND ` + databaseRowNotTrashedSQL("[[row]].[[id]]")
		if readable {
			which += databaseRowArchiveScopeSQL("", "[[record]]")
		}
	}
	const edited = `COALESCE([[page]].[[updated]], [[row]].[[updated]])`
	if after := ask.after; after != nil {
		params["afterEdited"], params["afterPosition"], params["afterId"] = after.Edited, after.Position, after.ID
		which += ` AND (` + edited + ` < {:afterEdited} OR (` + edited + ` = {:afterEdited} AND ([[row]].[[position]] > {:afterPosition}
			OR ([[row]].[[position]] = {:afterPosition} AND [[row]].[[id]] > {:afterId}))))`
	}
	// Items out of the reader's sight are left out as the window is found: left
	// out of it after, a window short of its size, or the place it ends at,
	// would tell of them.
	items, err := loadDatabaseRowAccess(app, readerID, []string{dataSourceID})
	if err != nil {
		return names, err
	}
	if !readable {
		// The others asked for are out of sight, there or not: which of them
		// the database holds is not the reader's to know.
		for _, id := range ask.ids {
			if !slices.Contains(alone, id) {
				names.Unseen = append(names.Unseen, id)
			}
		}
		encoded, err := json.Marshal(alone)
		if err != nil {
			return names, err
		}
		params["alone"] = string(encoded)
		which += ` AND [[row]].[[id]] IN (SELECT [[value]] FROM json_each({:alone}))`
	} else if hidden := items.hidden(); len(hidden) > 0 {
		for _, id := range ask.ids {
			if slices.Contains(hidden, id) {
				names.Unseen = append(names.Unseen, id)
			}
		}
		encoded, err := json.Marshal(hidden)
		if err != nil {
			return names, err
		}
		params["hidden"] = string(encoded)
		which += ` AND [[row]].[[id]] NOT IN (SELECT [[value]] FROM json_each({:hidden}))`
	}
	rows := []storedDataSourcePageName{}
	// The window is found first, then named: a title and what its icon shows
	// are read for its pages alone, not for each the order passes over.
	if err := app.DB().NewQuery(`
		SELECT [[listed]].*, COALESCE((
				SELECT json_extract([[title]].[[value]], '$') FROM {{leafen_database_row_values}} [[title]]
				JOIN {{leafen_database_properties}} [[property]] ON [[property]].[[id]] = [[title]].[[property_id]] AND [[property]].[[type]] = 'title'
				WHERE [[title]].[[row_id]] = [[listed]].[[id]] AND [[title]].[[type]] = 'title' LIMIT 1
			), '') AS [[title]],
			EXISTS (SELECT 1 FROM {{leafen_blocks}} [[content_block]] INDEXED BY [[idx_leafen_blocks_page_order]]
				WHERE [[content_block]].[[owner]] = {:owner} AND [[content_block]].[[page_id]] = [[listed]].[[id]]) AS [[has_content]]
		FROM (
			SELECT [[row]].[[id]], [[row]].[[position]], ` + edited + ` AS [[edited]],
				COALESCE([[record]].[[icon]], '') AS [[icon]], COALESCE([[record]].[[icon_type]], '') AS [[icon_type]],
				COALESCE([[record]].[[archived_at]], '') != '' AS [[archived]]
			FROM {{leafen_database_rows}} [[row]]
			LEFT JOIN {{leafen_database_row_pages}} [[page]] ON [[page]].[[row_id]] = [[row]].[[id]]
				AND [[page]].[[owner]] = [[row]].[[owner]] AND [[page]].[[workspace_id]] = [[row]].[[workspace_id]]
			LEFT JOIN {{leafen_pages}} [[record]] ON [[record]].[[id]] = [[row]].[[id]]
			WHERE [[row]].[[owner]] = {:owner} AND [[row]].[[page_id]] = {:pageId} AND [[row]].[[data_source_id]] = {:sourceId}` + which + `
			ORDER BY ` + edited + ` DESC, [[row]].[[position]], [[row]].[[id]] LIMIT {:limit}
		) AS [[listed]]
		ORDER BY [[listed]].[[edited]] DESC, [[listed]].[[position]], [[listed]].[[id]]
	`).Bind(params).All(&rows); err != nil {
		return names, err
	}
	if len(rows) > ask.limit {
		rows = rows[:ask.limit]
		last := rows[len(rows)-1]
		cursor, err := json.Marshal(dataSourcePageNamesCursor{Edited: last.Edited, Position: last.Position, ID: last.ID})
		if err != nil {
			return names, err
		}
		names.NextCursor = base64.RawURLEncoding.EncodeToString(cursor)
	}
	if err := nameDataSourcePagesAsRead(app, readerID, dataSourceID, rows); err != nil {
		return names, err
	}
	names.Pages = make([]dataSourcePageName, 0, len(rows))
	for _, row := range rows {
		names.Pages = append(names.Pages, dataSourcePageName{
			ID: row.ID, Title: row.Title, Icon: row.Icon, IconType: row.IconType, HasContent: row.HasContent, Archived: row.Archived,
			UpdatedAt: time.UnixMilli(row.Edited).UTC().Format("2006-01-02T15:04:05.000Z"),
		})
	}
	names.UntitledRowName, err = databaseUntitledRowNameFor(ctx, app, readerID, dataSourceID)
	return names, err
}

// nameDataSourcePagesAsRead puts the pages' names as their reader reads them,
// and a person's picture on a page of People without an icon of its own, as
// the database's views show it.
func nameDataSourcePagesAsRead(app core.App, readerID, dataSourceID string, rows []storedDataSourcePageName) error {
	titles, items := make(map[string]*string, len(rows)), make([]graphReadItem, len(rows))
	for index := range rows {
		row := &rows[index]
		titles[row.ID] = &row.Title
		items[index] = graphReadItem{Kind: graphReadKindRow, Value: map[string]any{
			"id": row.ID, "dataSourceId": dataSourceID, "icon": row.Icon, "iconType": row.IconType,
		}}
	}
	pageTitlesAsRead(app, readerID, titles, true)
	if err := showPeopleRowPictures(app, items); err != nil {
		return err
	}
	for index := range rows {
		rows[index].Icon, _ = items[index].Value["icon"].(string)
		rows[index].IconType, _ = items[index].Value["iconType"].(string)
	}
	return nil
}
