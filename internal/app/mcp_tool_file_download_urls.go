package app

import (
	"cmp"
	"context"
	"encoding/json"
	"html"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Notion's get-file-download-urls (seen 2026-11-13) gives fresh download
// addresses for the files a fetch names. Leafen's fetch names a file by its
// stable notion-file-block:// address, as Notion's (seen 2026-11-22;
// notion_page_markdown_file_blocks.go), and before 2026-11-22 by a download
// address of the reader's own that names the file and its block after "#"
// (notionMarkdownReader.fileAddresses), which expires: given either, or a
// leafen-file: reference, this gives a file on a page by its place: the
// page's address at the block that holds it, the same each time and without
// an end, which opens for whoever may read the page (resolveMCPFileLink). An
// address that ended in five minutes, handed to the person, was closed by the
// time they pressed it. A comment's file get-comments names and a file named
// by its ID as an upload names it (mcp_file_references.go) stand on no page:
// they are given a download address that ends, as fetch's include_file_urls
// and leafen_get_file give an agent that downloads the bytes itself.

const mcpFileDownloadMaximumReferences = 25

type notionMCPFileDownloadURLsInput struct {
	References []string `json:"references" jsonschema:"1 to 25 files: notion-file-block://… as the page's Markdown has it, an attachment-urls address, or an uploaded file's ID, file-upload://<ID> or leafen-file:<ID>"`
}

type notionMCPFileDownloadURL struct {
	Reference string `json:"reference"`
	URL       string `json:"url"`
	Name      string `json:"name,omitempty"`
	ExpiresAt string `json:"expires_at,omitempty" jsonschema:"When the address ends; one without it doesn't"`
}

type notionMCPFileUnresolved struct {
	Reference string `json:"reference"`
	Reason    string `json:"reason"`
}

type notionMCPFileDownloadURLsOutput struct {
	Files      []notionMCPFileDownloadURL `json:"files"`
	Unresolved []notionMCPFileUnresolved  `json:"unresolved"`
}

func registerMCPFileDownloadURLsTool(server *mcp.Server, app core.App, readOnly *mcp.ToolAnnotations) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "notion-get-file-download-urls", Title: "Get Leafen file links",
		Description: "Links to give the person for up to 25 files a fetch names, given exactly as the page's Markdown wrote them: each opens its page at the file, the same each time and without an end, for whoever may read the page. A comment's files (notion-get-comments' attachment-urls) and uploaded files by their ID or markdown_source get a download address that ends at expires_at. files lists those that resolved, unresolved the rest with why. To read a file yourself, use notion-get-file-content; keep the Markdown's addresses, not these, when editing or copying a page.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input notionMCPFileDownloadURLsInput) (*mcp.CallToolResult, notionMCPFileDownloadURLsOutput, error) {
		return getMCPFileDownloadURLs(ctx, app, input)
	})
}

