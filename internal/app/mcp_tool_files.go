package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"leafen.org/leafen/internal/filetext"
)

const (
	mcpAttachmentInlineMaximumBytes = 200 << 10
	mcpAttachmentURLMaximumBytes    = 5 << 20
)

type notionMCPCreateFileUploadInput struct {
	Filename    string `json:"filename" jsonschema:"Filename, including an extension"`
	ContentType string `json:"content_type,omitempty" jsonschema:"Optional MIME type matching the filename"`
}

type notionMCPCreateFileUploadOutput struct {
	UploadURL     string            `json:"upload_url"`
	UploadHeaders map[string]string `json:"upload_headers"`
	FileUploadID  string            `json:"file_upload_id"`
	ExpiresAt     string            `json:"expires_at"`
	// UploadRequest is how the file goes to upload_url (mcp_file_upload_request.go).
	UploadRequest *mcpFileUploadRequest `json:"upload_request,omitempty" jsonschema:"How to send the file to upload_url: the method, the body and its form field, and a curl line to run with the local file's path"`
	// FilenameNote says a filename that didn't read, and the name the file
	// goes by (mcp_file_upload_name.go).
	FilenameNote string `json:"filename_note,omitempty" jsonschema:"Present when filename wasn't readable text: the name the file is kept under instead"`
}

type notionMCPCreateAttachmentInput struct {
	Filename     string  `json:"filename,omitempty" jsonschema:"Filename required for inline content or a source URL"`
	ContentType  string  `json:"content_type,omitempty" jsonschema:"Optional MIME type matching the filename"`
	Content      *string `json:"content,omitempty" jsonschema:"Inline UTF-8 text content"`
	SourceURL    *string `json:"source_url,omitempty" jsonschema:"Direct public HTTPS URL"`
	SourceFileID *string `json:"source_file_id,omitempty" jsonschema:"A finished upload's file_upload_id"`
}

type notionMCPDownloadAttachmentInput struct {
	FileUploadID string `json:"file_upload_id" jsonschema:"The upload's file_upload_id"`
}

// notionMCPAttachmentOutput is the attachment as Notion's answer gives it
// (2026-11-21).
type notionMCPAttachmentOutput struct {
	FileUploadID      string `json:"file_upload_id"`
	Filename          string `json:"filename"`
	ContentType       string `json:"content_type"`
	ContentLength     int64  `json:"content_length"`
	Status            string `json:"status"`
	MarkdownSource    string `json:"markdown_source"`
	SuggestedMarkdown string `json:"suggested_markdown"`
	// FilenameNote says a name sent that didn't read, and the name the file
	// was kept under (mcp_file_upload_name.go).
	FilenameNote string `json:"filename_note,omitempty" jsonschema:"Present when a name sent wasn't readable text: the name the file was kept under instead"`
}

type notionMCPDownloadAttachmentOutput struct {
	FileUploadID string `json:"file_upload_id"`
	Filename     string `json:"filename"`
	ContentType  string `json:"content_type"`
	Content      string `json:"content"`
	// Charset is how the letters of a text not in UTF-8 were written
	// (filetext.ReadText).
	Charset string `json:"charset,omitempty" jsonschema:"Present when the file's letters weren't UTF-8: how they were written, read into content — utf-16le, utf-16be, euc-kr (Korean CP949), shift_jis (Japanese) or gb18030 (Chinese, GBK in it)"`
}

