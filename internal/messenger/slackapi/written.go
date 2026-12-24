package slackapi

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"reflect"
	"slices"

	"leafen.org/leafen/internal/datafiles"
)

// How an answer is written: a method's, a file in place of one, and that of a
// request refused before the messenger sees it.

// File is an answer that is a file of its own, not JSON — as Slack's
// admin.analytics.getFile answers with a gzip file — put in a Result under
// FileKey.
type File struct {
	ContentType string
	Name        string
	Body        []byte
}

// FileKey is where a Result carries a File.
const FileKey = "\x00file"

// tell answers a call: a file as it is, anything else as its caller is given
// it (Shown).
func (api *API) tell(ctx context.Context, response http.ResponseWriter, call *Call, result Result, err error) {
	if _, file := result[FileKey].(File); file && err == nil || api.Shown == nil {
		answer(response, result, err)
		return
	}
	said, unwritten := written(result, err)
	if unwritten == nil {
		said, unwritten = api.Shown(ctx, call, said)
	}
	if unwritten != nil {
		failed(call.Method, unwritten)
		said, _ = written(nil, unwritten)
	}
	put(response, said)
}

// answer writes a method's answer: HTTP 200 and "ok", with the refusal's
// error string when it failed.
func answer(response http.ResponseWriter, result Result, err error) {
	if file, ok := result[FileKey].(File); ok && err == nil {
		response.Header().Set("Content-Type", file.ContentType)
		if file.Name != "" {
			response.Header().Set("Content-Disposition", `attachment; filename="`+file.Name+`"`)
		}
		response.WriteHeader(http.StatusOK)
		_, _ = response.Write(file.Body)
		return
	}
	said, unwritten := written(result, err)
	if unwritten != nil {
		said, _ = written(nil, unwritten)
	}
	put(response, said)
}

// put writes an answer's JSON.
func put(response http.ResponseWriter, said []byte) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(http.StatusOK)
	_, _ = response.Write(said)
}

// written is a method's answer, or the refusal it failed with, as JSON.
func written(result Result, err error) ([]byte, error) {
	body := map[string]any{}
	for name, value := range result {
		body[name], _ = listed(value)
	}
	if err != nil {
		var refusal *Error
		if !errors.As(err, &refusal) {
			refusal = &Error{Code: "internal_error"}
		}
		body["ok"] = false
		body["error"] = refusal.Code
		if refusal.Detail != "" {
			body["detail"] = refusal.Detail
		}
		if len(refusal.Messages) > 0 {
			body["response_metadata"] = map[string]any{"messages": refusal.Messages}
		}
		if len(refusal.Errors) > 0 {
			body["errors"] = refusal.Errors
		}
		if refusal.Needed != "" {
			body["needed"], body["provided"] = refusal.Needed, refusal.Provided
		}
	} else {
		body["ok"] = true
	}
	said, err := json.Marshal(body)
	return append(said, '\n'), err
}

// listed is a value as an answer says it, and whether that is another than
// was given: a list of nothing is a list with nothing in it, never null,
// wherever in it it stands. What was given stays as it is — another call may
// be reading it —, a part that changes copied.
func listed(value any) (any, bool) {
	switch one := value.(type) {
	case nil, string, bool, int, int64, float64, json.RawMessage, []byte:
		return value, false
	case map[string]any:
		var copied map[string]any
		for name, inner := range one {
			if next, changed := listed(inner); changed {
				if copied == nil {
					copied = maps.Clone(one)
				}
				copied[name] = next
			}
		}
		if copied != nil {
			return copied, true
		}
		return value, false
	case []map[string]any:
		return listedEach(one, func(inner map[string]any) (map[string]any, bool) {
			next, changed := listed(inner)
			return next.(map[string]any), changed
		})
	case []any:
		return listedEach(one, listed)
	}
	if list := reflect.ValueOf(value); list.Kind() == reflect.Slice && list.IsNil() {
		return []any{}, true
	}
	return value, false
}

func listedEach[One any](list []One, each func(One) (One, bool)) (any, bool) {
	if list == nil {
		return []any{}, true
	}
	var copied []One
	for at, inner := range list {
		if next, changed := each(inner); changed {
			if copied == nil {
				copied = slices.Clone(list)
			}
			copied[at] = next
		}
	}
	if copied != nil {
		return copied, true
	}
	return list, false
}

// Unavailable answers a request the server refuses before the messenger
// sees it — while it is under maintenance, past the server's request limit,
// while it stops or its memory is near its limit, a change by a key that only
// reads — in Slack's shape: 429 as Slack's "ratelimited" (Retry-After set
// before), 401 as its "invalid_auth", 403 as its "missing_scope" — but a yes
// passed on for a request that isn't waiting, "approval_refused" —, 413 as
// "too_large", anything else as "service_unavailable", the sentence that says why in
// response_metadata.messages. Slack answers a key it won't take with HTTP 200
// and says it in the body, and its libraries read the body of nothing but a
// 200: any other status is to them a server that failed. So a key refused is
// a 200 here too; too many is Slack's 429, and a server that can't answer now
// its 503, which the libraries send again.
func Unavailable(response http.ResponseWriter, status int, reason, message string) {
	code := "service_unavailable"
	switch status {
	case http.StatusTooManyRequests:
		code = "ratelimited"
	case http.StatusUnauthorized:
		code, status = "invalid_auth", http.StatusOK
	case http.StatusForbidden:
		code, status = "missing_scope", http.StatusOK
		if reason == datafiles.ApprovalRefused {
			code = "approval_refused"
		}
	case http.StatusRequestEntityTooLarge:
		// As the API itself refuses a body larger than it takes.
		code, status = "too_large", http.StatusOK
	}
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(map[string]any{"ok": false, "error": code,
		"response_metadata": map[string]any{"messages": []string{"[ERROR] " + message}}})
}
