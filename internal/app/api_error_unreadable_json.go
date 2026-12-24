package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

// A body sent as JSON that doesn't read as a JSON object or list is refused
// in one form on every API route (invalid_json, "Error parsing JSON body.",
// with no token, a string body and trailing text alike): 400
// LEAFEN_INVALID_JSON with those words and
// no fields, where each route answered its own words, such as "Check the
// sign-in details.", naming nothing (2026-11-16, an agent calling every
// operation). A body up to apiErrorBodyBytes is read before the route, so
// its sign-in and lookups don't answer first; a longer
// one the route read is told so when the route refuses it with a 400
// (writeAPIErrorWithReference).

const errorCodeInvalidJSON = "LEAFEN_INVALID_JSON"

// refuseAPIUnreadableJSON refuses, before its route, a request whose JSON
// body up to apiErrorBodyBytes doesn't read; the route reads it again as
// sent. read is whether the whole body was read here.
func refuseAPIUnreadableJSON(event *core.RequestEvent) (read, refused bool, _ error) {
	request := event.Request
	rereader, rereads := request.Body.(router.Rereader)
	if !apiBodySentAsJSON(request) || !rereads || request.ContentLength <= 0 || request.ContentLength > apiErrorBodyBytes {
		return false, false, nil
	}
	raw, err := io.ReadAll(request.Body)
	rereader.Reread()
	if err != nil || apiJSONBodyReads(raw) {
		return err == nil, false, nil
	}
	return true, true, apiError(event, http.StatusBadRequest, errorCodeInvalidJSON, notionInvalidJSONMessage)
}

// apiBodyUnreadableJSON says whether a request's body sent as JSON, as its
// route read it, doesn't read: whole, read again once the route read it to
// its end, or else already broken in what was kept of it (api_error_form.go
// keeps up to apiErrorBodyBytes).
func apiBodyUnreadableJSON(event *core.RequestEvent) bool {
	if event == nil || event.Request == nil {
		return false
	}
	request := event.Request
	if !strings.HasPrefix(request.URL.Path, apiRoot+"/") || !apiBodySentAsJSON(request) {
		return false
	}
	kept, keeps := event.Get(apiBodyKeptKey).(*apiBodyKept)
	switch {
	case !keeps || len(kept.read) == 0:
		return false
	case kept.ended && len(kept.read) <= apiErrorBodyBytes:
		return !apiJSONBodyReads(kept.read)
	case kept.ended && !kept.once:
		// Read to its end, the body starts over as it was sent. A route that
		// then read only part of it — up to its own limit, as an app's store
		// does at 64 KB — left it there: read to its end and read again
		// (a body limit's reader holds its end until it is told to), it is
		// whole, as it was sent (2026-12-09: a store command of valid JSON
		// just over 64 KB was told its body was broken, judged by the part
		// the route hadn't read).
		raw, err := io.ReadAll(request.Body)
		if rereader, rereads := request.Body.(router.Rereader); err == nil && rereads && int64(len(raw)) != request.ContentLength {
			rereader.Reread()
			raw, err = io.ReadAll(request.Body)
		}
		return err == nil && !apiJSONBodyReads(raw)
	}
	if trimmed := bytes.TrimSpace(kept.read); len(trimmed) == 0 || trimmed[0] != '{' && trimmed[0] != '[' {
		return len(trimmed) > 0
	}
	decoder := json.NewDecoder(bytes.NewReader(kept.read))
	for {
		if _, err := decoder.Token(); err != nil {
			var syntax *json.SyntaxError
			return errors.As(err, &syntax)
		}
	}
}

// apiBodySentAsJSON is a request with a body whose type is JSON in UTF-8.
func apiBodySentAsJSON(request *http.Request) bool {
	if request.Body == nil || request.Body == http.NoBody {
		return false
	}
	mediaType, params, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	charset := strings.ToLower(params["charset"])
	return err == nil && mediaType == "application/json" && (charset == "" || charset == "utf-8")
}

// apiJSONBodyReads says whether a body reads as a JSON object or list, or
// is empty.
func apiJSONBodyReads(raw []byte) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) == 0 || (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid(trimmed)
}
