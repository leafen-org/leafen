package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var (
	errPublicContentInvalid          = errors.New("public content invalid")
	errPublicContentNotFound         = errors.New("public content not found")
	errPublicContentRevisionConflict = errors.New("public content revision conflict")
)

const (
	publicContentCursorPages  = "pages"
	publicContentCursorGraph  = "graph"
	publicContentCursorSearch = "search"
)

type publicContentCursor struct {
	Scope          string `json:"scope"`
	AuthorityID    string `json:"authorityId"`
	SourceRevision int    `json:"sourceRevision"`
	PageID         string `json:"pageId,omitempty"`
	QueryHash      string `json:"queryHash,omitempty"`
	Value          string `json:"value"`
}

type storedPublicSiteConfiguration struct {
	ID                string `db:"id"`
	Slug              string `db:"slug"`
	Title             string `db:"title"`
	Description       string `db:"description"`
	Theme             string `db:"theme"`
	ShowBreadcrumbs   int    `db:"show_breadcrumbs"`
	FaviconFileID     string `db:"favicon_file_id"`
	ShowSearch        int    `db:"show_search"`
	ShowBranding      int    `db:"show_branding"`
	NavigationPageIDs string `db:"navigation_page_ids"`
	AllowDuplicate    int    `db:"allow_duplicate"`
	ShowShare         int    `db:"show_share"`
}

// readPublicContentSnapshot reads a public page's window; viewSecret is the
// secret a view link opens with, from the request's header.
func readPublicContentSnapshot(
	app core.App,
	input publicContentSnapshotRequest,
	viewSecret string,
) (publicContentSnapshotResponse, error) {
	response := publicContentSnapshotResponse{}
	err := app.RunInTransaction(func(txApp core.App) error {
		var err error
		response, err = readPublicContentSnapshotTransaction(txApp, input, viewSecret)
		return err
	})
	return response, err
}

// authorizePublicContentPage is what any read of public content checks first:
// the source is still public (a share or view link not removed or expired, a
// site still published), the page is in it and not in the trash. A visitor's
// open tab asks it again (the "check" action), so a link taken away closes
// the tab's page.
func authorizePublicContentPage(
	app core.App,
	input *publicContentSnapshotRequest,
	viewSecret string,
	now time.Time,
) (publicVisibilityAuthorization, *publicViewPresentation, *core.Record, error) {
	input.Action = strings.TrimSpace(input.Action)
	input.SourceKind = strings.TrimSpace(input.SourceKind)
	input.Token = strings.TrimSpace(input.Token)
	input.SiteSlug = strings.TrimSpace(input.SiteSlug)
	input.PageID = strings.TrimSpace(input.PageID)
	if input.SourceKind == publicContentSourceSite && input.SiteSlug == "" {
		return publicVisibilityAuthorization{}, nil, nil, errPublicContentNotFound
	}
	if err := publicContentSnapshotRefusal(*input); err != nil {
		return publicVisibilityAuthorization{}, nil, nil, err
	}

	requestedPageIDs := []string{}
	if input.PageID != "" {
		requestedPageIDs = append(requestedPageIDs, input.PageID)
	}
	var authorization publicVisibilityAuthorization
	var view *publicViewPresentation
	var err error
	if input.SourceKind == publicContentSourceView {
		authorization, view, err = authorizeViewLink(app, input.Token, viewSecret, requestedPageIDs, now)
	} else if input.SourceKind == publicContentSourceShare {
		authorization, err = authorizePublicSharePages(app, input.Token, requestedPageIDs, now)
	} else {
		authorization, err = authorizePublicSitePages(app, input.SiteSlug, requestedPageIDs, now)
	}
	if errors.Is(err, errPublicVisibilityNotFound) && input.PageID != "" && input.SourceKind != publicContentSourceView {
		authorization, err = authorizePublicDatabaseRootRead(app, *input, now)
	}
	if err != nil {
		return publicVisibilityAuthorization{}, nil, nil, err
	}
	if input.SourceRevision != nil && *input.SourceRevision != authorization.SourceRevision {
		return publicVisibilityAuthorization{}, nil, nil, errPublicContentRevisionConflict
	}
	pageID := input.PageID
	if pageID == "" {
		pageID = authorization.RootPageID
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return publicVisibilityAuthorization{}, nil, nil, errPublicContentNotFound
		}
		return publicVisibilityAuthorization{}, nil, nil, err
	}
	// A page in the trash, or under one, is no longer published.
	if trashed, err := pageInTrashPath(app, pageID); err != nil {
		return publicVisibilityAuthorization{}, nil, nil, err
	} else if trashed {
		return publicVisibilityAuthorization{}, nil, nil, errPublicContentNotFound
	}
	return authorization, view, page, nil
}

