package app

import (
	"context"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A search's answer from one workspace's rows: each row a result as the
// search window shows it, the person who last edited its page, and the reads
// of the passages it shows (read_log.go). The window's search of one
// workspace answers with one workspace's rows (searchWorkspace), its search
// of every workspace with several workspaces' rows merged
// (workspace_search_everywhere.go).

// workspaceSearchAnswerFailure is a failure making an answer, with the stage
// its error names.
type workspaceSearchAnswerFailure struct {
	stage string
	err   error
}

func (failure workspaceSearchAnswerFailure) Error() string {
	return failure.stage + ": " + failure.err.Error()
}
func (failure workspaceSearchAnswerFailure) Unwrap() error { return failure.err }

func failedAnswering(stage string, err error) error {
	return workspaceSearchAnswerFailure{stage: stage, err: err}
}

// workspaceSearchAnswerError is the window's error for a failure making an
// answer, named by its stage.
func workspaceSearchAnswerError(event *core.RequestEvent, err error) error {
	stage := "answer"
	var failure workspaceSearchAnswerFailure
	if errors.As(err, &failure) {
		stage, err = failure.stage, failure.err
	}
	return workspaceSearchInternalError(event, err, persistentReadWorkspaceSearch, stage, errorCodeWorkspaceSearchFailed, "Couldn't search.")
}

// workspaceSearchAnswered is one workspace's rows as results, in their
// order, with who last edited each and the reads of the passages shown.
type workspaceSearchAnswered struct {
	results []workspaceSearchResult
	editors []string
	reads   []contentRead
}

// answerWorkspaceSearchRows makes a workspace's rows results.
func answerWorkspaceSearchRows(
	ctx context.Context, app core.App, userID, workspaceID string,
	rows []storedWorkspaceSearchResult, keywords workspaceSearchMatch, plainQuery string,
) (workspaceSearchAnswered, error) {
	answered := workspaceSearchAnswered{
		results: make([]workspaceSearchResult, 0, len(rows)), editors: make([]string, 0, len(rows)), reads: []contentRead{},
	}
	// Results carry what the page list carries: who made a page, when, and
	// its wiki verification.
	pageIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.RowContainerPageID == "" && !row.InlineDatabase {
			pageIDs = append(pageIDs, row.PageID)
		}
	}
	wikiMetadata, err := loadWikiPageMetadataSet(app, pageIDs)
	if err != nil {
		return workspaceSearchAnswered{}, failedAnswering("wiki-metadata", err)
	}
	// A database page's path names its inline database.
	locations := newInlineDatabaseLocations(app, userID, workspaceID).reading(ctx)
	sourceCloser := readerCloser(app, userID)
	for _, row := range rows {
		match := workspaceSearchMatchBody
		preview := row.Preview
		// A page is found by its title when its title answers the keywords
		// as the page was found — all of them, or, among the pages matching
		// some, its phrases and some words (workspace_search_keywords.go);
		// it still shows the line of its body holding the most of them, one
		// alone too ("vorquen plistar" shows "vorquen only line one" under the
		// page "W383 Vorquen Plistar one", and under "W383 Vorquen two"). The line
		// shown is
		// always the body's own passage (workspace_search_passage.go), never
		// the folded index.
		if workspaceSearchFoundByTitle(keywords.Keywords, row.Title, row.found) {
			match = workspaceSearchMatchTitle
			if !keywords.Keywords.holdsAny(preview) {
				preview = ""
			}
		}
		// A page found by a word of Korean's morphemes alone has no line
		// from the index, which marks words as written: its line is read.
		if preview != "" || match == workspaceSearchMatchBody && !row.readAs && keywords.Keywords.hasMorphemes() {
			passage := row.passage
			if !row.readAs {
				if passage, err = workspaceSearchOriginalPassage(app, row.PageID, plainQuery); err != nil {
					return workspaceSearchAnswered{}, failedAnswering("preview-line", err)
				}
			}
			if match == workspaceSearchMatchTitle {
				if passage, err = searchPassageWithoutSubPages(app, row.PageID, row.Title, keywords.Keywords, passage); err != nil {
					return workspaceSearchAnswered{}, failedAnswering("preview-sub-pages", err)
				}
			}
			preview = passage.line()
		}
		if row.LastEditedBy != "" {
			answered.editors = append(answered.editors, row.LastEditedBy)
		} else {
			answered.editors = append(answered.editors, row.CreatedBy)
		}
		page := pageResponse{
			ID: row.PageID, WorkspaceID: row.WorkspaceID, Title: row.Title,
			TeamspaceID: row.TeamspaceID,
			Content:     pageContentAnswered(row.Content, true), Revision: row.Revision, Cursor: row.Cursor,
			ParentID: row.ParentID, Position: row.Position, IsLocked: row.IsLocked, LockedBy: row.LockedBy,
			InTrash: row.InTrash, TrashedAt: optionalPageTrashTimestamp(row.TrashedAt),
			ArchivedAt: optionalPageTrashTimestamp(row.ArchivedAt), ArchivedBy: row.ArchivedBy,
			Icon:     row.Icon,
			IconType: row.IconType, Cover: row.Cover,
			CoverPosition: row.CoverPosition,
			Font:          row.Font, SmallText: row.SmallText, FullWidth: row.FullWidth,
			BacklinksDisplay: row.BacklinksDisplay, PageCommentsDisplay: row.PageCommentsDisplay,
			TableOfContentsDisplay: normalizedPageTableOfContentsDisplay(&row.TableOfContentsDisplay), InlineCommentsDisplay: normalizedPageInlineCommentsDisplay(&row.InlineCommentsDisplay),
			Kind:      readPageKind(row.Kind),
			CreatedBy: row.CreatedBy, LastEditedBy: row.LastEditedBy,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
			VerifiedAt: row.VerifiedAt, VerifiedBy: row.VerifiedBy, VerificationExpiresAt: row.VerificationExpiresAt,
		}
		if metadata, isWikiPage := wikiMetadata[row.PageID]; isWikiPage {
			page = applyWikiMetadataToPageResponse(page, metadata)
		}
		// A wiki or a full-page database whose name holds every keyword shows
		// no body line ("W374" finds the wiki "W374 wiki probe" with none, though
		// its home reads "w374 home line"); found by its home's words alone, it
		// shows their line.
		if all, _ := keywords.Keywords.match(row.Title); all && match == workspaceSearchMatchTitle &&
			(page.Kind == pageKindDatabase || page.IsWiki && page.WikiDataSourceID != "") {
			preview = ""
		}
		if page.Kind == pageKindDatabase && !row.InlineDatabase {
			if page.ViewBlock, err = isViewBlockDatabasePage(app, row.PageID); err != nil {
				return workspaceSearchAnswered{}, failedAnswering("view-block", err)
			}
		}
		rowResult := workspaceSearchRow(row)
		if rowResult != nil {
			location, err := locations.ofRow(rowResult)
			if err != nil {
				return workspaceSearchAnswered{}, failedAnswering("row-location", err)
			}
			rowResult.InlineDatabase, rowResult.DatabaseTitle = location.Inline, location.Title
			// A row is called by its database's word for its untitled pages,
			// and so is a template with neither a title nor a name of its own.
			rowResult.Template = row.Template
			page.UntitledName = location.UntitledRow
		}
		// A database held in a page's body opens alone, as its own page; one of
		// several sources, full-page too, is listed once for each source
		// (workspace_search_database_sources.go).
		database, err := workspaceSearchDatabaseOf(app, sourceCloser, row, page)
		if err != nil {
			return workspaceSearchAnswered{}, failedAnswering("database-sources", err)
		}
		dataSourceID := ""
		if rowResult != nil {
			dataSourceID = rowResult.DataSourceID
		}
		file, err := workspaceSearchFileOf(app, row.PageID, dataSourceID, preview)
		if err != nil {
			return workspaceSearchAnswered{}, failedAnswering("file", err)
		}
		// The page's other files holding a keyword, said beside the file named.
		if file != nil {
			if file.Others, err = workspaceSearchOtherFiles(app, row.PageID, file.BlockID, plainQuery); err != nil {
				return workspaceSearchAnswered{}, failedAnswering("other-files", err)
			}
		}
		// A page found by its body opens at its line's block, found when the
		// result is opened (workspace_search_block.go).
		answered.results = append(answered.results, workspaceSearchResult{
			Match: match, Page: page, Preview: preview, Row: rowResult, Database: database, Partial: row.Partial, File: file,
			Tier: workspaceSearchResultTier(row.found),
		})
		// A result's passage is a read of its page for the read log (read_log.go).
		if preview != "" {
			answered.reads = append(answered.reads, contentRead{Kind: "page", ID: row.PageID, How: contentReadList})
		}
	}
	return answered, nil
}

