package v3

import (
	"context"
	"strings"
)

// The terms a search's window asks beside the Drive API's own for lists: where
// an item is at any depth, who it is open to, and the approvals it waits for.

// under selects what is in a folder at any depth ("'x' in ancestors",
// Leafen's own: the Drive API has no term for it). In My Drive is what is the
// person's own and in no folder of someone else's, and what others keep in a
// folder of theirs.
func (parser *queryParser) under(id string) string {
	me := parser.person
	if me.run != nil && id == "root" {
		id = me.rootFolderID
	}
	if me.run == nil && (id == "root" || id == me.rootFolderID) {
		parser.facts.home = parser.facts.home || parser.depth == 0
		parser.args = append(parser.args, me.UserID, me.UserID)
		return `(f.drive_id IS NULL AND (f.owner_id = ? AND NOT EXISTS (SELECT 1 FROM guests g WHERE g.file_id = f.id)
			OR EXISTS (SELECT 1 FROM guests g WHERE g.file_id = f.id AND g.host_id = ?)))`
	}
	if parser.depth == 0 {
		parser.facts.under = id
	}
	parser.args = append(parser.args, id)
	return `f.parent_id IN (` + foldersDown + `)`
}

// foldersDown are a folder and every folder in it, at any depth.
const foldersDown = `WITH RECURSIVE down(id) AS (SELECT ?
	UNION SELECT c.id FROM down JOIN files c INDEXED BY files_folders ON c.parent_id = down.id WHERE c.mime_type = 'application/vnd.google-apps.folder')
	SELECT id FROM down`

// given selects what a permission p of this kind gives: the item it is on,
// and all in a folder it is on, at any depth, down to a folder whose access
// is limited; and, of a shared drive's members, the drive's items. The
// condition names p, and its arguments are args.
func (parser *queryParser) given(condition string, args ...any) string {
	condition = `(` + condition + `) AND (p.expiration_time IS NULL OR p.expiration_time > ?)`
	args = append(args, Now())
	for range 3 {
		parser.args = append(parser.args, args...)
	}
	return `(f.id IN (SELECT p.file_id FROM permissions p WHERE p.file_id IS NOT NULL AND ` + condition + `)
		OR f.drive_id IS NOT NULL AND f.drive_id IN (SELECT p.drive_id FROM permissions p WHERE p.drive_id IS NOT NULL AND ` + condition + `)
		OR f.inherited_permissions_disabled = 0 AND f.parent_id IN (WITH RECURSIVE down(id) AS (
			SELECT p.file_id FROM permissions p JOIN files x ON x.id = p.file_id WHERE x.mime_type = 'application/vnd.google-apps.folder' AND ` + condition + `
			UNION SELECT c.id FROM down JOIN files c INDEXED BY files_folders ON c.parent_id = down.id
				WHERE c.mime_type = 'application/vnd.google-apps.folder' AND c.inherited_permissions_disabled = 0) SELECT id FROM down))`
}

// whereSharingShows keeps a term that tells whom items are shared with, held,
// to the items whose sharing the person sees: what they may edit, as the
// permissions' list has it (mayReadSharing), or whoever only reads a file
// would find out by asking for one address after another.
func (parser *queryParser) whereSharingShows(held string) (string, error) {
	groups, domains, err := parser.reach()
	if err != nil {
		return "", err
	}
	me := parser.person.UserID
	edits := parser.given(`p.role IN ('owner', 'organizer', 'fileOrganizer', 'writer') AND (p.type = 'anyone' OR `+theirs+` OR `+toDomains+`)`, me, groups, domains)
	parser.args = append(parser.args, me, me)
	return `(` + held + ` AND (` + edits + ` OR f.owner_id = ? OR f.inherited_permissions_disabled = 0 AND f.parent_id IN (WITH RECURSIVE down(id) AS (
		SELECT x.id FROM files x WHERE x.owner_id = ? AND x.mime_type = 'application/vnd.google-apps.folder'
		UNION SELECT c.id FROM down JOIN files c INDEXED BY files_folders ON c.parent_id = down.id
			WHERE c.mime_type = 'application/vnd.google-apps.folder' AND c.inherited_permissions_disabled = 0) SELECT id FROM down)))`, nil
}

