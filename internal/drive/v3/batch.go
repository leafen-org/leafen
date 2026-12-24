package v3

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"

	"leafen.org/leafen/internal/account"
)

// The Drive API's batch: up to a hundred calls of the API in one request, each
// a part of a multipart/mixed body holding a whole HTTP request, and an answer
// of as many parts, each the response to the part whose Content-ID it names.
// Each call goes back through the server as if it came alone, by the sign-in
// the batch came with, one after another, so what a key may do, what this
// server takes now and what its sender may still ask are judged of each;
// content doesn't go up or come down in one.

// BatchPath is where a batch of the API's calls goes, as the Drive API's
// clients name it; BatchAlias is the same under the drive's own path.
const (
	BatchPath  = "/batch/drive/v3"
	BatchAlias = "/drive/batch/v3"
)

const batchMost = 100

// UseWithin hands the API the way the server answers a call inside a
// request. Without it no batch is taken.
func (api *API) UseWithin(within func(whole, call *http.Request, answer http.ResponseWriter)) {
	api.within = within
}

func (api *API) batch(response http.ResponseWriter, request *http.Request) {
	// Many calls at once are a person's to send, though some alone answer anyone (openRoutes).
	if _, signedIn := account.FromRequest(request); !signedIn {
		writeUnsigned(response)
		return
	}
	if api.within == nil {
		writeError(response, http.StatusServiceUnavailable, "backendError", "This server takes no batch requests.")
		return
	}
	kind, params, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || kind != "multipart/mixed" || params["boundary"] == "" {
		writeError(response, http.StatusBadRequest, "badRequest", "Failed to parse batch request, error: missing boundary in multipart/mixed content.")
		return
	}
	type call struct {
		id      string
		request *http.Request
		refused error
	}
	var calls []call
	parts := multipart.NewReader(request.Body, params["boundary"])
	for {
		part, err := parts.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeError(response, http.StatusBadRequest, "badRequest", "Failed to parse batch request, error: the body isn't multipart/mixed content.")
			return
		}
		if len(calls) == batchMost {
			writeError(response, http.StatusBadRequest, "batchSizeTooLarge", fmt.Sprintf("The batch request holds more than %d calls.", batchMost))
			return
		}
		one := call{id: part.Header.Get("Content-ID")}
		one.request, one.refused = batched(request, part)
		calls = append(calls, one)
	}
	if len(calls) == 0 {
		writeError(response, http.StatusBadRequest, "badRequest", "The batch request holds no calls.")
		return
	}
	var out bytes.Buffer
	answers := multipart.NewWriter(&out)
	for _, one := range calls {
		answer := &batchAnswer{header: http.Header{}}
		if one.refused != nil {
			writeFailure(answer, one.refused)
		} else {
			api.within(request, one.request, answer)
		}
		header := textproto.MIMEHeader{"Content-Type": {"application/http"}}
		if one.id != "" {
			header.Set("Content-ID", "<response-"+strings.TrimPrefix(one.id, "<"))
			if !strings.HasPrefix(one.id, "<") {
				header.Set("Content-ID", "response-"+one.id)
			}
		}
		part, err := answers.CreatePart(header)
		if err == nil {
			err = answer.write(part)
		}
		if err != nil {
			writeBackendError(response, err)
			return
		}
	}
	if err := answers.Close(); err != nil {
		writeBackendError(response, err)
		return
	}
	response.Header().Set("Content-Type", "multipart/mixed; boundary="+answers.Boundary())
	_, _ = response.Write(out.Bytes())
}

// batched is a batch's part as the request it holds, made by who sent the
// batch; or why it isn't made.
func batched(whole *http.Request, part *multipart.Part) (*http.Request, error) {
	refuse := func(message string) (*http.Request, error) {
		return nil, &apiError{status: http.StatusBadRequest, reason: "badRequest", message: message}
	}
	if kind, _, err := mime.ParseMediaType(part.Header.Get("Content-Type")); err != nil || kind != "application/http" {
		return refuse("A part of a batch is of type application/http.")
	}
	text, err := io.ReadAll(io.LimitReader(part, bodyMost+1))
	if err != nil || len(text) > bodyMost {
		return refuse("The part is larger than a call may be.")
	}
	// A client names the call by its path and leaves out the rest of the
	// first line, the length of the body, or both.
	head, body, _ := bytes.Cut(bytes.TrimLeft(text, "\r\n"), []byte("\r\n\r\n"))
	if !bytes.Contains(text, []byte("\r\n\r\n")) {
		head, body, _ = bytes.Cut(bytes.TrimLeft(text, "\r\n"), []byte("\n\n"))
	}
	first, rest, _ := strings.Cut(strings.ReplaceAll(string(head), "\r\n", "\n"), "\n")
	words := strings.Fields(first)
	if len(words) < 2 || len(words) > 3 {
		return refuse("The part holds no HTTP request.")
	}
	headers, err := textproto.NewReader(bufio.NewReader(strings.NewReader(rest + "\n\n"))).ReadMIMEHeader()
	if err != nil {
		return refuse("The part's headers can't be read.")
	}
	one, err := http.NewRequestWithContext(whole.Context(), words[0], words[1], bytes.NewReader(body))
	if err != nil || one.URL.Opaque != "" {
		return refuse("The part names no address.")
	}
	one.URL.Scheme, one.URL.Host = "", ""
	query := one.URL.Query()
	switch {
	case !strings.HasPrefix(one.URL.Path, Root):
		return refuse("A batch holds calls of one API: " + one.URL.Path + " is another's.")
	case query.Get("alt") == "media" || strings.HasSuffix(one.URL.Path, "/export"):
		return refuse("Media download isn't supported in a batch.")
	}
	// Who it is was decided for the batch; a call may say it again, not be another's.
	if own := headers.Get("Authorization"); own != "" && own != whole.Header.Get("Authorization") {
		return refuse("Every call of a batch is made with the key the batch came with.")
	}
	one.Header = http.Header(headers)
	return one, nil
}

// batchAnswer keeps the answer to one call of a batch.
type batchAnswer struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (answer *batchAnswer) Header() http.Header { return answer.header }

func (answer *batchAnswer) WriteHeader(status int) {
	if answer.status == 0 {
		answer.status = status
	}
}

func (answer *batchAnswer) Write(content []byte) (int, error) {
	answer.WriteHeader(http.StatusOK)
	return answer.body.Write(content)
}

func (answer *batchAnswer) write(out io.Writer) error {
	answer.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprintf(out, "HTTP/1.1 %d %s\r\n", answer.status, http.StatusText(answer.status)); err != nil {
		return err
	}
	// What the server says of a connection isn't a part's.
	for name := range answer.header {
		if strings.HasPrefix(name, "Access-Control-") || name == "Connection" || name == "Transfer-Encoding" || name == "Vary" {
			answer.header.Del(name)
		}
	}
	answer.header.Set("Content-Length", fmt.Sprint(answer.body.Len()))
	if err := answer.header.Write(out); err != nil {
		return err
	}
	if _, err := io.WriteString(out, "\r\n"); err != nil {
		return err
	}
	_, err := out.Write(answer.body.Bytes())
	return err
}
