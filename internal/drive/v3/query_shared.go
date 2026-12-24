package v3

import (
	"strings"

	"leafen.org/leafen/internal/drive/store"
)

// Whom an item was shared with, and by whom (Leafen's own terms: the Drive
// API has none for them). A share is what someone did, read from the item's
// history: they gave a person or a group access to the item itself. What
// reaches people through a folder, a shared drive's membership or a shortcut
// was not shared with them so, and a change of a role is no share. Whoever made
// it keeps it as the item goes to another owner, or as their own role on it
// falls; it is gone once whom it was with has nothing on the item itself any
// more. Each term tells the person only what they did themselves, and who
// shared with them.

// sharesTo are the items shared with someone, whom said as the history says
// it (store.SharedWith), by the index of shares.
func sharesTo(whom string) string {
	return `SELECT a.file_id FROM activities a INDEXED BY activities_shares_with WHERE ` + store.ShareGiven("a") + ` AND ` + store.SharedWith("a") + ` ` + whom
}

// standing is what lets a permission p in now: one that hasn't ended.
const standing = `(p.expiration_time IS NULL OR p.expiration_time > ?)`

// unsaidShare is, of permissions p, one whose history says nothing of who
// gave it, such as one that came with an import: an item's owner is taken to
// have given it. Left out are the access that stays with who had made the
// item as its ownership went to another, which nobody gave them, and what is
// known to be another's share. It takes the time now and the owner.
var unsaidShare = `p.role <> 'owner' AND p.type IN ('user', 'group') AND ` + standing + `
	AND NOT EXISTS (` + sharesTo(`IN ('people/' || p.user_id, 'groups/' || p.group_id, p.email_address, CASE WHEN p.group_id IS NOT NULL THEN '' END)`) + ` AND a.file_id = p.file_id)
	AND NOT EXISTS (SELECT 1 FROM activities c WHERE c.file_id = p.file_id AND c.action = 'create' AND c.actor_id = p.user_id)
	AND NOT EXISTS (SELECT 1 FROM file_user_state k WHERE k.file_id = p.file_id AND k.user_id = p.user_id AND k.sharing_user_id <> ?)`

// sharedTo selects what the person shared with someone ("'x' in sharedTo"): a
// person or an address, or a group by "group:" and its ID; with themself, what
// was shared with them.
func (parser *queryParser) sharedTo(value string) (string, error) {
	me := parser.person.UserID
	if group, is := strings.CutPrefix(value, "group:"); is {
		parser.args = append(parser.args, group, Now(), "groups/"+group, me, me, group, Now(), me)
		return `(f.id IN (SELECT p.file_id FROM permissions p WHERE p.group_id = ? AND p.file_id IS NOT NULL AND ` + standing + `)
			AND f.id IN (` + sharesTo("IN (?, '')") + ` AND a.actor_id = ?)
			OR f.owner_id IS ? AND f.id IN (SELECT p.file_id FROM permissions p WHERE p.group_id = ? AND p.file_id IS NOT NULL AND ` + unsaidShare + `))`, nil
	}
	id, err := parser.named(value)
	if err != nil {
		return "", err
	}
	if id == me {
		parser.facts.shared = parser.facts.shared || parser.depth == 0
		return parser.sharedWithMe(true), nil
	}
	// Someone who had no account as it was shared with them is in its history
	// by their address, which only who asks by it is answered by.
	address, person := strings.ToLower(strings.TrimSpace(value)), any(nil)
	if id != "" {
		person = "people/" + id
	}
	if !strings.Contains(address, "@") {
		address = "@"
	}
	const held = `SELECT p.file_id FROM permissions p WHERE p.file_id IS NOT NULL AND (p.user_id = ? OR p.user_id IS NULL AND p.email_address = ? COLLATE NOCASE) AND `
	parser.args = append(parser.args, person, address, me, id, id, address, Now(), me, id, address, Now(), me)
	return `(f.id IN (` + sharesTo("IN (?, ?)") + ` AND a.actor_id = ?) AND (f.owner_id = ? OR f.id IN (` + held + standing + `))
		OR f.owner_id IS ? AND f.id IN (` + held + unsaidShare + `))`, nil
}

// sharedByMe selects what the person shared with anyone ("sharedByMe").
func (parser *queryParser) sharedByMe(want bool) string {
	me := parser.person.UserID
	parser.args = append(parser.args, me, Now(), me, Now(), me)
	condition := `(f.id IN (SELECT a.file_id FROM activities a JOIN files o ON o.id = a.file_id
			WHERE a.actor_id = ? AND ` + store.ShareGiven("a") + ` AND (` + store.SharedWith("a") + ` = 'people/' || o.owner_id
				OR EXISTS (SELECT 1 FROM permissions p WHERE p.file_id = a.file_id AND ` + standing + ` AND ` + store.SharedWith("a") + ` IN (
					'people/' || p.user_id, 'groups/' || p.group_id, p.email_address, CASE WHEN p.group_id IS NOT NULL THEN '' END,
					(SELECT lower(m.email_address) FROM members m WHERE m.user_id = p.user_id)))))
		OR f.owner_id IS ? AND EXISTS (SELECT 1 FROM permissions p WHERE p.file_id = f.id AND ` + unsaidShare + `))`
	if !want {
		return "NOT " + condition
	}
	return condition
}

// sharedFrom selects what someone shared with the person ("'x' in
// sharedFrom"), its owner or not; from themself, what they shared with others.
func (parser *queryParser) sharedFrom(value string) (string, error) {
	id, err := parser.named(value)
	if err != nil {
		return "", err
	}
	me := parser.person.UserID
	if id == me {
		return parser.sharedByMe(true), nil
	}
	parser.facts.shared = parser.facts.shared || parser.depth == 0
	condition := parser.sharedWithMe(true)
	parser.args = append(parser.args, id, id, "people/"+me, id)
	return `(` + condition + ` AND (s.sharing_user_id = ? OR s.sharing_user_id IS NULL AND f.owner_id = ?
		OR f.id IN (` + sharesTo("= ?") + ` AND a.actor_id = ?)))`, nil
}
