package messenger

import (
	"crypto/sha1"
	"encoding/hex"

	"leafen.org/leafen/internal/messenger/store"
)

// How a search's answer is shaped, as the Web API's search.messages,
// search.files and search.all: each kind's matches with their total and both of
// its page counts, and each message found with its own id (iid) and how high it
// stands (score).

// searchGroup is one kind of a search's matches as the Web API answers them:
// paging (count, page, pages, total) and pagination (first, last, page,
// page_count, per_page, total_count) beside the matches; total_more says a
// total that stopped counting.
func searchGroup(matches []map[string]any, count, page, total int, more bool) searchGroupWire {
	pages := min(max((total+count-1)/count, 1), mostPages)
	first, last := 0, 0
	// None is an empty list, as an answer writes every list.
	if matches == nil {
		matches = []map[string]any{}
	}
	if len(matches) > 0 {
		first = (page-1)*count + 1
		last = first + len(matches) - 1
	}
	return searchGroupWire{Total: total, TotalMore: more, Matches: matches,
		Paging:     searchPagingWire{Count: count, Total: total, Page: page, Pages: pages},
		Pagination: searchPaginationWire{TotalCount: total, Page: page, PerPage: count, PageCount: pages, First: first, Last: last}}
}

// matchID is a message's id among a search's matches, the Web API's iid: the
// same message is the same id in every search.
func matchID(channel string, ts int64) string {
	sum := sha1.Sum([]byte(channel + "/" + store.TS(ts)))
	id := hex.EncodeToString(sum[:16])
	return id[:8] + "-" + id[8:12] + "-" + id[12:16] + "-" + id[16:20] + "-" + id[20:]
}

// matchScore is how high a match stands, by where it was found among all of
// them: the first highest, as the order the search ranked them by.
func matchScore(at int) float64 { return 1 / float64(at+1) }

// matchChannel is the conversation a message was found in, as the Web API's
// matches name it.
func matchChannel(channel store.Channel) searchChannelWire {
	shared := channel.ExtShared && !channel.Frozen
	return searchChannelWire{
		ID: channel.ID, Name: channel.Name, IsArchived: channel.Archived, IsChannel: channel.Kind == "public", IsGroup: channel.Kind == "private",
		IsIm: channel.Kind == "im", IsMpim: channel.Kind == "mpim", IsPrivate: channel.Kind != "public",
		IsShared: shared, IsExtShared: shared, IsOrgShared: channel.OrgWide || len(channel.Workspaces) > 1,
		PendingShared: []string{},
	}
}
