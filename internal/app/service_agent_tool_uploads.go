package app

import (
	"context"
	"io"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/agenttools"
)

// A service's tool takes a file the agent sent up beside the call
// (agenttools.Upload) by its file_upload_id, read by the rule an attachment
// is (mcpReadableUpload): an upload the connection may read, as its person;
// an app's package went up this way, its bytes never in the agent's words
// (2026-12-14: an install that took a package only in base64 took no real
// one, its worker alone some megabytes).

// withServiceToolUploads gives a service tool's makers the connection's uploads.
func withServiceToolUploads(ctx context.Context, app core.App, authority mcpAuthority) context.Context {
	return agenttools.WithUploads(ctx, func(reference string) (agenttools.Upload, error) {
		record, err := mcpReadableUploadOf(app, authority, reference)
		if err != nil {
			return agenttools.Upload{}, err
		}
		read, err := authorizeProductFileRead(app, authority.PrincipalID, record.Id)
		if err != nil {
			return agenttools.Upload{}, mcpFileToolError(err)
		}
		defer read.Filesystem.Close()
		reader, err := read.Filesystem.GetReader(record.BaseFilesPath() + "/" + record.GetString("blob"))
		if err != nil {
			return agenttools.Upload{}, failedBecause(errMCPToolFailed, err)
		}
		defer reader.Close()
		content, err := io.ReadAll(io.LimitReader(reader, mcpFileUploadMaximumBytes+1))
		if err != nil || int64(len(content)) > mcpFileUploadMaximumBytes {
			return agenttools.Upload{}, failedBecause(errMCPToolFailed, err)
		}
		return agenttools.Upload{Name: record.GetString("original_name"), Type: record.GetString("content_type"), Content: content}, nil
	})
}
