package app

import (
	"database/sql"
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/meant"
)

// A page an agent moves under another page takes on that page's sharing: put
// under a page on the web, it is on the web at once; under a
// page shared with people outside the workspace, they read it. Both open it
// as sharing or publishing it would, so an agent whose connection asks before
// sharing and publishing (mcp_action_approvals.go) asks its person here too,
// in the same words, saying what the move opens to whom — whichever way the
// agent moves it: notion-move-pages, or Leafen's API, a page's place
// (PATCH /pages/{id}/metadata) or a database item's (POST
// /database-rows/{rowId}/page/move). A connection whose "모두 맡기기" is on
// moves as before, unasked, and a person's own move on the screen is theirs.
// A move that opens nothing new asks nothing: a page moved among pages its
// members already share, to the top of a team or of the person's own pages,
// or under a page on the web while it is on the web already. A page made
// under a page on the web is new writing there, as an edit of that page is,
// and a page restored from the trash goes back where it was: neither asks.
// The people counted are those outside the workspace's members — its
// guests, addresses invited and connections; its members reach its pages by
// its teams and sharing as before.

// pageOpening is what a move opens a page to that it isn't open to now.
type pageOpening struct {
	// Web is the title of the page on the web whose link would open it there.
	Web       string
	WebOpened bool
	// Outside names the people outside the workspace who would read it.
	Outside []string
	// Connections names the workspace's connections that would reach it.
	Connections []string
	// Reads are both by what each is known by, as goesToReaders' places are:
	// anyone may go by another's name.
	Reads []string
	// Relinked is one that opens it where it is, by its taking its parent's
	// sharing again (pageRelinkOpening).
	Relinked bool
	// Workspace and Under say which page it moves under.
	Workspace, Under string
	// Again is what it opens again that was kept from being published
	// (kept_public_reopens.go), and the links whoever has them reads it by from
	// then on.
	Again []outsideGoing
}

// tells are those who read the page moved under, as writing there would ask
// about them (goesToReaders), that the move's question told already.
func (opening pageOpening) tells(app core.App) ([]outsideGoing, error) {
	if opening.Under == "" {
		return opening.Again, nil
	}
	readers, err := goesToReaders(app, opening.Workspace, opening.Under)
	return append(slices.DeleteFunc(readers, func(going outsideGoing) bool {
		if going.Tool != goingToPage {
			return true // Again has those it opens it to.
		} else if going.Kind == outsideWeb {
			return !opening.WebOpened
		}
		return slices.ContainsFunc(going.Places, func(who string) bool { return !slices.Contains(opening.Reads, who) })
	}), opening.Again...), err
}

func (opening pageOpening) opens() bool { return opening.widens() || len(opening.Again) > 0 }

// widens is opening it to those who read where it goes, which names the
// change (does); what it only opens again is said beside the change's own name.
func (opening pageOpening) widens() bool {
	return opening.WebOpened || len(opening.Outside) > 0 || len(opening.Connections) > 0
}

// linesIn are its lines, and what it opens again, in language.
func (opening pageOpening) linesIn(language string) []meant.Line {
	lines := opening.lines()
	for _, going := range opening.Again {
		lines = append(lines, meant.Plain(going.Says.in(language)))
	}
	return lines
}

var (
	pageOpeningFamily = mcpWords{"공유·공개 넓히기", "Widen sharing or publishing"}
)

// does is what a change that opens a page so is called, by the widest it
// opens it to.
func (opening pageOpening) does() meant.Line {
	switch {
	case opening.Relinked && opening.WebOpened:
		return meant.PagesSharesToWeb
	case opening.Relinked:
		return meant.PagesSharesPage
	case opening.WebOpened:
		return meant.PagesMovesToWeb
	case len(opening.Outside) == 0:
		return meant.PagesMovesToConnections
	}
	return meant.PagesMovesToOutside
}

// lines says the opening as the person reads it.
func (opening pageOpening) lines() []meant.Line {
	lines := []meant.Line{}
	if opening.WebOpened && opening.Relinked {
		lines = append(lines, meant.PagesSharesToWebMore)
	} else if opening.WebOpened {
		page := meant.Said(meant.PagesUntitled)
		if strings.TrimSpace(opening.Web) != "" {
			page = meant.Name(opening.Web)
		}
		lines = append(lines, meant.PagesMovedOntoWeb(page))
	}
	if opening.Relinked {
		if who := slices.Concat(opening.Outside, opening.Connections); len(who) > 0 {
			lines = append(lines, meant.Field(meant.PagesFieldWho, meant.Wholes(who)))
		}
		return lines
	}
	if len(opening.Outside) > 0 {
		lines = append(lines, meant.PagesMovedToOutsiders(meant.Wholes(opening.Outside)))
	}
	if len(opening.Connections) > 0 {
		lines = append(lines, meant.PagesMovedToConnections(meant.Wholes(opening.Connections)))
	}
	return lines
}

