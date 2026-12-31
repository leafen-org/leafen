package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databaseQuerySourcePage is the page a query reads its rows from: the data
// source's own page. A request may name instead the page a linked view of
// that source sits in — a database shown in another page or in a row's page
// — or a linked view on the source's page; the screen shows those views'
// rows, so the query reads them from the source too, once the reader may
// read every page involved. Anything else is left as asked, to be refused
// where the query loads.
func databaseQuerySourcePage(app core.App, principalID, pageID string, input databaseQueryRequest) (string, error) {
	dataSourceID := strings.TrimSpace(input.DataSourceID)
	if dataSourceID == "" {
		return pageID, nil
	}
	sourcePage := ""
	if err := app.DB().NewQuery(`
		SELECT ` + dataSourceReadPageSQL + ` FROM {{leafen_data_sources}}
		WHERE [[id]] = {:id} AND ` + databaseSourceNotTrashedSQL("{:id}") + `
	`).Bind(dbx.Params{"id": dataSourceID}).Row(&sourcePage); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return pageID, nil
		}
		return "", err
	}
	viewPage := ""
	if input.ViewID != nil && strings.TrimSpace(*input.ViewID) != "" {
		if err := app.DB().NewQuery(`
			SELECT ` + databaseViewReadPageSQL("{{leafen_database_views}}") + ` FROM {{leafen_database_views}}
			WHERE [[id]] = {:id} AND [[data_source_id]] = {:dataSourceId}
		`).Bind(dbx.Params{"id": strings.TrimSpace(*input.ViewID), "dataSourceId": dataSourceID}).Row(&viewPage); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return pageID, nil
			}
			return "", err
		}
	}
	if pageID == sourcePage && (viewPage == "" || viewPage == pageID) {
		return pageID, nil
	}
	if pageID != sourcePage && viewPage != pageID {
		// The page asked for must hold a view of the source.
		var held int
		if err := app.DB().NewQuery(`
			SELECT COUNT(*) FROM {{leafen_database_views}}
			WHERE [[page_id]] = {:pageId} AND [[data_source_id]] = {:dataSourceId}
		`).Bind(dbx.Params{"pageId": pageID, "dataSourceId": dataSourceID}).Row(&held); err != nil {
			return "", err
		}
		if held == 0 {
			return pageID, nil
		}
	}
	for _, page := range []string{pageID, sourcePage, viewPage} {
		if page == "" {
			continue
		}
		if _, err := authorizePage(app, principalID, page, permissionWorkspaceRead); err != nil {
			if isPermissionDenied(err) {
				return "", graphNotFoundError()
			}
			return "", err
		}
	}
	return sourcePage, nil
}

// databaseViewConfigOnPage binds a view's "현재 페이지" filter values to the
// page the view sits in — a linked view's own page, not its source's —
// wherever a view's config is read for a query, so a database in a row's
// page lists that row's items as its screen does.
func databaseViewConfigOnPage(raw, pageID string) string {
	if pageID == "" || !strings.Contains(raw, "leafen.current_page") {
		return raw
	}
	var value any
	if json.Unmarshal([]byte(raw), &value) != nil {
		return raw
	}
	bound, err := json.Marshal(bindDatabaseViewCurrentPage(value, pageID))
	if err != nil {
		return raw
	}
	return string(bound)
}

func bindDatabaseViewCurrentPage(value any, pageID string) any {
	switch typed := value.(type) {
	case map[string]any:
		if kind, _ := typed["kind"].(string); kind == "leafen.current_page" {
			return pageID
		}
		for key, item := range typed {
			typed[key] = bindDatabaseViewCurrentPage(item, pageID)
		}
		return typed
	case []any:
		for index, item := range typed {
			typed[index] = bindDatabaseViewCurrentPage(item, pageID)
		}
		return typed
	}
	return value
}

var errDatabaseViewConfigInvalid = errors.New("database view config invalid")

