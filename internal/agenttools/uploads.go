package agenttools

import (
	"context"
	"errors"
	"io"
	"net/http"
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
	// Size is how many bytes the file is.
	Size int64
	// Open opens the file where the server keeps it, to be read from its
	// start and closed by whoever opened it.
	Open func() (io.ReadCloser, error)
}

// Request is a request to one of a service's own routes with the file as
// its body: read from where the server keeps it as the route reads its
// body, so a tool takes as large a file as its route does, whatever that is,
// and says no limit of its own. The file is opened by the first read, as a
// call may end before its route: its person asked, or saying no.
func (upload Upload) Request(ctx context.Context, method, route string) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, method, route, &uploadBody{open: upload.Open})
	if err != nil {
		return nil, err
	}
	request.ContentLength = upload.Size
	return request, nil
}

// uploadBody is an upload's file, opened as it is first read.
type uploadBody struct {
	open   func() (io.ReadCloser, error)
	opened io.ReadCloser
}

func (body *uploadBody) Read(data []byte) (int, error) {
	if body.opened == nil {
		opened, err := body.open()
		if err != nil {
			return 0, err
		}
		body.opened = opened
	}
	return body.opened.Read(data)
}

func (body *uploadBody) Close() error {
	if body.opened == nil {
		return nil
	}
	return body.opened.Close()
}

type uploadsKey struct{}

// WithUploads is the context a tool's Request, Check and Opens get: the
// server's, which reads an upload the call's connection may read, as the
// connection's person — a file_upload_id alone or as file-upload://<ID>.
// What it refuses is told the agent in its own words, as the tool's refusal.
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