// sentences are lines as an agent reads them, in language.
func sentences(lines []meant.Line, language string) []string {
	said := make([]string, 0, len(lines))
	for _, line := range lines {
		said = append(said, line.In(language))
	}
	return said
}

func cmp0(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// add takes in another page's opening, each name once.
func (opening *pageOpening) add(other pageOpening) {
	if other.WebOpened && !opening.WebOpened {
		opening.Web, opening.WebOpened = other.Web, true
	}
	opening.Outside = namesWith(opening.Outside, other.Outside)
	opening.Connections = namesWith(opening.Connections, other.Connections)
	opening.Reads = namesWith(opening.Reads, other.Reads)
	opening.Again = append(opening.Again, other.Again...)
}

// namesWith are names and then those of more not among them, each once.
func namesWith(names, more []string) []string {
	for _, name := range more {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// pagesMoveOpening is what moving the pages under parentID opens them to, or
// into a database on it, "" for none.
func pagesMoveOpening(app core.App, workspaceID, parentID, database string, pageIDs ...string) (pageOpening, error) {
	parentID = strings.TrimSpace(parentID)
	opening := pageOpening{Workspace: workspaceID, Under: parentID}
	if parentID == "" {
		return opening, nil
	}
	above, err := loadPageAccessAncestorIDs(app, workspaceID, parentID)
	if isPermissionDenied(err) {
		return opening, nil
	}
	if err != nil {
		return opening, err
	}
	places, err := pagePlacesOf(app, []string{parentID})
	if err != nil {
		return opening, err
	}
	into := writtenAt{pages: above}
	if database != "" {
		into.databases = []string{database}
	}
	for _, pageID := range pageIDs {
		if slices.Contains(above, pageID) {
			continue
		}
		next, err := pageMoveOpening(app, workspaceID, pageID, into)
		if err != nil {
			return opening, err
		}
		again, err := pageMoveOpensAgain(app, workspaceID, pageID, places[parentID])
		if err != nil {
			return opening, err
		}
		next.Again = append(again, next.Again...)
		opening.add(next)
	}
	return opening, nil
}

// pagesTopOpening is what moving the pages to the top of a teamspace, or of
// private pages ("") opens: no one's sharing is taken on there, but what was
// kept from being published opens again, and a link that gives what is in the
// workspace's teamspaces gives them.
func pagesTopOpening(app core.App, workspaceID, teamspaceID string, pageIDs ...string) (pageOpening, error) {
	opening := pageOpening{Workspace: workspaceID}
	for _, pageID := range pageIDs {
		again, err := pageMoveOpensAgain(app, workspaceID, pageID, pagePlace{TeamspaceID: teamspaceID})
		if err != nil {
			return opening, err
		}
		next, err := pageMoveOpening(app, workspaceID, pageID, writtenAt{inTeamspace: teamspaceID != ""})
		if err != nil {
			return opening, err
		}
		next.Again = append(again, next.Again...)
		opening.add(next)
	}
	return opening, nil
}

// pageMoveOpening compares who elsewhere reads the page where it is with who
// would where it goes: under the pages there, the new parent first.
func pageMoveOpening(app core.App, workspaceID, pageID string, into writtenAt) (pageOpening, error) {
	chain, err := loadPageAccessAncestorIDs(app, workspaceID, pageID)
	if isPermissionDenied(err) {
		return pageOpening{}, nil
	} else if err != nil {
		return pageOpening{}, err
	}
	place := struct {
		Unlinked bool `db:"unlinked"`
		Kept     bool `db:"kept"`
	}{}
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_page_share_unlinks}} WHERE [[page_id]] = {:id}) AS [[unlinked]],
			EXISTS (SELECT 1 FROM {{leafen_pages}} [[page]] JOIN {{leafen_teamspaces}} [[teamspace]] ON [[teamspace]].[[id]] = [[page]].[[teamspace_id]]
				WHERE [[page]].[[id]] = {:id} AND [[teamspace]].[[disable_publishing]] = 1) AS [[kept]]`).
		Bind(dbx.Params{"id": pageID}).One(&place); err != nil {
		return pageOpening{}, err
	}
	kinds := allDoors
	if place.Unlinked {
		// It keeps its own sharing; a link gives all it is under.
		kinds = []string{doorTaken}
	}
	now, err := readsAt(app, workspaceID, writtenAt{pages: chain}, kinds...)
	if err != nil {
		return pageOpening{}, err
	}
	if place.Kept {
		// A page kept from being published isn't on the web now, whatever links
		// it or a page above it has.
		now = slices.DeleteFunc(now, func(reader outsideReader) bool { return reader.Door == doorWeb })
	}
	next, err := readsAt(app, workspaceID, into, kinds...)
	return openingTo(readersGained(now, next), into.pages), err
}

// pageRelinkOpening is what a key's request opens a page to that has a page
// whose sharing is its own take its parent's again; nothing for any other.
func pageRelinkOpening(event *core.RequestEvent, rule userKeyRule, body []byte) (pageOpening, error) {
	if rule.path != "/pages/{pageId}/share-inheritance" || mcpActionBodyAction(body) != pageShareInheritanceRelink {
		return pageOpening{}, nil
	}
	pageID, page := strings.TrimSpace(event.Request.PathValue("pageId")), struct {
		Workspace string `db:"workspace"`
		Parent    string `db:"parent"`
	}{}
	err := event.App.DB().NewQuery(`
		SELECT [[page]].[[workspace]], ` + pageAncestryParentSQL("[[page]]") + ` AS [[parent]] FROM {{leafen_pages}} [[page]]
		WHERE [[page]].[[id]]={:id} AND EXISTS (SELECT 1 FROM {{leafen_page_share_unlinks}} WHERE [[page_id]]=[[page]].[[id]])
	`).Bind(dbx.Params{"id": pageID}).One(&page)
	if errors.Is(err, sql.ErrNoRows) || err == nil && page.Parent == "" {
		return pageOpening{}, nil
	}
	if err != nil {
		return pageOpening{}, err
	}
	above, err := loadPageAccessAncestorIDs(event.App, page.Workspace, page.Parent)
	if err != nil {
		return pageOpening{}, err
	}
	now, err := readsAt(event.App, page.Workspace, writtenAt{pages: []string{pageID}})
	if err != nil {
		return pageOpening{}, err
	}
	next, err := readsAt(event.App, page.Workspace, writtenAt{pages: above})
	opening := openingTo(readersGained(now, next), above)
	opening.Relinked = true
	return opening, err
}

// openingTo is opening a page to these readers, who read what is on these
// pages, the nearest first.
func openingTo(readers []outsideReader, pages []string) pageOpening {
	opening := pageOpening{}
	if web, found := nearestOnWeb(readers, pages); found {
		opening.Web, opening.WebOpened = web.Name, true
	}
	links := []outsideReader{}
	for _, reader := range readers {
		switch reader.Door {
		case doorPerson:
			if !slices.Contains(opening.Reads, reader.Place) {
				opening.Outside, opening.Reads = append(opening.Outside, nameApart(opening.Outside, reader)), append(opening.Reads, reader.Place)
			}
		case doorConnection:
			opening.Connections, opening.Reads = namesWith(opening.Connections, []string{reader.Name}), namesWith(opening.Reads, []string{reader.Place})
		case doorTaken, doorInvites:
			links = append(links, reader)
		}
	}
	opening.Again = goesTo(links, pages)
	return opening
}

// pageMetadataMoveOpening is what a page's metadata change opens it to: a
// new parent page sent, or the top of a team or of the person's own.
func pageMetadataMoveOpening(app core.App, pageID string, input pageMetadataInput, sent pageMetadataSentFields) (pageOpening, error) {
	parentID := strings.TrimSpace(input.ParentID)
	if sent.ParentID == nil && input.TeamspaceID == nil || parentID == "" && input.TeamspaceID == nil {
		return pageOpening{}, nil
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	// dropped read: what the move opens only; unread, the change's own checks answer for the page
	if err != nil || parentID != "" && page.GetString("parent_id") == parentID {
		return pageOpening{}, nil
	}
	if parentID == "" {
		return pagesTopOpening(app, page.GetString("workspace"), *input.TeamspaceID, pageID)
	}
	return pagesMoveOpening(app, page.GetString("workspace"), parentID, "", pageID)
}

// blockMoveOpening is what a block move opens the sub-pages it takes to: the
// pages that go with the blocks moved to another page. A copy makes new
// pages, as writing does, and asks nothing.
func blockMoveOpening(app core.App, sourcePageID, destinationPageID, operation string, blockIDs []string) (pageOpening, error) {
	if operation, ok := normalizeBlockMoveOperation(operation); !ok || operation != blockMoveOperationMove || sourcePageID == destinationPageID {
		return pageOpening{}, nil
	}
	source, err := app.FindRecordById(pagesCollection, sourcePageID)
	// dropped read: what the move opens only; unread, the move's own admission answers for the page
	if err != nil {
		return pageOpening{}, nil
	}
	pageIDs := []string{}
	for _, blockID := range blockIDs {
		found, err := blockSubtreeChildPages(app, source.GetString("owner"), sourcePageID, blockID)
		if err != nil {
			return pageOpening{}, err
		}
		pageIDs = append(pageIDs, found...)
	}
	if len(pageIDs) == 0 {
		return pageOpening{}, nil
	}
	return pagesMoveOpening(app, source.GetString("workspace"), destinationPageID, "", pageIDs...)
}
