package app

import (
	"context"
	"errors"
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

// withServiceToolUploads gives a service tool's makers the connection's
// uploads: who may read one is decided here, and its bytes are read from the
// large-file folder as the tool's request is (agenttools.Upload.Request),
// never whole in memory, so what a tool takes is what its route does.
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
		_ = read.Filesystem.Close()
		return agenttools.Upload{
			Name: record.GetString("original_name"), Type: record.GetString("content_type"), Size: int64(record.GetFloat("size")),
			Open: func() (io.ReadCloser, error) {
				fsys, err := app.NewFilesystem()
				if err != nil {
					return nil, err
				}
				reader, err := fsys.GetReader(record.BaseFilesPath() + "/" + record.GetString("blob"))
				if err != nil {
					return nil, errors.Join(err, fsys.Close())
				}
				return storedFileReader{Reader: reader, fsys: fsys}, nil
			},
		}, nil
	})
}