// checkPublicContentSource answers a visitor's open tab: whether what it
// shows is still public, and at which revision. It reads no content and
// counts no read.
func checkPublicContentSource(app core.App, input publicContentCheckRequest, viewSecret string) (publicContentCheckResponse, error) {
	if action := strings.TrimSpace(input.Action); action != publicContentActionCheck {
		return publicContentCheckResponse{}, refuse(errPublicContentInvalid, "action is %s, not %q", publicContentActionCheck, action)
	}
	snapshot := publicContentSnapshotRequest{
		Action: publicContentActionSnapshot, SourceKind: input.SourceKind,
		Token: input.Token, SiteSlug: input.SiteSlug, PageID: input.PageID,
	}
	authorization, _, _, err := authorizePublicContentPage(app, &snapshot, viewSecret, time.Now().UTC())
	if err != nil {
		return publicContentCheckResponse{}, err
	}
	return publicContentCheckResponse{SourceRevision: authorization.SourceRevision}, nil
}

func readPublicContentSnapshotTransaction(
	app core.App,
	input publicContentSnapshotRequest,
	viewSecret string,
) (publicContentSnapshotResponse, error) {
	now := time.Now().UTC()
	authorization, view, page, err := authorizePublicContentPage(app, &input, viewSecret, now)
	if err != nil {
		return publicContentSnapshotResponse{}, err
	}
	pageID := page.Id

	pagesCursor, err := decodePublicContentCursor(input.PagesCursor, publicContentCursorPages, authorization, "", "")
	if err != nil {
		return publicContentSnapshotResponse{}, refusalAt(err, "pagesCursor ")
	}
	pages, pagesNextCursor, pagesHasMore, err := loadPublicContentPages(app, authorization, pagesCursor, page)
	if err != nil {
		return publicContentSnapshotResponse{}, refusalAt(err, "pagesCursor ")
	}
	graphCursor, err := decodePublicContentCursor(input.GraphCursor, publicContentCursorGraph, authorization, pageID, "")
	if err != nil {
		return publicContentSnapshotResponse{}, refusalAt(err, "graphCursor ")
	}
	graph, err := loadPublicContentGraphWindow(app, input, viewSecret, authorization, pageID, graphCursor, now)
	if err != nil {
		return publicContentSnapshotResponse{}, err
	}
	// A database page's first window carries its row, its properties and
	// the layout they are drawn in.
	var pageLayout *databasePageLayout
	if graphCursor == "" && page.GetString("data_source_id") != "" {
		rowItems, err := loadPublicDatabasePageItems(app, authorization.Workspace.GetString("owner"), pageID)
		if err != nil {
			return publicContentSnapshotResponse{}, err
		}
		graph.Items = append(rowItems, graph.Items...)
		var holders []string
		pageLayout, holders, err = loadPublicDatabasePageLayout(app, page.GetString("data_source_id"), func(pageIDs []string) bool {
			return publicContentPagesShown(app, input, viewSecret, pageIDs, now)
		})
		if err != nil {
			return publicContentSnapshotResponse{}, err
		}
		tabItems, err := loadPublicLayoutTabItems(app, authorization.Workspace.GetString("owner"), pageLayout, holders, graph.Items)
		if err != nil {
			return publicContentSnapshotResponse{}, err
		}
		graph.Items = append(graph.Items, tabItems...)
	}
	// A visitor sees each database property at its level for everyone, a view
	// link no more than its maker too (public_content_property_access.go).
	graph.Items, err = redactPublicGraphItems(app, authorization, pageID, graph.Items)
	if err != nil {
		return publicContentSnapshotResponse{}, err
	}
	// Then the pages its rows' relations name out of it (public_content_related_rows.go).
	graph.Items, err = withPublicRelatedRows(app, authorization, pageID, graph.Items, now, func(pageIDs []string) bool {
		return publicContentPagesShown(app, input, viewSecret, pageIDs, now)
	})
	if err != nil {
		return publicContentSnapshotResponse{}, err
	}
	// Nor when a value kept from them was changed, in those pages too (public_content_row_edits.go).
	pageAsTold, err := withoutKeptRowEdits(app, authorization, page, graph.Items)
	if err != nil {
		return publicContentSnapshotResponse{}, err
	}
	graph.Items, err = projectPublicBlockText(app, pageID, graphItemsAsTheyStand(graph.Items))
	if err != nil {
		return publicContentSnapshotResponse{}, err
	}
	graph.Items, err = projectPublicPageLinks(app, authorization, pageID, graph.Items, now)
	if err != nil {
		return publicContentSnapshotResponse{}, err
	}
	graph.Items, err = projectPublicMentions(app, authorization, pageID, graph.Items, now)
	if err != nil {
		return publicContentSnapshotResponse{}, err
	}
	graph.Items, err = projectPublicCustomEmoji(app, input.SourceKind, authorization, graph.Items, now)
	if err != nil {
		return publicContentSnapshotResponse{}, err
	}
	if err := publicWikiRowsAsViewed(app, graph.Items); err != nil {
		return publicContentSnapshotResponse{}, err
	}
	graphNextCursor, err := wrapPublicContentGraphCursor(authorization, pageID, graph.NextCursor)
	if err != nil {
		return publicContentSnapshotResponse{}, err
	}
	people, err := publicGraphPeople(app, authorization.WorkspaceID, graph.Items) // The people its rows name, by name (public_content_people.go).
	if err != nil {
		return publicContentSnapshotResponse{}, err
	}

	pageResponse, err := pageRecordResponseWithWiki(app, page)
	if err != nil {
		return publicContentSnapshotResponse{}, err
	}
	pageAsTold(&pageResponse)
	if err := publicPageVerificationAsRead(app, authorization, &pageResponse); err != nil {
		return publicContentSnapshotResponse{}, err
	}
	if err := publicSummariesMarked(app, authorization, pages, now); err != nil {
		return publicContentSnapshotResponse{}, err
	}
	// A database published alone is read at its page as the database alone,
	// none of the page's own name, look or words (public_database_root.go).
	if alone := authorization.databasesAlone(pageID); alone != nil {
		pageResponse = pageResponseOfDatabasesAlone(page, alone)
	}
	// Its names as its visitor reads them (public_content_names.go).
	closer := publicVisitorCloser(app, authorization, now, pageID)
	if authorization.databasesAlone(pageID) == nil {
		publicPageAsRead(app, closer, &pageResponse)
	}
	publicListedAsRead(app, closer, authorization, pages)
	publicGraphNamesAsRead(graph.Items, closer)
	if err := heldItemsAsPublic(app, page.GetString("workspace"), graph.Items); err != nil {
		return publicContentSnapshotResponse{}, err
	}
	graphMadeNameAsRead(app, closer, pageID, graph.Items)
	// Their titles' emoji show to the visitor (public_content_custom_emoji.go).
	customEmoji, err := publicReadTitleCustomEmoji(app, input.SourceKind, authorization, now, &pageResponse, pages)
	if err != nil {
		return publicContentSnapshotResponse{}, err
	}
	response := publicContentSnapshotResponse{
		SourceKind: input.SourceKind, AuthorityID: authorization.AuthorityID,
		RootPageID: authorization.RootPageID, SourceRevision: authorization.SourceRevision,
		Page: pageResponse, Pages: pages, PagesNextCursor: pagesNextCursor,
		PagesHasMore: pagesHasMore, Graph: graph.Items,
		GraphNextCursor: graphNextCursor, GraphHasMore: graph.HasMore, View: view, CustomEmoji: customEmoji,
		PageLayout: pageLayout, People: people, WorkdayCalendar: publicWorkdayCalendar(app, page),
	}
	if input.SourceKind == publicContentSourceSite {
		response.Site, err = loadPublicSiteConfiguration(app, authorization)
		if err != nil {
			return publicContentSnapshotResponse{}, err
		}
	}
	// A web link that lets the organization's people comment or edit says
	// so, for them to work in the page in the app (page_link_access.go).
	if input.SourceKind == publicContentSourceShare {
		var role string
		if err := app.DB().NewQuery(`SELECT [[role]] FROM {{leafen_public_share_links}} WHERE [[id]]={:id}`).
			Bind(dbx.Params{"id": authorization.AuthorityID}).Row(&role); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return publicContentSnapshotResponse{}, err
		}
		if role == "comment" || role == "edit" {
			response.LinkRole = role
		}
	}
	// The pictures other sites keep that it draws (public_content_pictures.go).
	response.Pictures, err = publicPictureSignatures(app, response)
	if err != nil {
		return publicContentSnapshotResponse{}, err
	}
	// The mark a tab that follows the page says it has read (public_content_follow.go).
	marks, err := marksOfPublicContentWindow(response, graphCursor == "")
	response.Mark = marks.window
	return response, err
}