// mcpFileReference reads the file, block or comment, and name a fetch's
// or get-comments' file address names.
func mcpFileReference(raw string) (fileID, blockID, commentID, name string) {
	// A stable address is taken exactly as fetch writes it, its & as it is
	// and its workspace named, as Notion's (seen 2026-11-22: one with &amp;
	// or without its query was invalid_reference).
	if stable := strings.TrimSpace(raw); strings.HasPrefix(stable, notionMarkdownFileBlockScheme) {
		if strings.Contains(stable, "&amp;") || !strings.Contains(stable, "?space_id=") {
			return "", "", "", ""
		}
	}
	// As the Markdown writes it, in an attribute: "&" as "&amp;".
	raw = html.UnescapeString(strings.TrimSpace(raw))
	// One named by its ID alone, as an upload or an import names it.
	if id := mcpUploadedFileID(raw); id != "" {
		return id, "", "", ""
	}
	if blockID, fileID, name, stable := notionMarkdownFileBlockReference(raw); stable {
		return fileID, blockID, "", name
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Fragment == "" {
		return "", "", "", ""
	}
	if file := strings.TrimSpace(parsed.Query().Get(mcpFilePlaceQuery)); file != "" {
		block, _ := strings.CutPrefix(parsed.Fragment, "block-")
		return file, block, "", ""
	}
	values, err := url.ParseQuery(parsed.Fragment)
	if err != nil {
		return "", "", "", ""
	}
	return strings.TrimSpace(values.Get("file")), strings.TrimSpace(values.Get("block")),
		strings.TrimSpace(values.Get("comment")), values.Get("name")
}

func getMCPFileDownloadURLs(ctx context.Context, app core.App, input notionMCPFileDownloadURLsInput) (*mcp.CallToolResult, notionMCPFileDownloadURLsOutput, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return nil, notionMCPFileDownloadURLsOutput{}, err
	}
	if len(input.References) == 0 || len(input.References) > mcpFileDownloadMaximumReferences {
		return nil, notionMCPFileDownloadURLsOutput{}, mcpInvalid("references names 1 to %d files", mcpFileDownloadMaximumReferences)
	}
	secret, err := fileDownloadCapabilitySecret(app)
	if err != nil {
		return nil, notionMCPFileDownloadURLsOutput{}, failedBecause(errMCPToolFailed, err)
	}
	output := notionMCPFileDownloadURLsOutput{Files: []notionMCPFileDownloadURL{}, Unresolved: []notionMCPFileUnresolved{}}
	for _, reference := range input.References {
		file, reason, err := resolveMCPFileLink(app, authority, secret, reference)
		if err != nil {
			return nil, notionMCPFileDownloadURLsOutput{}, err
		}
		if reason != "" {
			output.Unresolved = append(output.Unresolved, notionMCPFileUnresolved{Reference: reference, Reason: reason})
			continue
		}
		output.Files = append(output.Files, file)
	}
	return nil, output, nil
}

// mcpFilePlaceQuery names, in a page's address at a block, the file the block
// holds, so the address given back is read as that file's.
const mcpFilePlaceQuery = "file"

// resolveMCPFileLink is the link a person opens a file with: its place on its
// page or, for one on no page, a download address that ends.
func resolveMCPFileLink(app core.App, authority mcpAuthority, secret, reference string) (notionMCPFileDownloadURL, string, error) {
	fileID, blockID, commentID, _ := mcpFileReference(reference)
	if fileID == "" || blockID == "" || commentID != "" {
		return resolveMCPFileDownload(app, authority, secret, reference)
	}
	read, name, reason := readMCPReferencedFile(app, authority, reference)
	if reason != "" {
		return notionMCPFileDownloadURL{}, reason, nil
	}
	read.Filesystem.Close()
	resolved, _ := resolveNotionBlockID(app, strings.TrimSpace(blockID))
	block, found, err := loadStoredNotionBlock(app, resolved)
	if err != nil {
		return notionMCPFileDownloadURL{}, "", failedBecause(errMCPToolFailed, err)
	}
	if !found {
		return resolveMCPFileDownload(app, authority, secret, reference)
	}
	address := mcpPageURL(authority, block.PageID) + "?" + mcpFilePlaceQuery + "=" + url.QueryEscape(read.Record.Id) + pageBlockAnchor(app, block.PageID, block.ID)
	return notionMCPFileDownloadURL{Reference: reference, URL: address, Name: name}, "", nil
}

// mcpNotFileAddress is why a reference that isn't a file's address gives none.
const mcpNotFileAddress = "not a file address notion-fetch or notion-get-comments gave"

