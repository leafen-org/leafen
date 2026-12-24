package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page in the trash that holds nothing is left out of the trash's list —
// its window's (TrashView.tsx) and an agent's (page_trash_list.go): no
// title, nothing in its body but empty lines, no page under it, whatever
// icon or cover it has. Put there blank, or a page made and left blank in a
// tab while another device had it open (page_drafts.go), it holds nothing to
// bring back. It is in the trash all the same: its address shows it there,
// to restore or delete for good, and the trash's 30 days end it. What counts
// is what it holds now: words written in it and taken out again leave
// nothing.

// trashedPageHoldsNothingSQL reads, of [[page]], what its rows say of that:
// 0 for a page that holds something, or isn't in the trash; 1 for one that
// holds nothing; 2 for one whose body holds empty lines alone where words
// were written, which hold words still or not (trashedPageHoldsNothing).
// Each read is a page's own rows in an index, and only for a page in the
// trash.
const trashedPageHoldsNothingSQL = `CASE WHEN NOT [[page]].[[in_trash]] OR [[page]].[[kind]] != 'page' OR [[page]].[[data_source_id]] != ''
			OR TRIM([[page]].[[title]]) != '' OR [[page]].[[title_spans]] NOT IN ('', '[]')
			OR EXISTS (SELECT 1 FROM {{leafen_blocks}} [[held_block]] INDEXED BY [[idx_leafen_blocks_page_order]]
				WHERE [[held_block]].[[owner]] = [[page]].[[owner]] AND [[held_block]].[[page_id]] = [[page]].[[id]]
				AND NOT ([[held_block]].[[type]] = 'paragraph' AND [[held_block]].[[parent_id]] = '' AND [[held_block]].[[content]] IN ('', '{}')))
			OR EXISTS (SELECT 1 FROM {{leafen_pages}} [[held_page]] WHERE [[held_page]].[[parent_id]] = [[page]].[[id]])
		THEN 0
		WHEN EXISTS (SELECT 1 FROM {{leafen_ygo_updates}} WHERE [[room]] = [[page]].[[id]])
			OR EXISTS (SELECT 1 FROM {{leafen_ygo_documents}} WHERE [[room]] = [[page]].[[id]] AND [[snapshot_sequence]] > 0)
		THEN 2 ELSE 1 END`

// trashedPageHoldsNothing says whether a page in the trash holds nothing,
// from what its rows said (trashedPageHoldsNothingSQL): one whose empty
// lines were written in has its text read, which holds nothing once each of
// them holds no word. One that can't be read holds something, as a list
// that can't ask names it.
func trashedPageHoldsNothing(app core.App, pageID string, said int) bool {
	switch said {
	case 1:
		return true
	case 2:
	default:
		return false
	}
	lines := []string{}
	// dropped read: a listing only; unread, the page is listed
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_blocks}} WHERE [[page_id]] = {:id}`).
		Bind(dbx.Params{"id": pageID}).Column(&lines); err != nil {
		return false
	}
	document, found, err := loadYgoDoc(app, pageID)
	// dropped read: a listing only; unread, the page is listed
	if err != nil {
		return false
	}
	if !found {
		return true
	}
	for _, line := range lines {
		if document.GetText(ygoBlockTextRootPrefix+line).Len() > 0 {
			return false
		}
	}
	return true
}

// readTrashedPageHoldsNothing says whether one page is in the trash holding
// nothing, as the page's own answers tell it (pageRecordResponseWithWiki).
func readTrashedPageHoldsNothing(app core.App, pageID string) bool {
	said := 0
	// dropped read: a listing only; unread, the page is listed
	if err := app.DB().NewQuery(`SELECT ` + trashedPageHoldsNothingSQL + ` FROM {{leafen_pages}} [[page]] WHERE [[page]].[[id]] = {:id}`).
		Bind(dbx.Params{"id": pageID}).Row(&said); err != nil {
		return false
	}
	return trashedPageHoldsNothing(app, pageID, said)
}