func registerMCPFileTools(server *mcp.Server, app core.App, readOnly *mcp.ToolAnnotations) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "notion-create-file-upload", Title: "Create a Leafen file upload URL",
		Description: "Create a URL for one multipart/form-data upload in the file field, of a file up to " + requestBodyAmount(fileTransferMaxFileBytes) +
			"; it needs no key or header (upload_request gives a curl line), and an upload begun before expires_at goes on as long as it takes. " +
			"Then attach its file_upload_id: in a files property by the property's name, as properties {\"Files\": [\"<file_upload_id>\"]} in notion-update-page or notion-create-pages, " +
			"or in a page's body as the upload's answer's suggested_markdown. " +
			"Attached to a page or row of another workspace this connection reaches, the file moves there. " +
			"A .md file's file_upload_id is a page's body too, one too long to write in a call: new_str_file_upload_id in notion-update-page, content_file_upload_id in notion-create-pages.",
	}, func(ctx context.Context, request *mcp.CallToolRequest, input notionMCPCreateFileUploadInput) (*mcp.CallToolResult, notionMCPCreateFileUploadOutput, error) {
		return createMCPFileUploadURL(ctx, request, app, input)
	})
	mcp.AddTool(server, &mcp.Tool{
		Name: "notion-create-attachment", Title: "Create a Leafen attachment",
		Description: "Create an attachment from exactly one inline UTF-8 value, direct public HTTPS URL, or finished upload. " +
			"To place it, pass its markdown_source to create-pages or update-page, or use its suggested_markdown. An HTML file goes in <embed source=\"file-upload://...\" />, which draws it in a sandbox; other files in <file source=\"file-upload://...\" />.",
	}, func(ctx context.Context, request *mcp.CallToolRequest, input notionMCPCreateAttachmentInput) (*mcp.CallToolResult, notionMCPAttachmentOutput, error) {
		return createMCPAttachment(ctx, request, app, input)
	})
	mcp.AddTool(server, &mcp.Tool{
		Name: "notion-download-attachment", Title: "Download a Leafen text attachment",
		Description: "Download at most 200 KiB of text from an uploaded file this connection may read, by the file_upload_id notion-create-file-upload or notion-create-attachment answered with: its letters in UTF-8, UTF-16, Korean CP949, Japanese Shift_JIS or Chinese GBK, read into content, charset naming any but UTF-8. " +
			"A file in a page — a notion-file-block:// address in notion-fetch's Markdown —, a picture and a PDF too, is read with notion-get-file-content, and downloaded with notion-get-file-download-urls.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input notionMCPDownloadAttachmentInput) (*mcp.CallToolResult, notionMCPDownloadAttachmentOutput, error) {
		return downloadMCPAttachment(ctx, app, input)
	})
}

func createMCPFileUploadURL(
	ctx context.Context,
	_ *mcp.CallToolRequest,
	app core.App,
	input notionMCPCreateFileUploadInput,
) (*mcp.CallToolResult, notionMCPCreateFileUploadOutput, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return nil, notionMCPCreateFileUploadOutput{}, err
	}
	workspace, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{AllowImplicit: true}, permissionWorkspaceWrite)
	if err != nil {
		return nil, notionMCPCreateFileUploadOutput{}, mcpGuestUploadRefusal(app, authority, err)
	}
	// A filename that doesn't read goes by a stand-in, said in the answer.
	filename, read := mcpSentFileName(input.Filename, input.ContentType)
	filename, contentType, err := normalizeMCPAttachmentMetadata(filename, input.ContentType)
	if err != nil {
		return nil, notionMCPCreateFileUploadOutput{}, mcpInvalid("filename has an extension and no folders, at most 900 characters, and content_type, if given, matches it")
	}
	// A name or type the organization's DLP policy refuses is told now, as
	// the app's upload is told before its bytes go, not once they are sent.
	if err := authorizeProductFileUploadMetadata(app, workspace, filename, contentType); err != nil {
		return nil, notionMCPCreateFileUploadOutput{}, mcpReasoned(err)
	}
	fileID := mcpFileMutationID(authority, "upload-capability")
	payload := mcpFileUploadCapabilityPayload{
		ConnectionID: authority.ConnectionID, CredentialHash: authority.CredentialHash,
		PrincipalID: authority.PrincipalID, WorkspaceID: workspace.Workspace.Id,
		FileID: fileID, RequestID: mcpFileRequestID(authority.ConnectionID, fileID),
		Filename: filename, ContentType: contentType, NameStandIn: !read,
	}
	token, expiresAt, err := sealMCPFileUploadCapability(app, payload)
	if err != nil {
		return nil, notionMCPCreateFileUploadOutput{}, failedBecause(errMCPToolFailed, err)
	}
	uploadURL, err := mcpFileUploadURL(authority.Resource, token)
	if err != nil {
		return nil, notionMCPCreateFileUploadOutput{}, failedBecause(errMCPToolFailed, err)
	}
	output := notionMCPCreateFileUploadOutput{
		UploadURL: uploadURL, UploadHeaders: map[string]string{}, FileUploadID: fileID,
		ExpiresAt: mcpTimestamp(expiresAt, authority.clock()), UploadRequest: mcpFileUploadRequestTo(uploadURL),
	}
	if !read {
		output.FilenameNote = mcpFileUploadNameNote(filename)
	}
	return nil, output, nil
}

