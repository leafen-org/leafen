package v1

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"leafen.org/leafen/internal/directory"
	"leafen.org/leafen/internal/nothingdone"
)

// writeError answers an error as Google's APIs shape one, the drive's
// refusal (leafen-drive/contracts/drive-errors-wire.json).
func writeError(response http.ResponseWriter, status int, reason, message string) {
	writeJSON(response, status, errorResponseWire{Error: errorBodyWire{Code: status, Message: message,
		Errors: []errorItemWire{{Domain: "global", Reason: reason, Message: message}}}})
}

// writeBackendError answers what the directory couldn't do now: a change its
// file, or the service's, was held for says that nothing was done and when to
// ask again (nothingdone).
func writeBackendError(response http.ResponseWriter, err error) {
	writeError(response, nothingdone.Status(response.Header(), err), "backendError", "Backend Error")
}

func writeInvalid(response http.ResponseWriter, message string) {
	writeError(response, http.StatusBadRequest, "invalid", message)
}

// writeRefusal answers what the directory refused, or couldn't do, as
// Google's API says it.
func writeRefusal(response http.ResponseWriter, err error) {
	var held directory.Held
	var invalid directory.Invalid
	switch {
	case errors.Is(err, directory.ErrNoUnit):
		writeError(response, http.StatusNotFound, "notFound", "Org unit not found")
	case errors.Is(err, directory.ErrUnitName):
		writeInvalid(response, "An org unit needs a name, without a slash.")
	case errors.Is(err, directory.ErrParent):
		writeInvalid(response, "Invalid Parent Orgunit Id")
	case errors.Is(err, directory.ErrNameTaken):
		writeError(response, http.StatusBadRequest, "duplicate", "Invalid Ou Id: an org unit of that name is already there")
	case errors.Is(err, directory.ErrNoAudience):
		writeError(response, http.StatusNotFound, "notFound", "Target audience not found")
	case errors.Is(err, directory.ErrAudienceName):
		writeInvalid(response, "A target audience needs a name no other has, up to 40 characters.")
	case errors.Is(err, directory.ErrNoCustomDirectory):
		writeError(response, http.StatusNotFound, "notFound", "Custom directory not found")
	case errors.Is(err, directory.ErrCustomDirectoryName):
		writeInvalid(response, "A custom directory needs a name no other has.")
	case errors.Is(err, directory.ErrCustomDirectories):
		writeInvalid(response, "An organization keeps up to 100 custom directories.")
	case errors.Is(err, directory.ErrNoSuchGroup):
		writeInvalid(response, "Name each group the setting is set on once, and no other.")
	case errors.Is(err, directory.ErrSignedIn):
		writeError(response, http.StatusForbidden, "forbidden", "Only an administrator logged in changes this setting: no key of theirs does.")
	case errors.Is(err, directory.ErrAddressesUntold):
		writeError(response, http.StatusForbidden, "forbidden", "The addresses in the log are told to an administrator logged in, not to a key of theirs.")
	case errors.Is(err, directory.ErrTopUnit):
		writeInvalid(response, "The top org unit can't be deleted.")
	case errors.As(err, &held):
		writeError(response, http.StatusBadRequest, "failedPrecondition", held.Said())
	case errors.As(err, &invalid):
		writeInvalid(response, invalid.Why)
	default:
		writeBackendError(response, err)
	}
}

func writeJSON(response http.ResponseWriter, status int, value any) {
	response.Header().Set("Content-Type", "application/json; charset=UTF-8")
	response.WriteHeader(status)
	encoder := json.NewEncoder(response)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
}

// readJSON reads a request's JSON body into value, answering the request
// when it can't; an empty body is an empty object, as the Directory API takes
// one.
func readJSON(response http.ResponseWriter, request *http.Request, value any) bool {
	err := json.NewDecoder(io.LimitReader(request.Body, 1<<20)).Decode(value)
	if err != nil && !errors.Is(err, io.EOF) {
		writeInvalid(response, "Invalid JSON payload received.")
		return false
	}
	return true
}

// pageOf reads how many a list's request asks for (maxResults, usual when it
// doesn't say, most at most) and where it goes on from (pageToken), answering
// the request when they can't be read.
func pageOf(response http.ResponseWriter, request *http.Request, usual, most int) (size int, token string, ok bool) {
	size = usual
	if given := request.URL.Query().Get("maxResults"); given != "" {
		asked, err := strconv.Atoi(given)
		if err != nil || asked < 1 {
			writeInvalid(response, "Invalid value for maxResults: "+given)
			return 0, "", false
		}
		size = min(asked, most)
	}
	token = request.URL.Query().Get("pageToken")
	if _, err := base64.RawURLEncoding.DecodeString(token); err != nil {
		writeInvalid(response, "Invalid Input: pageToken")
		return 0, "", false
	}
	return size, token, true
}

// turn is the piece of entries, in their order, a request asks for, and the
// token of the next, "" for the last.
func turn[Entry any](size int, token string, entries []Entry, order func(Entry) string) ([]Entry, string) {
	after, _ := base64.RawURLEncoding.DecodeString(token)
	from := 0
	for len(after) > 0 && from < len(entries) && order(entries[from]) <= string(after) {
		from++
	}
	entries = entries[from:]
	if len(entries) <= size {
		return entries, ""
	}
	entries = entries[:size]
	return entries, base64.RawURLEncoding.EncodeToString([]byte(order(entries[len(entries)-1])))
}
