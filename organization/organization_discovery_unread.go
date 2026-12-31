package organization

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Blocks a content search asked for whose words couldn't be read, their page's
// text being larger than a search takes or damaged. A file ends by saying how
// many there are and on which pages, so nobody takes it for all that was
// written; one without them ends as it is. Where every block was asked for they
// are in it too, marked textUnread, as are those on a page taken whole; where
// words were searched for the others are not, as nobody can tell whether they
// hold them.

// organizationDiscoveryUnreadPagesMost is how many of their pages a file names.
const organizationDiscoveryUnreadPagesMost = 100

type organizationDiscoveryUnread struct {
	Blocks  int      `json:"blocks"`
	PageIDs []string `json:"pageIds"`
}

func (unread organizationDiscoveryUnread) with(blocks []discoveryItem) organizationDiscoveryUnread {
	unread.Blocks += len(blocks)
	unread.PageIDs = slices.Clone(unread.PageIDs)
	for _, block := range blocks {
		if len(unread.PageIDs) < organizationDiscoveryUnreadPagesMost && !slices.Contains(unread.PageIDs, block.PageID) {
			unread.PageIDs = append(unread.PageIDs, block.PageID)
		}
	}
	return unread
}

// discoveryUnreadItem is the last item of a file that hasn't some blocks' words.
type discoveryUnreadItem struct {
	Type         string   `json:"type"`
	UnreadBlocks int      `json:"unreadBlocks"`
	PageIDs      []string `json:"pageIds"`
	Message      string   `json:"message"`
}

// organizationDiscoveryUnreadBlocks is how many blocks' words a made file says
// it hasn't: its last piece ends with that item, where it has one, with the
// search's own before it in a file with nothing else.
func organizationDiscoveryUnreadBlocks(app core.App, export leafen.OrganizationDiscoveryExportResponse) (int, error) {
	if export.ChunkCount == 0 {
		return 0, nil
	}
	encoded, piece, item := "", "", discoveryUnreadItem{}
	err := app.DB().NewQuery(`
		SELECT [[data_json]] FROM {{leafen_organization_discovery_export_chunks}}
		WHERE [[export_id]]={:exportId} ORDER BY [[chunk_index]] DESC LIMIT 1
	`).Bind(dbx.Params{"exportId": export.ID}).Row(&encoded)
	if err == nil {
		err = json.Unmarshal([]byte(encoded), &piece)
	}
	if err != nil {
		return 0, errors.Join(errOrganizationDiscoveryUnavailable, err)
	}
	at := strings.LastIndex(piece, `{"type":"unread_blocks",`)
	if at < 0 || json.Unmarshal([]byte(strings.TrimSuffix(piece[at:], "]")), &item) != nil {
		return 0, nil
	}
	return item.UnreadBlocks, nil
}

func (unread organizationDiscoveryUnread) item(korean bool) discoveryUnreadItem {
	message := "What these blocks say couldn’t be read, so this file doesn’t tell it, and a search for words can’t tell whether they hold them. " +
		"Open the pages named here to read them."
	if korean {
		message = "이 블록들의 글은 읽지 못해 이 파일에 없고, 검색어가 들어 있는지도 알 수 없습니다. 여기 적힌 페이지를 열어 읽어 주세요."
	}
	return discoveryUnreadItem{Type: "unread_blocks", UnreadBlocks: unread.Blocks, PageIDs: unread.PageIDs, Message: message}
}