// databaseQueryCheckboxRulesAsRead is a filter group whose checkbox rules
// with no value chosen read as "unchecked": a checkbox has no third value.
func databaseQueryCheckboxRulesAsRead(group databaseQueryFilterGroup, checkboxes map[string]bool) databaseQueryFilterGroup {
	read := group
	read.Filters = make([]databaseQueryFilter, len(group.Filters))
	for index, filter := range group.Filters {
		if checkboxes[filter.PropertyID] && databaseQueryRawValue(filter.Value) == nil {
			filter.Value = json.RawMessage("false")
		}
		read.Filters[index] = filter
	}
	read.Groups = make([]databaseQueryFilterGroup, len(group.Groups))
	for index := range group.Groups {
		read.Groups[index] = databaseQueryCheckboxRulesAsRead(group.Groups[index], checkboxes)
	}
	return read
}

// databaseViewQueryTerms are the filters, sorts and search a saved view
// shows its rows under, as its screen does: its filter group (or the older
// flat filters), and the filter bar's terms on properties the source still
// has, all of them together. Every query of a view reads them here — a
// view's own query, the Notion-compatible view query and the MCP's view mode.
// A checkbox rule of the filter group with no value chosen yet reads as
// "unchecked" (checkboxes names the source's checkbox properties), where a
// filter bar term on a checkbox still waits for its value.
func databaseViewQueryTerms(raw string, known []string, checkboxes map[string]bool) (*databaseQueryFilterGroup, []databaseQuerySort, *string, error) {
	config := struct {
		Search            string                    `json:"search"`
		FilterGroup       *databaseQueryFilterGroup `json:"filterGroup"`
		Filters           []databaseQueryFilter     `json:"filters"`
		FilterConjunction string                    `json:"filterConjunction"`
		QuickFilters      []json.RawMessage         `json:"quickFilters"`
		Sorts             []databaseQuerySort       `json:"sorts"`
	}{}
	if json.Unmarshal([]byte(raw), &config) != nil {
		return nil, nil, nil, errDatabaseViewConfigInvalid
	}
	groups := []databaseQueryFilterGroup{}
	hasTerms := func(group *databaseQueryFilterGroup) bool {
		return group != nil && (len(group.Filters) > 0 || len(group.Groups) > 0)
	}
	if hasTerms(config.FilterGroup) {
		groups = append(groups, databaseQueryCheckboxRulesAsRead(*config.FilterGroup, checkboxes))
	} else if len(config.Filters) > 0 {
		conjunction := databaseQueryConjunctionAnd
		if config.FilterConjunction == databaseQueryConjunctionOr {
			conjunction = databaseQueryConjunctionOr
		}
		groups = append(groups, databaseQueryCheckboxRulesAsRead(databaseQueryFilterGroup{Conjunction: conjunction, Filters: config.Filters}, checkboxes))
	}
	if len(config.QuickFilters) > 0 {
		quick := databaseQueryFilterGroup{Conjunction: databaseQueryConjunctionAnd}
		for _, raw := range config.QuickFilters {
			term := databaseQueryFilterGroup{}
			if json.Unmarshal(raw, &term) == nil && term.Conjunction != "" {
				if notionViewQueryGroupNamesProperty(term, known) {
					quick.Groups = append(quick.Groups, term)
				}
				continue
			}
			filter := databaseQueryFilter{}
			if json.Unmarshal(raw, &filter) != nil {
				return nil, nil, nil, errDatabaseViewConfigInvalid
			}
			if slices.Contains(known, filter.PropertyID) {
				quick.Filters = append(quick.Filters, filter)
			}
		}
		if hasTerms(&quick) {
			groups = append(groups, quick)
		}
	}
	var search *string
	if config.Search != "" {
		search = &config.Search
	}
	switch len(groups) {
	case 0:
		return nil, config.Sorts, search, nil
	case 1:
		return &groups[0], config.Sorts, search, nil
	}
	return &databaseQueryFilterGroup{Conjunction: databaseQueryConjunctionAnd, Groups: groups}, config.Sorts, search, nil
}

