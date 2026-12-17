package drive

import (
	"errors"
	"io"
	"net/http"
	"time"
)

// A file goes up or comes down in one request for as long as it takes: an
// hour's upload by Finder, a drive's export made as it is sent. The server's
// own limits are five minutes from a request's start to read it and to
// answer it, whatever it carries. While bytes flow, the drive puts those
// limits off; one that stops, its sender or its reader gone without a word,
// still ends, stalledMost after its last byte.
const (
	stalledMost = 5 * time.Minute
	// putOffEvery is how often the limits are put off while bytes flow.
	putOffEvery = 15 * time.Second
)

// flowing answers a request with its limits counted from its last byte.
func flowing(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		control := http.NewResponseController(response)
		if request.Body == nil || request.Body == http.NoBody {
			// Nothing to read, and at the read limit the server would take
			// the reader for gone.
			_ = control.SetReadDeadline(time.Time{})
		} else {
			carried := *request
			carried.Body = &flowingBody{ReadCloser: request.Body, control: control}
			request = &carried
		}
		next.ServeHTTP(&flowingResponse{ResponseWriter: response, control: control}, request)
	})
}

type flowingBody struct {
	io.ReadCloser
	control *http.ResponseController
	putOff  time.Time
}

func (body *flowingBody) Read(buffer []byte) (int, error) {
	if now := time.Now(); now.Sub(body.putOff) >= putOffEvery {
		body.putOff = now
		_ = body.control.SetReadDeadline(now.Add(stalledMost))
	}
	n, err := body.ReadCloser.Read(buffer)
	if errors.Is(err, io.EOF) {
		// Read whole: what is made of it takes its time.
		_ = body.control.SetReadDeadline(time.Time{})
	}
	return n, err
}

type flowingResponse struct {
	http.ResponseWriter
	control *http.ResponseController
	putOff  time.Time
}

func (response *flowingResponse) Write(data []byte) (int, error) {
	if now := time.Now(); now.Sub(response.putOff) >= putOffEvery {
		response.putOff = now
		_ = response.control.SetWriteDeadline(now.Add(stalledMost))
	}
	return response.ResponseWriter.Write(data)
}

func (response *flowingResponse) Unwrap() http.ResponseWriter { return response.ResponseWriter }
