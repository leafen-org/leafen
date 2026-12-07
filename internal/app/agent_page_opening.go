package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page an agent moves under another page takes on that page's sharing: put
// under a page on the web, it is on the web at once, as Notion's is; under a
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
}

func (opening pageOpening) opens() bool { return opening.WebOpened || len(opening.Outside) > 0 }

var (
	pageOpeningWebWords     = mcpWords{"옮기면 웹에 공개됩니다: ‘%s’의 웹 링크가 있는 누구나 이 페이지를 볼 수 있습니다.", "Moved there, it is on the web: anyone with the web link of “%s” can open it."}
	pageOpeningOutsideWords = mcpWords{"옮기면 워크스페이스 밖의 %s이(가) 이 페이지를 볼 수 있게 됩니다.", "Moved there, people outside the workspace can open it: %s."}
	pageOpeningFamily       = mcpWords{"공유·공개 넓히기", "Widen sharing or publishing"}
)

// lines says the opening as the person reads it.
func (opening pageOpening) lines(language string) []string {
	lines := []string{}
	if opening.WebOpened {
		lines = append(lines, fmt.Sprintf(pageOpeningWebWords.in(language), cmp0(opening.Web, mcpWordsUntitled.in(language))))
	}
	if len(opening.Outside) > 0 {
		names := opening.Outside
		if len(names) > 5 {
			names = append(slices.Clone(names[:5]), fmt.Sprintf(mcpWordsMore.in(language), len(opening.Outside)-5))
		}
		lines = append(lines, fmt.Sprintf(pageOpeningOutsideWords.in(language), strings.Join(names, ", ")))
	}
	return lines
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
	for _, name := range other.Outside {
		if !slices.Contains(opening.Outside, name) {
			opening.Outside = append(opening.Outside, name)
		}
	}
}

// pagesMoveOpening is what moving the pages under parentID opens them to.
func pagesMoveOpening(app core.App, workspaceID, parentID string, pageIDs ...string) (pageOpening, error) {
	opening := pageOpening{}
	parentID = strings.TrimSpace(parentID)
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
	for _, pageID := range pageIDs {
		if slices.Contains(above, pageID) {
			continue
		}
		next, err := pageMoveOpening(app, workspaceID, pageID, above)
		if err != nil {
			return opening, err
		}
		opening.add(next)
	}
	return opening, nil
}

