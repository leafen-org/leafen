package messenger

import (
	"crypto/sha1"
	"encoding/hex"

	"leafen.org/leafen/internal/messenger/store"
)

// How a search's answer is shaped, as Slack's search.messages, search.files
// and search.all: each kind's matches with their total and both of Slack's
// page counts, and each message found with its own id (iid) and how high it
// stands (score).

// searchGroup is one kind of a search's matches as Slack answers them:
// paging (count, page, pages, total) and pagination (first, last, page,
// page_count, per_page, total_count) beside the matches; total_more says a
// total that stopped counting.
func searchGroup(matches []map[string]any, count, page, total int, more bool) map[string]any {
	pages := min(max((total+count-1)/count, 1), mostPages)
	first, last := 0, 0
	if len(matches) > 0 {
		first = (page-1)*count + 1
		last = first + len(matches) - 1
	}
	return map[string]any{"total": total, "total_more": more, "matches": matches,
		"paging":     map[string]any{"count": count, "total": total, "page": page, "pages": pages},
		"pagination": map[string]any{"total_count": total, "page": page, "per_page": count, "page_count": pages, "first": first, "last": last}}
}

// matchID is a message's id among a search's matches, Slack's iid: the same
// message is the same id in every search.
func matchID(channel string, ts int64) string {
	sum := sha1.Sum([]byte(channel + "/" + store.TS(ts)))
	id := hex.EncodeToString(sum[:16])
	return id[:8] + "-" + id[8:12] + "-" + id[12:16] + "-" + id[16:20] + "-" + id[20:]
}

// matchScore is how high a match stands, by where it was found among all of
// them: the first highest, as the order the search ranked them by.
func matchScore(at int) float64 { return 1 / float64(at+1) }

// matchChannel is the conversation a message was found in, as Slack's
// matches name it.
func matchChannel(channel store.Channel) map[string]any {
	shared := channel.ExtShared && !channel.Frozen
	return map[string]any{
		"id": channel.ID, "name": channel.Name, "is_channel": channel.Kind == "public", "is_group": channel.Kind == "private",
		"is_im": channel.Kind == "im", "is_mpim": channel.Kind == "mpim", "is_private": channel.Kind != "public",
		"is_shared": shared, "is_ext_shared": shared, "is_org_shared": channel.OrgWide || len(channel.Workspaces) > 1,
		"is_pending_ext_shared": false, "pending_shared": []string{},
	}
}
