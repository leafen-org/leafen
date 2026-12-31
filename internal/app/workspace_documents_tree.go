package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workspaceDocumentsTree is the page a list of files is asked for with
// page=, and how its files and those of the pages under it are read. First
// as a list without a page reads: the workspace's files in order by their
// index, a batch at a time from the cursor on, each kept when its page is
// under the page — so reading a big branch's files to their end costs each
// read a batch or two, never a walk down the whole branch and a sort of all
// its files. A batch that finds few of its files under the page — the page's
// files are few among the workspace's — has the rest of the read go by the
// pages under it instead (workspaceDocumentsUnderSQL), as a small branch is
// read best. Either way the files and their order are the same.
type workspaceDocumentsTree struct {
	app         core.App
	workspaceID string
	byIndex     bool
	// Whether a page is under the page, for each page found so far.
	under map[string]bool
	// The pages each page found hangs from: its parent, and its database's
	// page when it is a database's row. A page being looked up has none yet.
	above map[string][]string
}

// workspaceDocumentsTreeFew is the share of a batch's files under the page
// below which the rest of a read goes by the pages under it: a tenth, which
// still fills the longest list within a read's budget.
const workspaceDocumentsTreeFew = 10

func newWorkspaceDocumentsTree(app core.App, workspaceID, pageID string) *workspaceDocumentsTree {
	return &workspaceDocumentsTree{app: app, workspaceID: workspaceID, byIndex: true,
		under: map[string]bool{pageID: true}, above: map[string][]string{}}
}

// pagesAbove looks up the pages a batch's files are on, and the pages above
// them in turn, a level at a time and each page once a read: as the under
// page's walk goes down — a page's children in the workspace, a database's
// rows —, this goes up.
func (tree *workspaceDocumentsTree) pagesAbove(batch []storedWorkspaceDocument) error {
	asked := []string{}
	ask := func(pageID string) {
		if _, known := tree.under[pageID]; known {
			return
		}
		if _, asking := tree.above[pageID]; asking {
			return
		}
		tree.above[pageID] = nil
		asked = append(asked, pageID)
	}
	for _, stored := range batch {
		ask(stored.PageID)
	}
	for len(asked) > 0 {
		encoded, err := json.Marshal(asked)
		if err != nil {
			return err
		}
		rows := []struct {
			ID        string `db:"id"`
			Parent    string `db:"parent"`
			Container string `db:"container"`
		}{}
		if err := tree.app.DB().NewQuery(`SELECT [[asked]].[[value]] AS [[id]],
			COALESCE((SELECT [[page]].[[parent_id]] FROM {{leafen_pages}} [[page]]
				WHERE [[page]].[[id]] = [[asked]].[[value]] AND [[page]].[[workspace]] = {:workspaceId}), '') AS [[parent]],
			COALESCE((SELECT ` + databaseReadPageSQL("[[row]].[[data_source_id]]", "[[row]].[[page_id]]") + ` FROM {{leafen_database_rows}} [[row]]
				WHERE [[row]].[[id]] = [[asked]].[[value]]), '') AS [[container]]
			FROM json_each({:ids}) AS [[asked]]`).
			Bind(dbx.Params{"ids": string(encoded), "workspaceId": tree.workspaceID}).All(&rows); err != nil {
			return err
		}
		asked = asked[:0:0]
		for _, row := range rows {
			links := []string{}
			for _, page := range []string{row.Parent, row.Container} {
				if page != "" && !slices.Contains(links, page) {
					links = append(links, page)
					ask(page)
				}
			}
			tree.above[row.ID] = links
		}
	}
	return nil
}

// holds says whether a page learnt is under the page, or is it.
func (tree *workspaceDocumentsTree) holds(pageID string) bool {
	if known, ok := tree.under[pageID]; ok {
		return known
	}
	// Not under it until a page above it is, so pages that hang from each
	// other end.
	tree.under[pageID] = false
	for _, page := range tree.above[pageID] {
		if tree.holds(page) {
			tree.under[pageID] = true
			break
		}
	}
	return tree.under[pageID]
}

// judge has the rest of a read go by the pages under the page once a whole
// batch by the index found few of its files under it.
func (tree *workspaceDocumentsTree) judge(found, read int) {
	if read == workspaceDocumentsScanBatch && found*workspaceDocumentsTreeFew < read {
		tree.byIndex = false
	}
}