func searchPublicSiteContent(
	app core.App,
	input publicContentSearchRequest,
) (publicContentSearchResponse, error) {
	response := publicContentSearchResponse{}
	err := runReadSnapshot(context.Background(), app, func(txApp core.App) error {
		var err error
		response, err = searchPublicSiteContentTransaction(txApp, input)
		return err
	})
	return response, err
}

func searchPublicSiteContentTransaction(
	app core.App,
	input publicContentSearchRequest,
) (publicContentSearchResponse, error) {
	input.Action = strings.TrimSpace(input.Action)
	input.SiteSlug = strings.TrimSpace(input.SiteSlug)
	input.Query = strings.TrimSpace(input.Query)
	if input.SiteSlug == "" {
		return publicContentSearchResponse{}, errPublicContentNotFound
	}
	if err := publicContentSearchRefusal(input); err != nil {
		return publicContentSearchResponse{}, err
	}
	authorization, err := authorizePublicSitePages(app, input.SiteSlug, nil, time.Now().UTC())
	if err != nil {
		return publicContentSearchResponse{}, err
	}
	if input.SourceRevision != authorization.SourceRevision {
		return publicContentSearchResponse{}, errPublicContentRevisionConflict
	}
	configuration, err := loadPublicSiteConfiguration(app, authorization)
	if err != nil {
		return publicContentSearchResponse{}, err
	}
	if !configuration.ShowSearch {
		return publicContentSearchResponse{}, errPublicContentNotFound
	}
	// A window read on by a cursor goes on in its own sort and no other.
	queryHash := publicContentQueryHash(input.Query)
	if input.Sort != "" && input.Sort != publicSiteSearchSortBest {
		queryHash = publicContentQueryHash(input.Sort + "\x00" + input.Query)
	}
	cursor, err := decodePublicContentCursor(
		input.Cursor, publicContentCursorSearch, authorization, "", queryHash,
	)
	if err != nil {
		return publicContentSearchResponse{}, refusalAt(err, "cursor ")
	}
	keptEdits, err := loadPublicSiteRowEdits(app, authorization)
	if err != nil {
		return publicContentSearchResponse{}, err
	}
	rows, err := loadPublicContentSearchRows(app, authorization, keptEdits, input.Query, input.Sort, cursor)
	if err != nil {
		return publicContentSearchResponse{}, err
	}
	hasMore := len(rows) > maxPublicContentSearchResults
	if hasMore {
		rows = rows[:maxPublicContentSearchResults]
	}
	// Each found as its title is searched, named as the visitor reads it
	// (public_content_names.go); one they read without a name isn't found
	// (public_content_made_names.go).
	now := time.Now().UTC()
	closer := publicVisitorCloser(app, authorization, now)
	reading, err := readPublicSiteSearchPages(app, authorization, closer, rows, input.Query)
	if err != nil {
		return publicContentSearchResponse{}, err
	}
	results := publicSearchNamed(app, closer, publicSearchFound(app, publicContentPageSummaries(rows), rows, input.Query, reading.byBody))
	if _, byTime := publicSiteSearchTimeOrders[input.Sort]; !byTime {
		results = reading.titlesFirst(results)
	}
	if err := publicSummariesMarked(app, authorization, results, now); err != nil {
		return publicContentSearchResponse{}, err
	}
	publicSummariesAsRead(app, closer, results)
	customEmoji, err := publicReadTitleCustomEmoji(app, publicContentSourceSite, authorization, now, nil, results)
	if err != nil {
		return publicContentSearchResponse{}, err
	}
	hits, err := reading.hits(app, results, keptEdits)
	if err != nil {
		return publicContentSearchResponse{}, err
	}
	response := publicContentSearchResponse{
		SearchResults: results, HasMore: hasMore,
		SourceRevision: authorization.SourceRevision, CustomEmoji: customEmoji, Hits: hits,
	}
	if response.Pictures, err = publicPictureSignatures(app, results); err != nil {
		return publicContentSearchResponse{}, err
	}
	if hasMore {
		next, err := encodePublicContentCursor(publicContentCursor{
			Scope: publicContentCursorSearch, AuthorityID: authorization.AuthorityID,
			SourceRevision: authorization.SourceRevision, QueryHash: queryHash,
			Value: rows[len(rows)-1].SortKey,
		})
		if err != nil {
			return publicContentSearchResponse{}, err
		}
		response.NextCursor = &next
	}
	return response, nil
}

