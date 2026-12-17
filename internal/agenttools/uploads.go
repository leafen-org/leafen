package agenttools

import (
	"context"
	"errors"
)

// Upload is a file the agent sent up beside a call rather than in it: more
// than an agent can write into a call's arguments, such as an app's package
// or a picture. The agent sends its bytes to an upload address the server
// gives (notion-create-file-upload, a curl line), and a tool's argument names
// it by that answer's file_upload_id; the bytes never pass through the agent's
// words, and the address needs no key.
type Upload struct {
	// Name and Type are the file's name and content type as it was sent.
	Name, Type string
	// Content is the file, whole: at most what an upload address takes.
	Content []byte
}

type uploadsKey struct{}

// WithUploads is the context a tool's Request, Check and Opens get: the
// server's, which reads an upload the call's connection may read, as the
// connection's person — a file_upload_id alone or as file-upload://<ID>.
func WithUploads(ctx context.Context, read func(reference string) (Upload, error)) context.Context {
	return context.WithValue(ctx, uploadsKey{}, read)
}

// UploadIn is the upload a call's argument names. An error is told the agent
// as the tool's refusal: no such file, or not one its connection may read.
func UploadIn(ctx context.Context, reference string) (Upload, error) {
	read, _ := ctx.Value(uploadsKey{}).(func(string) (Upload, error))
	if read == nil {
		return Upload{}, errors.New("this server takes no uploaded file here")
	}
	return read(reference)
}