func createMCPAttachment(
	ctx context.Context,
	_ *mcp.CallToolRequest,
	app core.App,
	input notionMCPCreateAttachmentInput,
) (*mcp.CallToolResult, notionMCPAttachmentOutput, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return nil, notionMCPAttachmentOutput{}, err
	}
	sources := 0
	for _, present := range []bool{input.Content != nil, input.SourceURL != nil, input.SourceFileID != nil} {
		if present {
			sources++
		}
	}
	if sources != 1 {
		return nil, notionMCPAttachmentOutput{}, mcpInvalid("an attachment comes from one source: content, source_url or source_file_id")
	}
	if input.SourceFileID != nil {
		if strings.TrimSpace(input.Filename) != "" || strings.TrimSpace(input.ContentType) != "" {
			return nil, notionMCPAttachmentOutput{}, mcpInvalid("an attachment from source_file_id keeps that file's name and type: leave filename and content_type out")
		}
		record, err := mcpReadableUploadOf(app, authority, *input.SourceFileID)
		if err != nil {
			return nil, notionMCPAttachmentOutput{}, err
		}
		return nil, notionMCPAttachmentRecord(record), nil
	}

	workspace, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{AllowImplicit: true}, permissionWorkspaceWrite)
	if err != nil {
		return nil, notionMCPAttachmentOutput{}, mcpGuestUploadRefusal(app, authority, err)
	}
	filename, read := mcpSentFileName(input.Filename, input.ContentType)
	filename, contentType, err := normalizeMCPAttachmentMetadata(filename, input.ContentType)
	if err != nil {
		return nil, notionMCPAttachmentOutput{}, mcpInvalid("filename has an extension and no folders, at most 900 characters, and content_type, if given, matches it")
	}
	var content []byte
	if input.Content != nil {
		content = []byte(*input.Content)
		if len(content) == 0 || len(content) > mcpAttachmentInlineMaximumBytes ||
			!utf8.Valid(content) || !mcpDownloadableTextType(filename, contentType) {
			return nil, notionMCPAttachmentOutput{}, mcpInvalid("content is text of at most %d bytes in a text file type (as .html, .md, .txt, .csv, .json, .yaml, .tsv, .ics); upload other files with notion-create-file-upload", mcpAttachmentInlineMaximumBytes)
		}
	} else {
		content, contentType, err = fetchMCPAttachmentURL(ctx, *input.SourceURL, filename, contentType)
		if err != nil {
			return nil, notionMCPAttachmentOutput{}, mcpFileToolError(err)
		}
	}
	fileID := mcpFileMutationID(authority, "attachment")
	record, err := storeMCPAttachment(app, authority, workspace.Workspace.Id, fileID, filename, contentType, content)
	if err != nil {
		return nil, notionMCPAttachmentOutput{}, mcpFileToolError(err)
	}
	answer := notionMCPAttachmentRecord(record)
	if !read {
		answer.FilenameNote = mcpAttachmentNameNote(answer.Filename)
	}
	return nil, answer, nil
}