// sharedOutside selects what someone outside the organization can open, or
// owns: what its mark says (API.sharedOutside).
func (parser *queryParser) sharedOutside() (string, error) {
	guests, err := parser.guests()
	if err != nil {
		return "", err
	}
	given := parser.given(`p.type = 'user' AND (p.user_id IS NULL OR p.user_id IN (SELECT value FROM json_each(?)))`, guests)
	parser.args = append(parser.args, guests)
	return "(" + given + ` OR f.owner_id IN (SELECT value FROM json_each(?)))`, nil
}

// guestsHere are the people of the drive who are outside the organization,
// as a JSON list.
func (api *API) guestsHere(ctx context.Context, q querier) (string, error) {
	people, err := idsOf(ctx, q, `SELECT user_id FROM members`)
	if err != nil {
		return "", err
	}
	guests, err := api.directory.GuestsAmong(ctx, people)
	if err != nil {
		return "", err
	}
	return listed(guests), nil
}

// visibilities are who an item is open to beyond the people it was given to,
// by the API's names, as the permissions p that say so.
var visibilities = map[string]string{
	"anyoneCanFind":  "p.type = 'anyone' AND p.allow_file_discovery = 1",
	"anyoneWithLink": "p.type = 'anyone' AND p.allow_file_discovery = 0",
	"domainCanFind":  "p.type = 'domain' AND p.allow_file_discovery = 1",
	"domainWithLink": "p.type = 'domain' AND p.allow_file_discovery = 0",
	"limited":        "p.type IN ('anyone', 'domain')",
}

// visibility reads a visibility term, of the item's own permissions and
// those its folders give it.
func (parser *queryParser) visibility(op string, value token) (string, error) {
	open, known := visibilities[value.text]
	if !known || !value.quoted || op != "=" && op != "!=" {
		return "", errQuery
	}
	parser.facts.discover = true
	condition := parser.given(open)
	if (op == "!=") != (value.text == "limited") {
		condition = "NOT " + condition
	}
	return condition, nil
}

// waitingTerms are what still waits on an item, as the search's window asks:
// an approval or a signature for the person to give, or one they asked for,
// or a comment given to them as a task. Each takes the person twice.
var waitingTerms = map[string]string{
	"awaitingMyApproval": `f.id IN (SELECT a.file_id FROM approvals a JOIN approval_reviewers v ON v.approval_id = a.id
		WHERE a.status = 'IN_PROGRESS' AND v.reviewer_id = ? AND v.response = 'NO_RESPONSE'
		UNION SELECT r.file_id FROM signature_signers s JOIN signature_requests r ON r.file_id = s.file_id
		WHERE r.status = 'PENDING' AND s.user_id = ? AND s.status = 'PENDING')`,
	"approvalRequestedByMe": `f.id IN (SELECT a.file_id FROM approvals a WHERE a.status = 'IN_PROGRESS' AND a.initiator_id = ?
		UNION SELECT r.file_id FROM signature_requests r WHERE r.status = 'PENDING' AND r.requester_id = ?)`,
	"assignedToMe": `f.id IN (SELECT c.file_id FROM comments c WHERE ? <> '' AND c.assignee_id = ? AND c.resolved = 0 AND c.deleted = 0)`,
}

func (parser *queryParser) waiting(field, op string, value token) (string, error) {
	if op != "=" || value.quoted {
		return "", errQuery
	}
	// Each asks of approvals and of signatures.
	parser.args = append(parser.args, parser.person.UserID, parser.person.UserID)
	switch strings.ToLower(value.text) {
	case "true":
		return waitingTerms[field], nil
	case "false":
		return "NOT " + waitingTerms[field], nil
	}
	return "", errQuery
}
