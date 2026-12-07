package app

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A comment's Markdown attaches a file that notion-create-file-upload or
// notion-create-attachment made by the suggested_markdown they give, as
// Notion's MCP takes one on a line of its own (seen 2026-11-11): the tag
// leaves the comment's text, at most three of them, naming what the file is
// — <image> a picture, <pdf> a PDF, <video> and <audio> theirs, <file> and
// <embed> any file. One among words, which Notion keeps as words, is attached
// too, the words around it kept: an upload's tag is never meant as text, and
// kept so it reached the comment and its notices as a raw tag with no file
// and no word of why (2026-12-02). A tag with the file's name inside,
// <file source="file-upload://…">report.pdf</file>, as a page's file block
// is written with its caption, is the same file's: kept as words, it reached
// the comment as a tag its reader could take nowhere, missing from its
// attachment-urls (2026-12-05); the file keeps its own name. A file given
// twice is attached once, as a comment holds each of its files once in the
// app and the API.

var mcpCommentAttachmentTag = regexp.MustCompile(
	`<(file|image|pdf|video|audio|embed)\s+source="file-upload://([^"\s]+)"\s*(?:/>|>[^<]*</(?:file|image|pdf|video|audio|embed)>)`,
)

// mcpCommentAttachments are the files a comment's Markdown attaches, by their
// IDs, and its text without their lines.
func mcpCommentAttachments(
	app core.App, authority mcpAuthority, current pageAuthorization, markdown string,
) (string, []string, error) {
	type attached struct{ tag, id string }
	lines := strings.Split(markdown, "\n")
	kept := make([]string, 0, len(lines))
	found := []attached{}
	for _, line := range lines {
		matches := mcpCommentAttachmentTag.FindAllStringSubmatch(line, -1)
		if matches == nil {
			kept = append(kept, line)
			continue
		}
		for _, match := range matches {
			found = append(found, attached{tag: match[1], id: match[2]})
		}
		// The words around a tag stay, one space where it stood between them.
		words := ""
		for index, piece := range strings.Split(mcpCommentAttachmentTag.ReplaceAllString(line, "\x00"), "\x00") {
			if index > 0 {
				piece = strings.TrimLeft(piece, " \t")
			}
			if piece = strings.TrimRight(piece, " \t"); piece != "" && strings.TrimSpace(words) != "" {
				piece = " " + piece
			}
			words += piece
		}
		if strings.TrimSpace(words) != "" {
			kept = append(kept, words)
		}
	}
	if len(found) == 0 {
		return markdown, nil, nil
	}
	if len(found) > notionCommentMaximumFiles {
		return "", nil, mcpInvalid("Comments support at most %d file attachments.", notionCommentMaximumFiles)
	}
	ids := make([]string, 0, len(found))
	seen := map[string]bool{}
	for _, file := range found {
		// Taken into the page's workspace by the one rule (mcp_file_attach.go).
		record, err := mcpAttachableFile(app, authority, file.id, current.Workspace.WorkspaceID)
		if err != nil {
			return "", nil, err
		}
		// As Notion's refuses a picture's tag on a text file (seen 2026-11-11).
		category := notionCommentAttachmentCategory(record.GetString("content_type"))
		if wanted := mcpCommentAttachmentKind(file.tag); wanted != "" && category != wanted {
			return "", nil, mcpInvalid("File upload %s is a %s file, and only %s files go here.", file.id, category, wanted)
		}
		if !seen[record.Id] {
			seen[record.Id] = true
			ids = append(ids, record.Id)
		}
	}
	return strings.Join(kept, "\n"), ids, nil
}

// mcpCommentAttachmentKind is the kind of file an attachment's tag takes, as
// a comment's file is told apart (notionCommentAttachmentCategory); "" for
// any file.
func mcpCommentAttachmentKind(tag string) string {
	switch tag {
	case "image", "pdf", "video", "audio":
		return tag
	}
	return ""
}

// mcpCommentFileAddress is a comment's file as get-comments names it for the
// connection's person: a download address of theirs, its path ending with the
// file's name as every hosted file's does (fileCapabilityNamedPath) and as a
// page's file is named in fetch, with the file's and the comment's IDs and its
// name after "#", which get-file-download-urls renews; "" when none can be
// sealed.
func mcpCommentFileAddress(app core.App, authority mcpAuthority, commentID string, file commentAttachment) string {
	secret, err := fileDownloadCapabilitySecret(app)
	if err != nil {
		return ""
	}
	token, _, err := sealFileDownloadCapabilityToken(secret, authority.PrincipalID, file.ID, time.Now().UTC())
	if err != nil {
		return ""
	}
	address, err := mcpServerURL(authority.Resource, fileCapabilityNamedPath(token, file.Name))
	if err != nil {
		return ""
	}
	fragment := url.Values{"file": {file.ID}, "comment": {commentID}}
	if file.Name != "" {
		fragment.Set("name", file.Name)
	}
	return address + "#" + fragment.Encode()
}

// mcpCommentFileReadable says a comment the connection may read holds a file.
func mcpCommentFileReadable(app core.App, authority mcpAuthority, commentID, fileID string) bool {
	comment, err := loadCommentByID(app, commentID)
	// dropped read: unread, the file is taken as one the agent can't open, the narrower side
	if err != nil {
		return false
	}
	ids, err := commentAttachmentIDs([]byte(comment.BodyJSON))
	if err != nil || !slices.Contains(ids, fileID) {
		return false
	}
	_, err = authorizeMCPCommentTarget(app, authority, comment.TargetID, permissionWorkspaceRead)
	return err == nil
}
