package app

import (
	"bytes"
	"context"
	"io"
	"mime"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"leafen.org/leafen/internal/filetext"
)

// notion-get-file-content gives an agent what a file on a page holds, so a
// picture or a PDF in one is read without a link an agent may have no way to
// open: text as text, a picture as a picture, any other file as its bytes. It
// is read each time as the connection may read the block that holds it, under
// the same rules a download goes by (readMCPReferencedFile,
// authorizeProductFileRead).

// mcpFileContentMaximumBytes is the largest file it answers with.
const mcpFileContentMaximumBytes = 5 << 20

type notionMCPGetFileContentInput struct {
	File string `json:"file" jsonschema:"One file: its notion-file-block:// address exactly as notion-fetch wrote it, or an address notion-get-file-download-urls gave"`
}

func registerMCPFileContentTool(server *mcp.Server, app core.App, readOnly *mcp.ToolAnnotations) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "notion-get-file-content", Title: "Read a Leafen page file",
		Description: "Read a file on a page: text comes as text, a picture as an image, any other file, such as a PDF, as base64 bytes. Up to 5 MiB; give the person notion-get-file-download-urls' link to a larger one.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input notionMCPGetFileContentInput) (*mcp.CallToolResult, any, error) {
		result, err := getMCPFileContent(ctx, app, input)
		return result, nil, err
	})
}

func getMCPFileContent(ctx context.Context, app core.App, input notionMCPGetFileContentInput) (*mcp.CallToolResult, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	reference := strings.TrimSpace(input.File)
	read, _, reason := readMCPReferencedFile(app, authority, reference)
	switch {
	case reason == mcpNotFileAddress:
		return nil, mcpInvalid("invalid_file: file is a notion-file-block:// address as notion-fetch wrote it, or one notion-get-file-download-urls gave")
	case reason != "":
		return nil, mcpInvalid("file_not_found: %s", reason)
	}
	defer read.Filesystem.Close()
	if size := int64(read.Record.GetFloat("size")); size > mcpFileContentMaximumBytes {
		return nil, mcpInvalid("file_too_large: the file holds %d bytes and at most %d come back; give the person the link notion-get-file-download-urls gives, or download it by the address notion-fetch gives with include_file_urls", size, mcpFileContentMaximumBytes)
	}
	reader, err := read.Filesystem.GetReader(read.Record.BaseFilesPath() + "/" + read.Record.GetString("blob"))
	if err != nil {
		return nil, failedBecause(errMCPToolFailed, err)
	}
	defer reader.Close()
	content, err := io.ReadAll(io.LimitReader(reader, mcpFileContentMaximumBytes+1))
	if err != nil || len(content) > mcpFileContentMaximumBytes {
		return nil, failedBecause(errMCPToolFailed, err)
	}
	return &mcp.CallToolResult{Content: []mcp.Content{mcpFileContentBlock(reference, read.Record.GetString("original_name"), read.Record.GetString("content_type"), content)}}, nil
}

// mcpFileContentBlock is a file as an answer carries it: a picture as an
// image; text, its letters told by its bytes as the person's screens tell
// them, a drawing (SVG) and a file of no known type that reads as text too,
// as text; any other as its bytes.
func mcpFileContentBlock(reference, name, contentType string, content []byte) mcp.Content {
	kind, _, err := mime.ParseMediaType(contentType)
	if err != nil || kind == "" {
		kind = "application/octet-stream"
	}
	if strings.HasPrefix(kind, "image/") && kind != "image/svg+xml" {
		return &mcp.ImageContent{Data: content, MIMEType: kind}
	}
	resource := &mcp.ResourceContents{URI: reference, MIMEType: kind, Blob: append([]byte{}, content...)}
	text, letters, told := filetext.ReadText(content)
	reads := mcpDownloadableTextType(name, contentType) ||
		letters == "utf-8" && kind != "application/pdf" && !bytes.ContainsRune(content, 0)
	if told && reads && text != "" {
		resource.Text, resource.Blob = text, nil
	}
	return &mcp.EmbeddedResource{Resource: resource}
}