// databaseNaturalOrder is the order a query's rows take when it has no
// sorts, and that breaks its sorts' ties: the order its view shows them in,
// as the screen keeps a view's own order
// (web/src/components/database/viewRowOrder.ts). A view kept since keeps
// `rowOrder`: empty, the newest rows first; with rows placed, those in that
// order and the rest right after them, newest first, as a view shows rows
// it has not placed — made through the API or in another view. A view
// from before keeps the rows' own positions. A query
// naming no view takes its source's first view. A Public API connection's
// query takes no view's order: its rows come newest first by their created
// times, ties too, whatever order a view keeps (a row placed between
// others on the screen still comes first, and an edit moves none); sorted by
// when rows were made or last changed, those of one change, made at one
// time, come as the source's first view has them, as on its screen
// (databaseSortsByRowTimes). Rows of
// one created time come in the order of their IDs (the rows one
// notion-create-pages call makes share its time and read back so, in rows
// and view mode alike, after a row made later).
type databaseNaturalOrder struct {
	Mode   string
	Placed map[string]int
	// Order is the placed rows' ids in their order, as the view keeps them.
	Order []string
}

const (
	databaseNaturalOrderPosition = ""
	databaseNaturalOrderNewest   = "newest"
	databaseNaturalOrderPlaced   = "placed"
)

func parseDatabaseNaturalOrder(raw string) databaseNaturalOrder {
	config := struct {
		RowOrder *[]string `json:"rowOrder"`
	}{}
	if json.Unmarshal([]byte(raw), &config) != nil || config.RowOrder == nil {
		return databaseNaturalOrder{}
	}
	if len(*config.RowOrder) == 0 {
		return databaseNaturalOrder{Mode: databaseNaturalOrderNewest}
	}
	return databaseNaturalOrderOf(*config.RowOrder)
}

// databaseNaturalOrderOf is the order of a view that placed its rows as ids
// says. A row placed twice keeps its first place; the order lists each row
// once, so reading rows from it never gives one twice.
func databaseNaturalOrderOf(ids []string) databaseNaturalOrder {
	placed := make(map[string]int, len(ids))
	order := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, seen := placed[id]; !seen {
			placed[id] = len(order)
			order = append(order, id)
		}
	}
	return databaseNaturalOrder{Mode: databaseNaturalOrderPlaced, Placed: placed, Order: order}
}

// loadDatabaseNaturalOrder reads the order of a query's view, or of its
// source's first view when it names none; a Public API connection's reading
// reads none (databaseQueryMentions.newest).
func loadDatabaseNaturalOrder(app core.App, job storedDatabaseQueryJob, viewConfig string) (databaseNaturalOrder, error) {
	if job.mentions.newest {
		return databaseNaturalOrder{Mode: databaseNaturalOrderNewest}, nil
	}
	if job.ViewID != "" {
		return parseDatabaseNaturalOrder(viewConfig), nil
	}
	params := dbx.Params{"owner": job.ContentOwnerID, "pageId": job.PageID, "dataSourceId": job.DataSourceID}
	pages, err := databasePartPagesSQL(app, params, "pageId")
	if err != nil {
		return databaseNaturalOrder{}, err
	}
	config := ""
	if err := app.DB().NewQuery(`
		SELECT [[config]] FROM {{leafen_database_views}}
		WHERE [[owner]] = {:owner} AND [[page_id]] IN (` + pages + `) AND [[data_source_id]] = {:dataSourceId}
		ORDER BY [[position]], [[id]] LIMIT 1
	`).Bind(params).Row(&config); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return databaseNaturalOrder{}, nil
		}
		return databaseNaturalOrder{}, err
	}
	return parseDatabaseNaturalOrder(config), nil
}
