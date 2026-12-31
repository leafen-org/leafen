package app

import (
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// maxPublicDiscussionComments is how many comments a visitor's "토론"
// reads at a time, oldest first; nextCursor reads on to the newest.
const maxPublicDiscussionComments = 200

// readPublicContentDiscussions answers a visitor's "토론", a public page
// showing its discussions to anyone the link reaches:
// the page's comments with their authors' names and pictures, read only —
// no attachments, reactions or anything kept for one reader.
func readPublicContentDiscussions(app core.App, input publicContentDiscussionsRequest, viewSecret string) (publicContentDiscussionsResponse, error) {
	// Only a web link's page shows them: a site's header has no "토론".
	if action := strings.TrimSpace(input.Action); action != publicContentActionDiscussions {
		return publicContentDiscussionsResponse{}, refuse(errPublicContentInvalid, "action is %s, not %q", publicContentActionDiscussions, action)
	}
	if kind := strings.TrimSpace(input.SourceKind); kind != publicContentSourceShare {
		return publicContentDiscussionsResponse{}, refuse(errPublicContentInvalid,
			"sourceKind is %s, not %q: only a web link's page shows its discussions", publicContentSourceShare, kind)
	}
	snapshot := publicContentSnapshotRequest{
		Action: publicContentActionSnapshot, SourceKind: input.SourceKind,
		Token: input.Token, SiteSlug: input.SiteSlug, PageID: input.PageID,
	}
	now := time.Now().UTC()
	authorization, _, page, err := authorizePublicContentPage(app, &snapshot, viewSecret, now)
	if err != nil {
		return publicContentDiscussionsResponse{}, err
	}
	after, err := decodeTextIDCursor(input.Cursor)
	if err != nil {
		return publicContentDiscussionsResponse{}, refuse(errPublicContentInvalid, "cursor isn't the nextCursor of the last answer: start again without it")
	}
	rows := []storedComment{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[workspace_id]],[[page_id]],[[target_kind]],[[target_id]],
			[[block_id]],[[parent_id]],[[author_id]],
			[[body_json]],[[notion_discussion_id]],[[resolved]],[[revision]],
			[[created_at]],[[updated_at]],[[edited_at]]
		FROM {{leafen_comments}} INDEXED BY [[idx_leafen_comments_page_order]]
		WHERE [[workspace_id]]={:workspaceId} AND [[page_id]]={:pageId}
			AND [[target_kind]]='page' AND [[target_id]]={:pageId}
			AND ({:afterId} = '' OR [[created_at]] > {:afterAt} OR ([[created_at]] = {:afterAt} AND [[id]] > {:afterId}))
		ORDER BY [[created_at]],[[id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"workspaceId": authorization.Workspace.Id, "pageId": page.Id, "limit": maxPublicDiscussionComments + 1,
		"afterAt": after.At, "afterId": after.ID,
	}).All(&rows); err != nil {
		return publicContentDiscussionsResponse{}, err
	}
	response := publicContentDiscussionsResponse{
		Items: []publicDiscussionComment{}, People: []commentActorProfile{}, SourceRevision: authorization.SourceRevision,
	}
	if len(rows) > maxPublicDiscussionComments {
		rows = rows[:maxPublicDiscussionComments]
		response.NextCursor = encodeTextIDCursor(rows[len(rows)-1].CreatedAt, rows[len(rows)-1].ID)
	}
	records := make([]commentRecord, 0, len(rows))
	for _, row := range rows {
		record, err := renderComment(row)
		if err != nil {
			return publicContentDiscussionsResponse{}, err
		}
		records = append(records, record)
	}
	// A quote and a comment's words read to the visitor as the page's mentions
	// do: one they may not open without its page's name (comment_quote_readers.go).
	originals, err := commentListOriginals(app, rows, records)
	if err != nil {
		return publicContentDiscussionsResponse{}, err
	}
	closer := publicVisitorCloser(app, authorization, now, page.Id)
	if err := originals.quotesAsReadBy(app, records, func([]mentionTarget) searchMentionCloser { return closer() }, ""); err != nil {
		return publicContentDiscussionsResponse{}, err
	}
	commentsAsReadBy(app, records, closer)
	if err := attachCommentWriters(app, records); err != nil {
		return publicContentDiscussionsResponse{}, err
	}
	authors := make([]string, 0, len(rows))
	for _, record := range records {
		response.Items = append(response.Items, publicDiscussionComment{
			ID: record.ID, BlockID: record.BlockID, ParentID: record.ParentID, AuthorID: record.AuthorID,
			Body: record.Body, Resolved: record.Resolved, CreatedAt: record.CreatedAt, EditedAt: record.EditedAt,
			WriterName: record.WriterName,
		})
		authors = append(authors, record.AuthorID)
	}
	if response.People, err = readCanonicalActorProfiles(app, authors); err != nil {
		return publicContentDiscussionsResponse{}, err
	}
	// The pictures other sites keep that they draw (public_content_pictures.go).
	response.Pictures, err = publicPictureSignatures(app, response)
	return response, err
}