// pageMoveOpening compares the page's sharing where it is with its sharing
// under the pages above (the new parent first); a page whose sharing is
// unlinked from its parent's keeps its own.
func pageMoveOpening(app core.App, workspaceID, pageID string, above []string) (pageOpening, error) {
	now, err := loadPageAccessAncestorIDs(app, workspaceID, pageID)
	if isPermissionDenied(err) {
		return pageOpening{}, nil
	}
	if err != nil {
		return pageOpening{}, err
	}
	unlinked := 0
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_page_share_unlinks}} WHERE [[page_id]] = {:id}`).
		Bind(dbx.Params{"id": pageID}).Row(&unlinked); err != nil {
		return pageOpening{}, err
	}
	if unlinked > 0 {
		return pageOpening{}, nil
	}
	next := append([]string{pageID}, above...)
	opening := pageOpening{}
	webNow, _, err := pageChainOnWeb(app, workspaceID, now)
	if err != nil {
		return opening, err
	}
	if webNext, title, err := pageChainOnWeb(app, workspaceID, next); err != nil {
		return opening, err
	} else if webNext && !webNow {
		opening.Web, opening.WebOpened = title, true
	}
	opening.Outside, err = pageChainOutsidersGained(app, workspaceID, now, next)
	return opening, err
}

// pageChainOnWeb says whether a page on the chain (the page first, then the
// pages above it) has its web link on and unexpired, and names the nearest.
func pageChainOnWeb(app core.App, workspaceID string, chain []string) (bool, string, error) {
	encoded, err := json.Marshal(chain)
	if err != nil {
		return false, "", err
	}
	links := []struct {
		PageID    string `db:"root_page_id"`
		ExpiresAt string `db:"expires_at"`
		Title     string `db:"title"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[link]].[[root_page_id]], [[link]].[[expires_at]], [[page]].[[title]]
		FROM {{leafen_public_share_links}} [[link]] JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[link]].[[root_page_id]]
		WHERE [[link]].[[workspace_id]] = {:workspaceId} AND [[link]].[[web_enabled]] = 1
			AND [[link]].[[root_page_id]] IN (SELECT [[value]] FROM json_each({:chain}))
	`).Bind(dbx.Params{"workspaceId": workspaceID, "chain": string(encoded)}).All(&links); err != nil {
		return false, "", err
	}
	moment := time.Now().UTC()
	for _, pageID := range chain {
		for _, link := range links {
			if link.PageID == pageID && !publicVisibilityExpired(link.ExpiresAt, moment) {
				return true, link.Title, nil
			}
		}
	}
	return false, "", nil
}

// pageChainOutsidersGained names those outside the workspace's members whom
// the next chain's pages share and the current chain's don't — a guest's
// account, an address invited, a connection — named and told apart from its
// members as the share window names and tells them (principal_guest).
func pageChainOutsidersGained(app core.App, workspaceID string, now, next []string) ([]string, error) {
	held, err := json.Marshal(now)
	if err != nil {
		return nil, err
	}
	gained, err := json.Marshal(next)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		Type  string `db:"principal_type"`
		Label string `db:"principal_label"`
		Guest bool   `db:"principal_guest"`
		App   string `db:"app_name"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[permission]].[[principal_type]], ` + publicMutationPrincipalColumnsSQL + `,
			COALESCE((SELECT NULLIF(trim([[app]].[[name]]),'') FROM {{users}} [[app]]
				WHERE [[permission]].[[principal_type]]='integration' AND [[app]].[[id]]=[[permission]].[[principal_id]]), '') AS [[app_name]]
		FROM {{leafen_page_permissions}} [[permission]]
		` + publicMutationPrincipalJoinsSQL + `
		WHERE [[permission]].[[workspace_id]]={:workspaceId}
			AND [[permission]].[[page_id]] IN (SELECT [[value]] FROM json_each({:next}))
			AND [[permission]].[[principal_type]] IN ('user','email','integration')
			AND NOT EXISTS (SELECT 1 FROM {{leafen_page_permissions}} [[held]]
				WHERE [[held]].[[workspace_id]]={:workspaceId} AND [[held]].[[page_id]] IN (SELECT [[value]] FROM json_each({:now}))
					AND ` + sameShareholderSQL("[[held]]", "[[permission]]") + `)
		ORDER BY [[permission]].[[created_at]], [[permission]].[[principal_id]]
	`).Bind(dbx.Params{"workspaceId": workspaceID, "next": string(gained), "now": string(held)}).All(&rows); err != nil {
		return nil, err
	}
	names := []string{}
	for _, row := range rows {
		name := row.Label
		if row.Type == publicMutationPrincipalIntegration {
			name = cmp0(row.App, row.Label)
		} else if !row.Guest {
			continue
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names, nil
}

// pageMetadataMoveOpening is what a page's metadata change opens it to: a
// new parent page sent; a team's top or the person's own opens nothing.
func pageMetadataMoveOpening(app core.App, pageID string, input pageMetadataInput, sent pageMetadataSentFields) (pageOpening, error) {
	parentID := strings.TrimSpace(input.ParentID)
	if sent.ParentID == nil || parentID == "" {
		return pageOpening{}, nil
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	// dropped read: what the move opens only; unread, the change's own checks answer for the page
	if err != nil || page.GetString("parent_id") == parentID {
		return pageOpening{}, nil
	}
	return pagesMoveOpening(app, page.GetString("workspace"), parentID, pageID)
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
	return pagesMoveOpening(app, source.GetString("workspace"), destinationPageID, pageIDs...)
}
