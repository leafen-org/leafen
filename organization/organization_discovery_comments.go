package organization

import (
	"cmp"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A content search's file tells the comments as they stand ("comment"), and
// after them what a legal hold kept of those deleted or changed while it
// covered them: each one deleted ("deleted_comment"), with who deleted it and
// when, and each one's earlier words ("comment_version"), with who replaced
// them and when (internal/app/held_comments.go). Nowhere else is told that
// anything was kept. A search that leaves out the trash leaves these out too:
// it asks for what is there.

const organizationDiscoveryEntityHeldComments = "heldComments"

// discoveryCommentEnd is how a comment, or its earlier words, went.
type discoveryCommentEnd struct {
	CommentID       string `json:"commentId,omitempty"`
	DeletedBy       string `json:"deletedBy,omitempty"`
	DeletedByName   string `json:"deletedByName,omitempty"`
	DeletedAt       string `json:"deletedAt,omitempty"`
	DeletedThrough  string `json:"deletedThrough,omitempty"`
	DeletedWith     string `json:"deletedWith,omitempty"`
	ReplacedBy      string `json:"replacedBy,omitempty"`
	ReplacedByName  string `json:"replacedByName,omitempty"`
	ReplacedAt      string `json:"replacedAt,omitempty"`
	ReplacedThrough string `json:"replacedThrough,omitempty"`
}

// organizationDiscoveryCommentCandidate is a comment there, or a line kept of
// one: What, Line and the columns after them are a line's.
type organizationDiscoveryCommentCandidate struct {
	ID           string `db:"id"`
	PageID       string `db:"page_id"`
	TargetKind   string `db:"target_kind"`
	TargetID     string `db:"target_id"`
	BlockID      string `db:"block_id"`
	ParentID     string `db:"parent_id"`
	AuthorID     string `db:"author_id"`
	Through      string `db:"through"`
	BodyJSON     string `db:"body_json"`
	CreatedAt    string `db:"created_at"`
	UpdatedAt    string `db:"updated_at"`
	EditedAt     string `db:"edited_at"`
	What         string `db:"what"`
	Line         int64  `db:"line"`
	GoneWith     string `db:"gone_with"`
	PageTitle    string `db:"page_title"`
	AuthorName   string `db:"author_name"`
	Reactions    string `db:"reactions_json"`
	EndedBy      string `db:"changed_by"`
	EndedThrough string `db:"changed_through"`
	EndedAt      int64  `db:"changed_at"`
	Holds        string `db:"holds_json"`
}

// logicalPageID is the page a comment's item names: a database item's comment
// by the item, not by the page holding its database.
func (row organizationDiscoveryCommentCandidate) logicalPageID() string {
	if row.TargetKind == leafen.CommentTargetDatabaseRow {
		return row.TargetID
	}
	return row.PageID
}

// discoveryCommentPageSQL is logicalPageID in SQL.
const discoveryCommentPageSQL = `CASE WHEN [[target_kind]]='` + leafen.CommentTargetDatabaseRow + `' THEN [[target_id]] ELSE [[page_id]] END`

// readOrganizationDiscoveryComments reads the workspace's next comments after
// the cursor and keeps those on its pages out of the trash, a database item's
// with its item out of it too, or those on any of its pages when the trash is
// asked for.
func readOrganizationDiscoveryComments(
	app core.App, payload organizationDiscoveryExportJobPayload, workspace organizationDiscoveryWorkspace, doing organizationDiscoveryNow,
) ([]discoveryItem, int, string, error) {
	read, params := []organizationDiscoveryCommentCandidate{}, discoveryCandidateParams(payload, workspace)
	err := app.DB().NewQuery(`
		SELECT [[id]],[[page_id]],[[target_kind]],[[target_id]],[[block_id]],[[parent_id]],[[author_id]],
			[[connection_name]] AS [[through]],[[body_json]],[[created_at]],[[updated_at]],[[edited_at]]
		FROM {{leafen_comments}}
		WHERE [[workspace_id]]={:workspaceId} AND [[id]]>{:after}` + doing.onFound(discoveryCommentPageSQL, params) + `
		ORDER BY [[id]] LIMIT {:limit}
	`).Bind(params).All(&read)
	if err != nil || len(read) == 0 {
		return nil, 0, "", err
	}
	onPages := make([]string, 0, 2*len(read))
	for _, row := range read {
		onPages = append(onPages, row.PageID)
		if row.TargetKind == leafen.CommentTargetDatabaseRow {
			onPages = append(onPages, row.TargetID)
		}
	}
	pages, err := organizationDiscoveryPagesOf(app, onPages, payload.Filter.IncludeTrashed)
	if err != nil {
		return nil, 0, "", err
	}
	rows, ids := make([]organizationDiscoveryCommentCandidate, 0, len(read)), []string{}
	for _, row := range read {
		if pages.holdsComment(row, workspace.ID) && !doing.known(row.logicalPageID()) {
			rows, ids = append(rows, row), append(ids, row.ID)
		}
	}
	reactions, err := leafen.EvidenceCommentsReactions(app, ids)
	if err != nil {
		return nil, 0, "", err
	}
	items, err := discoveryComments(app, payload, workspace, doing, rows, reactions)
	return items, len(read), read[len(read)-1].ID, err
}

// readOrganizationDiscoveryHeldComments reads the next lines kept of the
// workspace's comments after the cursor, "comment|line".
func readOrganizationDiscoveryHeldComments(
	app core.App, payload organizationDiscoveryExportJobPayload, workspace organizationDiscoveryWorkspace, doing organizationDiscoveryNow,
) ([]discoveryItem, int, string, error) {
	if !payload.Filter.IncludeTrashed {
		return nil, 0, "", nil
	}
	params := discoveryCandidateParams(payload, workspace)
	comment, line, _ := strings.Cut(payload.EntityCursor, "|")
	after, _ := strconv.ParseInt(line, 10, 64)
	params["comment"], params["line"] = comment, after
	read := []organizationDiscoveryCommentCandidate{}
	if err := app.DB().NewQuery(`
		SELECT [[comment_id]] AS [[id]],[[page_id]],[[target_kind]],[[target_id]],[[block_id]],[[parent_id]],[[author_id]],
			[[written_through]] AS [[through]],[[body_json]],[[created_at]],'' AS [[updated_at]],[[edited_at]],
			[[what]],{{leafen_held_comments}}.[[id]] AS [[line]],[[gone_with]],[[page_title]],[[author_name]],[[reactions_json]],
			[[changed_by]],[[changed_through]],[[changed_at]],[[holds_json]]
		FROM {{leafen_held_comments}}
		WHERE [[workspace_id]]={:workspaceId} AND ([[comment_id]],{{leafen_held_comments}}.[[id]])>({:comment},{:line})` +
		doing.onFound(discoveryCommentPageSQL, params) + `
		ORDER BY [[comment_id]],{{leafen_held_comments}}.[[id]] LIMIT {:limit}
	`).Bind(params).All(&read); err != nil || len(read) == 0 {
		return nil, 0, "", err
	}
	last, count := read[len(read)-1], len(read)
	read = slices.DeleteFunc(read, func(row organizationDiscoveryCommentCandidate) bool { return doing.known(row.logicalPageID()) })
	items := []discoveryItem{}
	// A comment's lines are read one at a time: its parts go by its ID.
	for start := 0; start < len(read); {
		end, seen := start, map[string]bool{}
		for ; end < len(read) && !seen[read[end].ID]; end++ {
			seen[read[end].ID] = true
		}
		reactions := map[string][]leafen.EvidenceReaction{}
		for _, row := range read[start:end] {
			left := []leafen.EvidenceReaction{}
			if err := json.Unmarshal([]byte(row.Reactions), &left); err != nil {
				return nil, 0, "", errOrganizationDiscoveryUnavailable
			}
			reactions[row.ID] = left
		}
		told, err := discoveryComments(app, payload, workspace, doing, read[start:end], reactions)
		if err != nil {
			return nil, 0, "", err
		}
		items, start = append(items, told...), end
	}
	return items, count, last.ID + "|" + strconv.FormatInt(last.Line, 10), nil
}

// discoveryComments are the items of the comments, or of lines kept of them,
// a search asks for.
func discoveryComments(
	app core.App, payload organizationDiscoveryExportJobPayload, workspace organizationDiscoveryWorkspace,
	doing organizationDiscoveryNow, rows []organizationDiscoveryCommentCandidate, reactions map[string][]leafen.EvidenceReaction,
) ([]discoveryItem, error) {
	comments := make([]leafen.EvidenceComment, 0, len(rows))
	for _, row := range rows {
		comments = append(comments, leafen.EvidenceComment{ID: row.ID, ParentID: row.ParentID, Body: row.BodyJSON})
	}
	parts, err := leafen.EvidenceCommentsParts(app, workspace.ID, comments)
	if err != nil {
		return nil, err
	}
	items := make([]discoveryItem, 0, len(rows))
	for _, row := range rows {
		content := map[string]any{
			"plainText": parts[row.ID].Words, "body": discoveryJSONValue(row.BodyJSON),
			"targetKind": row.TargetKind, "blockId": row.BlockID,
		}
		if row.ParentID != "" {
			content["parentId"] = row.ParentID
		}
		if links := parts[row.ID].Links; len(links) > 0 {
			content[discoveryLinksKey] = links
		}
		if files := parts[row.ID].Attachments; len(files) > 0 {
			content["attachments"] = files
		}
		if left := reactions[row.ID]; len(left) > 0 {
			content[discoveryReactionsKey] = left
		}
		item := discoveryItem{
			Type: "comment", ID: row.ID, OrganizationID: payload.OrganizationID,
			WorkspaceID: workspace.ID, WorkspaceName: workspace.Name, PageID: row.logicalPageID(),
			CustodianUserIDs: discoveryCustodians(row.AuthorID, row.EndedBy),
			CreatedAt:        discoveryDateTime(row.CreatedAt),
			UpdatedAt:        discoveryDateTime(cmp.Or(row.UpdatedAt, row.EditedAt, row.CreatedAt)),
			discoveryAuthors: discoveryCommentAuthors(row, parts[row.ID]),
			Content:          content,
			said:             parts[row.ID].Written,
		}
		if row.What != "" {
			content["pageTitle"] = row.PageTitle
			item.end(row)
			if err := json.Unmarshal([]byte(row.Holds), &item.holds); err != nil {
				return nil, errOrganizationDiscoveryUnavailable
			}
		}
		if doing.takes(&item, payload.Filter) {
			items = append(items, item)
		}
	}
	return items, nil
}

// discoveryCommentAuthors says who wrote a comment: its author, who alone may
// change it, or the one an import brought it from.
func discoveryCommentAuthors(row organizationDiscoveryCommentCandidate, parts leafen.EvidenceCommentParts) discoveryAuthors {
	said := discoveryAuthors{CreatedBy: row.AuthorID, CreatedThrough: row.Through}
	if name := cmp.Or(row.AuthorName, parts.WriterName); name != "" {
		said.CreatedBy, said.CreatedByName = parts.WriterID, name
	}
	if row.EditedAt != "" {
		said.LastEditedBy, said.LastEditedAt = row.AuthorID, discoveryDateTime(row.EditedAt)
	}
	return said
}

// end says how the comment went, or its earlier words: those are written when
// it was last changed before, or made.
func (item *discoveryItem) end(row organizationDiscoveryCommentCandidate) {
	at := discoveryMillis(row.EndedAt)
	// A line's own ID: a comment has one for each time it changed.
	item.ID, item.CommentID = row.ID+":"+strconv.FormatInt(row.Line, 10), row.ID
	if row.What == "deleted" {
		item.Type = "deleted_comment"
		item.DeletedBy, item.DeletedAt, item.DeletedThrough = row.EndedBy, at, row.EndedThrough
		item.DeletedWith = row.GoneWith
		return
	}
	item.Type = "comment_version"
	item.ReplacedBy, item.ReplacedAt, item.ReplacedThrough = row.EndedBy, at, row.EndedThrough
}

const discoveryReactionsKey = "reactions"

// reactions are those on the comment the item is of.
func (item discoveryItem) reactions() []leafen.EvidenceReaction {
	left, _ := item.Content[discoveryReactionsKey].([]leafen.EvidenceReaction)
	return left
}