func downloadMCPAttachment(
	ctx context.Context,
	app core.App,
	input notionMCPDownloadAttachmentInput,
) (*mcp.CallToolResult, notionMCPDownloadAttachmentOutput, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return nil, notionMCPDownloadAttachmentOutput{}, err
	}
	record, err := mcpReadableUploadOf(app, authority, input.FileUploadID)
	if err != nil {
		return nil, notionMCPDownloadAttachmentOutput{}, err
	}
	filename, contentType := record.GetString("original_name"), record.GetString("content_type")
	if int64(record.GetFloat("size")) > mcpAttachmentInlineMaximumBytes ||
		!mcpDownloadableTextType(filename, contentType) {
		return nil, notionMCPDownloadAttachmentOutput{}, mcpInvalid("only text files of at most %d bytes come back inline; notion-get-file-download-urls gives a link that downloads any other (file-upload://%s in references)", mcpAttachmentInlineMaximumBytes, record.Id)
	}
	read, err := authorizeProductFileRead(app, authority.PrincipalID, record.Id)
	if err != nil {
		return nil, notionMCPDownloadAttachmentOutput{}, mcpFileToolError(err)
	}
	defer read.Filesystem.Close()
	// The file is what it works on, where it is (mcp_answer_workspaces.go):
	// a call workspace_id held to another workspace reads none of it, as
	// it reads nothing else there (mcp_tool_scope_held.go).
	if workspaceID := read.Record.GetString("workspace"); !authority.reaches(workspaceID) {
		authority.used.miss(workspaceID)
		return nil, notionMCPDownloadAttachmentOutput{}, mcpDenied("file_upload %s is in another workspace than this call's", record.Id)
	}
	reader, err := read.Filesystem.GetReader(record.BaseFilesPath() + "/" + record.GetString("blob"))
	if err != nil {
		return nil, notionMCPDownloadAttachmentOutput{}, failedBecause(errMCPToolFailed, err)
	}
	defer reader.Close()
	content, err := io.ReadAll(io.LimitReader(reader, mcpAttachmentInlineMaximumBytes+1))
	if err != nil || len(content) > mcpAttachmentInlineMaximumBytes {
		return nil, notionMCPDownloadAttachmentOutput{}, failedBecause(errMCPToolFailed, err)
	}
	// Its letters read as the person's screens read the same file; one whose
	// bytes don't tell how is left to its link rather than guessed.
	text, letters, told := filetext.ReadText(content)
	if !told {
		return nil, notionMCPDownloadAttachmentOutput{}, mcpInvalid("file_upload %s isn't text in UTF-8, UTF-16, Korean CP949, Japanese Shift_JIS or Chinese GBK, so it doesn't come back inline; notion-get-file-download-urls gives a link that downloads its bytes as they are (file-upload://%s in references)", record.Id, record.Id)
	}
	if letters == "utf-8" {
		letters = ""
	}
	return nil, notionMCPDownloadAttachmentOutput{
		FileUploadID: record.Id, Filename: filename, ContentType: contentType, Content: text, Charset: letters,
	}, nil
}

func storeMCPAttachment(
	app core.App,
	authority mcpAuthority,
	workspaceID, fileID, filename, contentType string,
	content []byte,
) (*core.Record, error) {
	file, err := filesystem.NewFileFromBytes(content, filename)
	if err != nil {
		return nil, err
	}
	digest, err := fileDigest(file.Reader)
	if err != nil {
		return nil, err
	}
	input := fileUploadPrepareInput{
		RequestID: mcpFileRequestID(authority.ConnectionID, fileID), WorkspaceID: workspaceID,
		Name: filename, Size: int64(len(content)), ContentType: contentType,
	}
	if err := normalizeProductFileUploadInput(&input); err != nil {
		return nil, err
	}
	release := acquireProductFileOperationLock(
		productFileOperationScopedNamespace(productFileOperationUploadRequest, authority.PrincipalID),
		input.RequestID,
	)
	defer release()
	upload, _, err := admitDirectProductFileUploadWithID(app, authority.PrincipalID, input, digest, fileID)
	if err != nil {
		return nil, err
	}
	uploadRelease := acquireProductFileOperationLock(productFileOperationResumable, upload.UploadID)
	defer uploadRelease()
	if upload.Status == fileUploadStatusCompleted {
		return completedDirectProductFileUpload(app, upload)
	}
	return publishDirectProductFileUpload(app, upload, file, digest)
}