func loadPublicSiteConfiguration(
	app core.App,
	authorization publicVisibilityAuthorization,
) (*publicSiteConfiguration, error) {
	if authorization.SiteID == "" {
		return nil, errPublicContentNotFound
	}
	stored := storedPublicSiteConfiguration{}
	err := app.DB().NewQuery(`
		SELECT [[id]], [[slug]], [[title]], [[description]], [[theme]],
			[[show_breadcrumbs]], [[show_search]], [[show_branding]], [[navigation_page_ids]],
			[[favicon_file_id]], [[allow_duplicate]], [[show_share]]
		FROM {{leafen_public_sites}}
		WHERE [[id]] = {:siteId} AND [[share_link_id]] = {:authorityId}
			AND [[workspace_id]] = {:workspaceId} AND [[root_page_id]] = {:rootPageId}
			AND [[root_container_id]] = {:rootContainerId} AND [[published]] = 1
		LIMIT 2
	`).Bind(dbx.Params{
		"siteId": authorization.SiteID, "authorityId": authorization.AuthorityID, "workspaceId": authorization.WorkspaceID,
		"rootPageId": authorization.RootPageID, "rootContainerId": authorization.RootContainerID,
	}).One(&stored)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errPublicContentNotFound
		}
		return nil, err
	}
	if len(stored.NavigationPageIDs) > maxPublicContentRequestBytes {
		return nil, errPublicContentNotFound
	}
	navigationPageIDs := []string{}
	if err := json.Unmarshal([]byte(stored.NavigationPageIDs), &navigationPageIDs); err != nil ||
		len(navigationPageIDs) > maxPublicContentSnapshotPages {
		return nil, errPublicContentNotFound
	}
	if navigationPageIDs, err = publicSiteNavigationShown(app, authorization, navigationPageIDs); err != nil {
		return nil, err
	}
	// A site with no title of its own goes by its page's, as the page is
	// named now (2026-10-16: it kept the name the page had when published).
	title := strings.TrimSpace(stored.Title)
	if title == "" {
		title, _ = publicPageTitleAndCover(app, authorization, authorization.RootPageID)
	}
	return &publicSiteConfiguration{
		ID: stored.ID, Slug: stored.Slug, Title: title,
		Description: stored.Description, Theme: stored.Theme,
		ShowBreadcrumbs: stored.ShowBreadcrumbs == 1, ShowSearch: stored.ShowSearch == 1,
		ShowBranding: stored.ShowBranding == 1, NavigationPageIDs: navigationPageIDs,
		FaviconURL:     publicSiteFaviconURL(stored.Slug, stored.FaviconFileID),
		AllowDuplicate: stored.AllowDuplicate == 1,
		ShowShare:      stored.ShowShare == 1,
	}, nil
}

func publicContentQueryHash(query string) string {
	digest := sha256.Sum256([]byte(query))
	return hex.EncodeToString(digest[:])
}