// finishWorkspaceSearchAnswer gives each result's title its spans as its
// reader reads them, for its custom emoji to be drawn, as the sidebar's
// (page_title_spans.go), says whether its body holds anything
// (page_has_content.go) and, an untitled database of several sources, their
// titles (full_page_database_sources_name.go); and names the people who last
// edited the results' pages.
func finishWorkspaceSearchAnswer(app core.App, userID string, response *workspaceSearchResponse, editors []string) error {
	resultPages := make([]*pageResponse, len(response.Results))
	for index := range response.Results {
		resultPages[index] = &response.Results[index].Page
	}
	pagesTitleSpansAsRead(app, userID, resultPages)
	closer, inline := readerCloser(app, userID), []*pageResponse{}
	for index, result := range response.Results {
		if result.Database != nil && result.Database.ContainerID == result.Page.ID {
			inline = append(inline, resultPages[index])
		}
	}
	if err := errors.Join(inlineDatabaseTitleSpansAsRead(app, closer, inline), withPageContents(app, resultPages), nameUntitledDatabasesBySources(app, closer, resultPages)); err != nil {
		return failedAnswering("contents", err)
	}
	profiles, err := readCanonicalActorProfiles(app, editors)
	if err != nil {
		return failedAnswering("editors", err)
	}
	for _, profile := range profiles {
		response.Actors = append(response.Actors, workspaceSearchActor{
			UserID: profile.UserID, DisplayName: profile.DisplayName, Avatar: profile.Avatar,
		})
	}
	return nil
}