// mcpMarkdownReader is a connection reading page Markdown, written as the
// public API's "v2" writes it, as Notion's MCP fetch now writes a page
// (seen 2026-11-11: the same text, byte for byte, as its API's "v2"): a
// stored file is named by its stable address, as Notion's MCP names one
// (notion_page_markdown_file_blocks.go), whose download addresses the file
// tools give under the server it connected to; a person mention names its
// person by the public ID notion-get-users gives, with their email and name,
// as Notion's MCP names one — the email to the workspace's owner and members,
// a guest's agent reading their own alone, as the guest's screen shows
// (notion_markdown_person_mentions.go emailsOf). A token narrowed to chosen pages
// can't open a page outside them, nor a connection one of a workspace it
// wasn't given, so a mention, link, sub-page, synced block or database of one
// names nothing it may not read (mcp_reader_mentions.go).
func mcpMarkdownReader(authority mcpAuthority) notionMarkdownReader {
	reader := principalMarkdownReader(authority.PrincipalID)
	reader.Version2, reader.PeopleEmails, reader.StableFiles, reader.NamesUntitled = true, true, true, true
	reader.Origin, _ = mcpServerURL(authority.Resource, "")
	readable := reader.Readable
	reader.Readable = func(app core.App, pageID string) (bool, error) {
		open, err := readable(app, pageID)
		if !open || err != nil {
			return false, err
		}
		reached, err := mcpAuthorityKeepReached(app, authority, map[string]bool{pageID: true})
		return reached[pageID], err
	}
	return reader
}

// mcpMarkdownUploads finds the file Markdown places with file-upload://<ID>
// in the page's workspace, by the one rule for files named by ID
// (mcp_file_attach.go); the write brought one from another workspace before
// it started (mcpBringMarkdownUploads).
func mcpMarkdownUploads(authority mcpAuthority) func(core.App, string, string) (string, error) {
	return func(app core.App, workspaceID, uploadID string) (string, error) {
		record, err := mcpAttachableFile(app, authority, uploadID, workspaceID)
		if errors.As(err, &mcpUploadsToBring{}) {
			return "", mcpInvalid("file_upload %s is in another workspace than the page, and a write of a synced block's original can't move it there: place it on the original's page itself", uploadID)
		}
		if err != nil {
			return "", err
		}
		return record.Id, nil
	}
}

func notionMCPAttachmentRecord(record *core.Record) notionMCPAttachmentOutput {
	source := notionMarkdownUploadReference + record.Id
	contentType := record.GetString("content_type")
	return notionMCPAttachmentOutput{
		FileUploadID: record.Id,
		Filename:     record.GetString("original_name"), ContentType: contentType,
		ContentLength: int64(record.GetFloat("size")), Status: "uploaded",
		MarkdownSource: source, SuggestedMarkdown: "<" + mcpAttachmentTag(contentType) + ` source="` + source + `" />`,
	}
}

// mcpAttachmentTag is the tag that places a file by what it holds, as
// Notion's suggested Markdown names it (seen 2026-11-04): an HTML file in an
// embed, which draws it.
func mcpAttachmentTag(contentType string) string {
	mediaType, _, _ := strings.Cut(strings.ToLower(contentType), ";")
	switch mediaType = strings.TrimSpace(mediaType); {
	case mediaType == sandboxedHTMLContentType:
		return "embed"
	case mediaType == "application/pdf":
		return "pdf"
	case strings.HasPrefix(mediaType, "image/"):
		return "image"
	case strings.HasPrefix(mediaType, "video/"):
		return "video"
	case strings.HasPrefix(mediaType, "audio/"):
		return "audio"
	}
	return "file"
}

