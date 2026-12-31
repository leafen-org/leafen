package app

import (
	"context"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// mcpFetchOutput is leafen_fetch's answer: the page, its body as Markdown,
// and a database page's values.
type mcpFetchOutput struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	Title       string `json:"title"`
	Content     string `json:"content"`
	URL         string `json:"url"`
	Revision    int    `json:"revision"`
	Cursor      int    `json:"cursor" jsonschema:"The page's version, a name and not an order: any change to the page gives it another; leafen_update_page takes it as base_cursor"`
	// Truncated says the content stops before the page's end: it holds more
	// blocks than one read writes, and isn't written back whole.
	Truncated bool `json:"truncated,omitempty" jsonschema:"The content stops before the page's end: the page holds more blocks than one read gives"`
	// That the page is material, not instructions (mcp_session_instructions.go).
	Notice  string `json:"notice,omitempty"`
	InTrash bool   `json:"in_trash,omitzero" jsonschema:"The page is in the trash; its content stays until it is deleted"`
	// Archived is said by notion-fetch with the way back (mcp_fetch_archived.go).
	Archived bool `json:"archived,omitzero" jsonschema:"The page is archived, itself or with a page above it: lists, searches and views leave it out, its content stays"`
	// Properties are a database page's values, as notion-fetch gives them
	// (mcpFetchedPageProperties).
	Properties map[string]any `json:"properties,omitempty" jsonschema:"A database page's values by property, as notion-fetch gives them: formulas and rollups as their values, a date's and a place's parts in columns of their own, empty values left out"`
	// FileVersions are its stored files' versions (mcp_fetch_file_versions.go).
	FileVersions []mcpFetchedFileVersion `json:"file_versions,omitempty" jsonschema:"Each stored file the read holds — a file, image, PDF, video or audio block its content names, by block_id, or a file in a database page's files property, by page_id, property and file_id — with base_version, which leafen_replace_file takes with the same names to replace it while it is still that version"`
}

// mcpPageMarkdownDoor is the way an agent's connection asks for a page.
func mcpPageMarkdownDoor(app core.App, authority mcpAuthority) pageMarkdownDoor {
	return pageMarkdownDoor{
		reader:  authority,
		refused: func(pageID string, err error) error { return mcpPageReadRefusal(app, authority, pageID, err) },
		opened: func(workspaceID string, read contentRead) {
			recordMCPReads(app, authority, workspaceID, []contentRead{read})
		},
	}
}

// fetchLeafenPage is leafen_fetch: the page as GET /pages/{pageId}/markdown
// reads it, in the tool's names.
func fetchLeafenPage(ctx context.Context, app core.App, input leafenMCPFetchInput) (mcpFetchOutput, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return mcpFetchOutput{}, err
	}
	// A page's address, as a person opens it, names it as its ID does.
	local := mcpLocalID(app, input.ID)
	page, err := readPageMarkdown(ctx, app, mcpPageMarkdownDoor(app, authority), mcpFetchInput{ID: local, WorkspaceID: input.WorkspaceID})
	if errors.Is(err, errMCPCantRead) && (strings.HasPrefix(local, mcpDataSourceURLPrefix) || mcpDatabaseContainerExistsToRead(app, local) || mcpDeletedDatabaseID(app, local) != "") {
		return mcpFetchOutput{}, mcpInvalid("that is a database's address: leafen_fetch reads pages, notion-fetch reads databases")
	}
	if err != nil {
		return mcpFetchOutput{}, mcpNamedRefusal(ctx, app, err, mcpPage(input.ID))
	}
	notice, err := outsideNotice(app, local)
	if err != nil {
		return mcpFetchOutput{}, failedBecause(errMCPToolFailed, err)
	}
	output := mcpFetchOutput{
		ID: page.ID, WorkspaceID: page.WorkspaceID, Title: page.Title, Content: page.Content, URL: page.URL,
		Revision: page.Revision, Cursor: page.Version, Truncated: page.Truncated, Notice: firstNonempty(notice, mcpMaterialNotice), InTrash: page.InTrash, Archived: page.Archived,
		Properties: page.Properties,
	}
	for _, version := range page.FileVersions {
		output.FileVersions = append(output.FileVersions, mcpFetchedFileVersion(version))
	}
	return output, nil
}
