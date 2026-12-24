package app

import (
	"encoding/json"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
)

// A copy of a database page's body, or of a template's, names each block and
// each view of its linked databases by the page it is on and the one it
// copies: the same two always give the same ID, as long as any other. A copy
// was once named by the two joined, so a copy of a copy grew by the page's
// ID each time: from the fourth no comment went on its lines, and from the
// sixth it took no change, and a workspace holding one didn't move to
// another server. Copies made so keep their IDs (graphBlockIDField).

// rowPageBodyCopyID is the ID a copy on the page targetPageID gives a block,
// or a linked database's view, of the body it copies.
func rowPageBodyCopyID(targetPageID, sourceID string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("leafen:page-body-copy:v1\x00"+targetPageID+"\x00"+sourceID)).String()
}

// copiedPlaces are the places a copy gives a list's items, given in their
// order: their own, or new ones where two items share one, which their IDs
// alone put in order and the copies' IDs may not.
func copiedPlaces(places []string) []string {
	for index := 1; index < len(places); index++ {
		if places[index] <= places[index-1] {
			apart := make([]string, len(places))
			for index := range places {
				apart[index] = fmt.Sprintf("p%010d", firstStructuralPlaceNumber+int64(index))
			}
			return apart
		}
	}
	return places
}

// placeCopiedBlocks gives a copied body's blocks, each parent's in their
// order one after another, their places (copiedPlaces).
func placeCopiedBlocks(body []newRowPageBlock) {
	for start := 0; start < len(body); {
		end := start + 1
		for end < len(body) && body[end].ParentID == body[start].ParentID {
			end++
		}
		places := make([]string, 0, end-start)
		for _, block := range body[start:end] {
			places = append(places, block.Position)
		}
		for index, place := range copiedPlaces(places) {
			body[start+index].Position = place
		}
		start = end
	}
}

// blockIDsTaken are those of ids a block here has already, on any page but
// exceptPageID.
func blockIDsTaken(app core.App, ids []string, exceptPageID string) (map[string]bool, error) {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	held := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_blocks}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[page_id]] != {:pageId}`).
		Bind(dbx.Params{"ids": string(encoded), "pageId": exceptPageID}).Column(&held); err != nil {
		return nil, err
	}
	taken := make(map[string]bool, len(held))
	for _, id := range held {
		taken[id] = true
	}
	return taken, nil
}
