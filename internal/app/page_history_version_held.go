package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// pageHistoryVersionHeld is a version as its preview reads it beside the page
// now: its blocks and databases, without its text, and the page's blocks now
// with its structure, nil for a page with none; what the version was of a
// wiki, and the wiki the page is.
type pageHistoryVersionHeld struct {
	PageID    string
	Cursor    int
	At        int64
	State     pageHistoryMaterializedState
	Then, Now map[string]structuralBlockMetadata
	Structure *crdt.Doc
	WikiThen  pageHistoryWikiThen
	Wiki      wikiDatabaseOnPage
}

func readPageHistoryVersionHeld(app core.App, pageID string, versionCursor int, at int64) (pageHistoryVersionHeld, error) {
	version := pageHistoryVersionHeld{PageID: pageID, Cursor: versionCursor, At: at, Now: map[string]structuralBlockMetadata{}}
	// The structure and databases alone: the text isn't read.
	var err error
	if version.State, err = materializePageHistoryParts(app, pageID, versionCursor, pageHistoryReplayStructure); err != nil {
		return version, err
	}
	if version.Then, err = structuralMetadata(version.State.Structural); err != nil {
		return version, err
	}
	// The page's blocks now, which a restore keeping its databases keeps.
	current, found, err := loadYgoStructuralDoc(app, pageID)
	if err != nil {
		return version, err
	}
	if found {
		version.Structure = current
		if version.Now, err = structuralMetadata(current); err != nil {
			return version, err
		}
	}
	owner, err := pageHistoryDatabaseOwner(app, pageID)
	if err != nil {
		return version, err
	}
	if version.Wiki, err = loadWikiDatabaseOnPage(app, owner, pageID); err != nil {
		return version, err
	}
	version.WikiThen, err = readPageHistoryWikiThen(app, pageID, version.Wiki, version.Then, at)
	return version, err
}

// rowsThen is what the version's databases' rows are read at.
func (version pageHistoryVersionHeld) rowsThen() *pageHistoryThen {
	return &pageHistoryThen{PageID: version.PageID, Cursor: version.Cursor, At: version.At}
}

// turnedWikiDatabase reports whether a database is a wiki's the page was or
// is on the other side of its turn from the version: restoring the version
// takes it back or away with the wiki, so it is none of the page's databases
// to choose about, nor drawn as one in the version.
func (version pageHistoryVersionHeld) turnedWikiDatabase(blockID string) bool {
	if _, wiki := version.Wiki.Blocks[blockID]; wiki {
		return !version.WikiThen.Wiki
	}
	return version.WikiThen.Wiki && len(version.Wiki.Sources) == 0 && blockID == version.WikiThen.BlockID
}

func (version pageHistoryVersionHeld) withoutTurnedWiki(databases []pageHistoryDatabaseWire) []pageHistoryDatabaseWire {
	kept := databases[:0]
	for _, database := range databases {
		if !version.turnedWikiDatabase(database.BlockID) {
			kept = append(kept, database)
		}
	}
	return kept
}

// pageHistorySubPages are the sub-pages blocks hold: by their own blocks and
// by a wiki's links to its pages.
func pageHistorySubPages(metadata map[string]structuralBlockMetadata) map[string]bool {
	pages := map[string]bool{}
	for id, entry := range metadata {
		if isChildPageBlock(id, entry) {
			pages[id] = true
		}
	}
	for _, pageID := range markedWikiPageLinks(metadata) {
		pages[pageID] = true
	}
	return pages
}

// What restoring a version turns a page into.
const (
	pageHistoryTurnsIntoWiki = "wiki"
	pageHistoryTurnsIntoPage = "page"
)

// pageHistoryRestoreSeen tells what restoring the version would do beside
// writing it, for the reader restoring it: what it turns the page into, empty
// when it stays what it is, and whether sub-pages made since go to the trash
// (pageHistoryLaterBlocks), which the restore's window and an agent's
// question say. That is told of the pages this reader would put there alone:
// one closed to them stays where it is, and nothing says it is there.
func pageHistoryRestoreSeen(app core.App, readerID string, version pageHistoryVersionHeld) (string, bool, error) {
	page, err := app.FindRecordById(pagesCollection, version.PageID)
	if err != nil {
		return "", false, err
	}
	turns, isWiki := "", len(version.Wiki.Sources) > 0
	if isWiki != version.WikiThen.Wiki {
		may, err := mayTurnPageHistoryWiki(app, readerID, page)
		if err != nil {
			return "", false, err
		}
		switch {
		case may && isWiki:
			turns = pageHistoryTurnsIntoPage
		case may:
			turns = pageHistoryTurnsIntoWiki
		}
	}
	if isWiki && turns == "" {
		// A wiki that stays one keeps its pages.
		return turns, false, nil
	}
	held := pageHistorySubPages(version.Then)
	shape := pageHistoryRestoreShape{Now: version.Now, At: version.At, Then: version.WikiThen}
	for _, pageID := range workspaceExportSortedKeys(pageHistorySubPages(version.Now)) {
		if held[pageID] {
			continue
		}
		child, err := app.FindRecordById(pagesCollection, pageID)
		if err != nil {
			if err := refusedUnlessStorage(nil, err); err != nil {
				return turns, false, err
			}
			continue
		}
		// A full-page database is named among the page's databases.
		if child.GetBool("in_trash") || isFullPageDatabase(child) {
			continue
		}
		if goes, err := laterPageHistorySubPageGoes(app, readerID, pageHistoryRestoreBy{LeavesHeld: true}, version.State, shape, pageID); err != nil || goes {
			return turns, goes, err
		}
	}
	return turns, false, nil
}