// readMCPReferencedFile is the file a fetch or get-comments names, read as
// the connection may read it, with the name it goes by there, or why it
// isn't. Its storage is the caller's to close.
func readMCPReferencedFile(app core.App, authority mcpAuthority, reference string) (authorizedProductFileRead, string, string) {
	none := authorizedProductFileRead{}
	fileID, blockID, commentID, name := mcpFileReference(reference)
	if fileID == "" {
		return none, "", mcpNotFileAddress
	}
	// A file on a block is read as the block's page is, a narrowed
	// connection's pages among them, and one on a comment as the
	// comment is; one named alone, as its workspace's.
	if commentID != "" {
		if !mcpCommentFileReadable(app, authority, commentID, fileID) {
			return none, "", "this connection can't read that comment, or the file is gone from it"
		}
	} else if blockID != "" {
		if !mcpBlockFileReadable(app, authority, blockID, fileID) {
			return none, "", "this connection can't open that file, or it is gone from its block"
		}
	} else if authority.PagesNarrowed {
		return none, "", "give the file's address as notion-fetch wrote it, which names its block"
	}
	read, err := authorizeProductFileRead(app, authority.PrincipalID, fileID)
	if isDLPPolicyDecisionError(err) {
		_, _, said := dlpRefusalSaid(err)
		return none, "", said
	}
	if err != nil {
		return none, "", "this connection can't open that file, or it is gone"
	}
	if !authority.reaches(read.Record.GetString("workspace")) {
		read.Filesystem.Close()
		return none, "", "that file is outside the workspaces this connection was given"
	}
	// Noted by the file itself: an address may name it in ways its call's words don't show (namedByCall).
	noteOutsideReads(app, agentContentReader(authority), []contentRead{{Kind: "file", ID: read.Record.Id, How: contentReadOpen}})
	return read, cmp.Or(name, read.Record.GetString("name"), read.Record.GetString("original_name")), ""
}

// resolveMCPFileDownload is a fresh download address for a file a fetch or
// get-comments names, or why there is none.
func resolveMCPFileDownload(app core.App, authority mcpAuthority, secret, reference string) (notionMCPFileDownloadURL, string, error) {
	read, name, reason := readMCPReferencedFile(app, authority, reference)
	if reason != "" {
		return notionMCPFileDownloadURL{}, reason, nil
	}
	read.Filesystem.Close()
	token, expiresAt, err := sealToolFileToken(app, secret, authority, read.Record.Id)
	if err != nil {
		return notionMCPFileDownloadURL{}, "", failedBecause(errMCPToolFailed, err)
	}
	// Its path ends with the file's name, as Notion's signed URLs do (fileCapabilityNamedPath).
	address, err := mcpServerURL(authority.Resource, fileCapabilityNamedPath(token, read.Record.GetString("original_name")))
	if err != nil {
		return notionMCPFileDownloadURL{}, "", failedBecause(errMCPToolFailed, err)
	}
	return notionMCPFileDownloadURL{Reference: reference, URL: address, Name: name, ExpiresAt: mcpTimestamp(expiresAt, authority.clock())}, "", nil
}

// mcpBlockFileReadable is whether the connection reads the page of the block
// an address names a file by, and the block keeps that file: a file block's
// own, or a callout's uploaded icon, which fetch names by the callout
// (notionMarkdownCalloutIcon).
func mcpBlockFileReadable(app core.App, authority mcpAuthority, blockID, fileID string) bool {
	if _, content, err := authorizeMCPPageFileBlock(app, authority, blockID, permissionWorkspaceRead); err == nil {
		return content.FileID == fileID
	}
	resolved, ok := resolveNotionBlockID(app, strings.TrimSpace(blockID))
	if !ok {
		return false
	}
	block, found, err := loadStoredNotionBlock(app, resolved)
	// dropped read: unread, the file is taken as one the agent can't open, the narrower side
	if err != nil || !found || graphCalloutIconFileID(block.Type, json.RawMessage(block.Content)) != fileID {
		return false
	}
	if _, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{PageChecked: true, WorkspaceID: block.WorkspaceID}, permissionWorkspaceRead); err != nil {
		return false
	}
	page, err := authorizePageBody(app, authority.PrincipalID, block.PageID, permissionWorkspaceRead)
	// dropped read: unread, the file is taken as one the agent can't open, the narrower side
	return err == nil && page.Workspace.WorkspaceID == block.WorkspaceID
}
