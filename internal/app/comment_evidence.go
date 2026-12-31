package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an organization's content search tells of a comment beside its stored
// body, one still there and one kept for a legal hold (held_comments.go)
// alike: its words in one line however they are formatted, the files
// attached to it by name, the reactions on it, and who wrote it where an
// import brought it from someone with no account here.

// EvidenceComment is a comment a content search tells, by its stored parts.
type EvidenceComment struct {
	ID, ParentID, Body string
}

// EvidenceCommentParts are what it tells of one.
type EvidenceCommentParts struct {
	Words string
	// Written is what its writer wrote in it, each text by itself, which a
	// search for words looks in (evidenceCommentWritten).
	Written []string
	// Links are where its words link to.
	Links       []EvidenceLink
	Attachments []EvidenceCommentFile
	// WriterID and WriterName are of the one an import brought it from; both
	// are "" for a comment its own author wrote.
	WriterID, WriterName string
}

type EvidenceCommentFile struct {
	ID          string `json:"id" db:"id"`
	Name        string `json:"name" db:"original_name"`
	ContentType string `json:"contentType" db:"content_type"`
	Size        int64  `json:"size" db:"size"`
}

// EvidenceReaction is a reaction on a comment; UserName is the caller's to say.
type EvidenceReaction struct {
	CommentID string `json:"-" db:"comment_id"`
	Emoji     string `json:"emoji" db:"emoji"`
	UserID    string `json:"userId" db:"user_id"`
	UserName  string `json:"userName,omitempty" db:"-"`
	CreatedAt string `json:"createdAt" db:"created_at"`
}

// EvidenceCommentsParts reads them for the workspace's comments, by their IDs.
func EvidenceCommentsParts(app core.App, workspaceID string, comments []EvidenceComment) (map[string]EvidenceCommentParts, error) {
	bodies, named, all := make(map[string]json.RawMessage, len(comments)), map[string][]string{}, []string{}
	for _, comment := range comments {
		bodies[comment.ID] = json.RawMessage(comment.Body)
		// One whose files can't be read of its body names none.
		if ids, err := commentAttachmentIDs(json.RawMessage(comment.Body)); err == nil {
			named[comment.ID] = ids
			all = append(all, ids...)
		}
	}
	files, err := evidenceCommentFiles(app, workspaceID, uniqueStrings(all))
	if err != nil {
		return nil, err
	}
	writers, err := importedCommentWriters(app, workspaceID, bodies)
	if err != nil {
		return nil, err
	}
	parts := make(map[string]EvidenceCommentParts, len(comments))
	for _, comment := range comments {
		words, links := evidenceCommentWords(comment)
		one := EvidenceCommentParts{
			Words: words, Links: links, Written: evidenceCommentWritten(comment),
			WriterID: writers[comment.ID].ID, WriterName: writers[comment.ID].Name,
		}
		for _, id := range named[comment.ID] {
			if file, there := files[id]; there {
				one.Attachments = append(one.Attachments, file)
			}
		}
		parts[comment.ID] = one
	}
	return parts, nil
}

// evidenceCommentFiles are the workspace's files among those named that are
// whole, as availableGraphFileRecords has them, but read where app reads: its
// records are looked up as they stand now, whatever moment an export reads at.
func evidenceCommentFiles(app core.App, workspaceID string, ids []string) (map[string]EvidenceCommentFile, error) {
	files := map[string]EvidenceCommentFile{}
	if len(ids) == 0 {
		return files, nil
	}
	deleting, err := pendingProductFileDeletionIDs(app, ids)
	if err != nil {
		return nil, err
	}
	uploading, err := incompleteProductFileUploadIDs(app, ids)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	read := []EvidenceCommentFile{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[original_name]], [[content_type]], [[size]] FROM {{leafen_files}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[workspace]] = {:workspace}
			AND [[authority_state]] = {:whole} AND [[created_by]] <> ''
	`).Bind(dbx.Params{"ids": string(encoded), "workspace": workspaceID, "whole": fileAuthorityWorkspace}).All(&read); err != nil {
		return nil, err
	}
	for _, file := range read {
		_, goes := deleting[file.ID]
		_, comes := uploading[file.ID]
		if !goes && !comes {
			files[file.ID] = file
		}
	}
	return files, nil
}

// evidenceCommentWords is what a comment says and where its words link to, or
// for a suggested edit's thread what it suggests.
func evidenceCommentWords(comment EvidenceComment) (string, []EvidenceLink) {
	if facts, suggestion := suggestionThreadOf(comment.ParentID, []byte(comment.Body)); suggestion {
		return suggestionThreadLine("en", facts), nil
	}
	spans := evidenceCommentSpans(comment)
	_, words := graphTextSpansAndText(spans)
	return words, evidenceSpanLinks(spans)
}

// evidenceCommentSpans is a comment's own text.
func evidenceCommentSpans(comment EvidenceComment) []graphTextSpan {
	body := struct {
		Rich []struct {
			Text string `json:"text"`
			Link string `json:"link"`
		} `json:"rich"`
	}{}
	_ = json.Unmarshal([]byte(comment.Body), &body)
	spans := make([]graphTextSpan, 0, len(body.Rich))
	for _, span := range body.Rich {
		spans = append(spans, graphTextSpan{Text: span.Text, Link: span.Link})
	}
	return spans
}

// evidenceCommentWritten is what a person wrote in a comment beside its links:
// its words, or for a suggested edit's thread the words it puts in
// and takes out, and its blocks' as it settled, without what suggestionThreadLine
// says around them ("Replace:", "with:", "Add: line break").
func evidenceCommentWritten(comment EvidenceComment) []string {
	facts, suggestion := suggestionThreadOf(comment.ParentID, []byte(comment.Body))
	if !suggestion {
		_, words := graphTextSpansAndText(evidenceCommentSpans(comment))
		return []string{words}
	}
	written := append([]string{facts.Text, facts.Replaced, facts.Head}, facts.Lines...)
	for _, block := range facts.Settled {
		written = append(written, block.Before, block.After)
	}
	return written
}

// EvidenceCommentsReactions are the reactions on the comments, in the order
// they were left.
func EvidenceCommentsReactions(app core.App, commentIDs []string) (map[string][]EvidenceReaction, error) {
	encoded, err := json.Marshal(commentIDs)
	if err != nil {
		return nil, err
	}
	left := []EvidenceReaction{}
	if err := app.DB().NewQuery(`
		SELECT [[comment_id]], [[emoji]], [[user_id]], [[created_at]] FROM {{leafen_comment_reactions}}
		WHERE [[comment_id]] IN (SELECT [[value]] FROM json_each({:comments}))
		ORDER BY [[comment_id]], [[created_at]], [[user_id]], [[emoji]]
	`).Bind(dbx.Params{"comments": string(encoded)}).All(&left); err != nil {
		return nil, err
	}
	reactions := map[string][]EvidenceReaction{}
	for _, one := range left {
		reactions[one.CommentID] = append(reactions[one.CommentID], one)
	}
	return reactions, nil
}