var mcpAttachmentTextTypes = map[string]string{
	".csv": "text/csv", ".htm": "text/html", ".html": "text/html", ".ics": "text/calendar", ".json": "application/json",
	".markdown": "text/markdown", ".md": "text/markdown", ".tsv": "text/tab-separated-values", ".txt": "text/plain",
	".yaml": "application/yaml", ".yml": "application/yaml",
}

func normalizeMCPAttachmentMetadata(filename, contentType string) (string, string, error) {
	filename = strings.TrimSpace(filename)
	if filename == "" || len([]rune(filename)) > 900 || filepath.Base(filename) != filename ||
		filepath.Ext(filename) == "" {
		return "", "", mcpInvalid("filename has an extension and no folders, at most 900 characters")
	}
	extension := strings.ToLower(filepath.Ext(filename))
	// The system's own table may not know these (2026-11-04: .md on a Mac).
	inferred, known := mcpAttachmentTextTypes[extension]
	if !known {
		inferred = mime.TypeByExtension(extension)
	}
	if base, _, err := mime.ParseMediaType(inferred); err == nil {
		inferred = base
	}
	explicit := strings.TrimSpace(contentType)
	if explicit != "" {
		normalized, err := normalizeStoredFileContentType(explicit)
		if err != nil {
			return "", "", err
		}
		if inferred != "" {
			inferredNormalized, err := normalizeStoredFileContentType(inferred)
			if err == nil && normalized != inferredNormalized {
				return "", "", mcpInvalid("content_type doesn't match the filename's extension: leave it out, or make them agree")
			}
		}
		contentType = normalized
	} else if inferred != "" {
		contentType = inferred
	} else {
		contentType = defaultFileContentType
	}
	contentType, err := admitStoredFileType(filename, contentType)
	if err != nil {
		return "", "", err
	}
	return filename, contentType, nil
}

func mcpDownloadableTextType(filename, contentType string) bool {
	extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(filename)), ".")
	allowed := map[string]struct{}{
		"csv": {}, "htm": {}, "html": {}, "ics": {}, "json": {}, "md": {}, "markdown": {}, "txt": {},
		"tsv": {}, "yaml": {}, "yml": {},
	}
	if _, ok := allowed[extension]; !ok {
		return false
	}
	normalized, err := normalizeStoredFileContentType(contentType)
	return err == nil && (strings.HasPrefix(normalized, "text/") ||
		normalized == "application/json" || normalized == "application/yaml" ||
		normalized == "application/x-yaml")
}

func mcpFileMutationID(authority mcpAuthority, purpose string) string {
	seed := mcpCallSeed()
	digest := sha256.Sum256([]byte("leafen:mcp-file-id:v1\x00" + authority.ConnectionID + "\x00" + purpose + "\x00" + seed))
	return hex.EncodeToString(digest[:])[:15]
}

func mcpFileRequestID(connectionID, fileID string) string {
	digest := sha256.Sum256([]byte("leafen:mcp-file-request:v1\x00" + connectionID + "\x00" + fileID))
	return "mcp-file-request-" + hex.EncodeToString(digest[:])
}

func mcpFileToolError(err error) error {
	if err == nil {
		return nil
	}
	if isPermissionDenied(err) {
		return mcpDenied("this account can't add files there")
	}
	if errors.Is(err, errMCPAttachmentInvalid) || errors.Is(err, errFileUploadInvalid) ||
		errors.Is(err, errFileUploadRequestIDReused) || storedFileTypeAdmissionCode(err) != "" {
		// A source_url refused says why — not a public address, not
		// reached, not answering with the file (mcp_attachment_fetch.go):
		// told only of the type, size or ID, an agent couldn't tell an
		// address it should change from the file.
		if reason := refusalReason(err); reason != "" && errors.Is(err, errMCPAttachmentInvalid) {
			return mcpInvalid("the file wasn't taken: %s", reason)
		}
		return mcpInvalid("the file wasn't taken: its type is one the workspace refuses, it is too large, or this request's ID was used for another")
	}
	return mcpReasoned(err)
}
