package app

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

// userKeyBody is a request body as a key's checks read its fields: every
// value a handler may take for one, so the two never see different targets.
// A JSON body's names match as the handler's decoder takes them
// (PocketBase's BindBody): whatever their case, and with or without dashes
// and underscores. A form — multipart or URL-encoded — gives its values by
// name the same way, with those of the address's query and of the JSON a
// form may carry (@jsonPayload), which the handler reads beside them; and
// a body that is JSON whatever its type says counts as JSON too, as a
// handler that reads it itself takes it.
// (2026-10-13: the checks read JSON by exact name and passed what they
// couldn't read, so TargetPageId or a multipart body slipped past them, and
// a key's multipart file upload was refused. 2026-12-15: they matched names
// more narrowly than the decoder.)
type userKeyBody struct {
	json []map[string]jsontext.Value
	form map[string][]string
	// readable is false when the body is neither JSON nor a form, or doesn't
	// parse as what it says it is: nothing in it can be checked.
	readable bool
	empty    bool
}

// readUserKeyBodyInto reads a JSON body into the fields a key's check looks
// at, as its handler's decoder reads it (BindBody). One it can't read, the
// handler can't either: the check takes it as asking for the most.
func readUserKeyBodyInto(body []byte, fields any) error {
	return json.UnmarshalDecode(jsontext.NewDecoder(bytes.NewReader(body)), fields, json.MatchCaseInsensitiveNames(true))
}

func readUserKeyBodyFields(contentType string, body []byte) userKeyBody {
	if len(bytes.TrimSpace(body)) == 0 {
		return userKeyBody{readable: true, empty: true}
	}
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		mediaType = ""
	}
	read := userKeyBody{}
	isJSON := read.addJSON(body)
	switch {
	case mediaType == "" || mediaType == "application/json" || strings.HasSuffix(mediaType, "+json"):
		read.readable = isJSON
	case mediaType == "application/x-www-form-urlencoded":
		values, err := url.ParseQuery(string(body))
		if err != nil {
			return userKeyBody{}
		}
		read.addForm(values)
		read.readable = true
	case mediaType == "multipart/form-data" && params["boundary"] != "":
		form := map[string][]string{}
		reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
		for {
			part, err := reader.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				// A body longer than the checks read ends early; the fields
				// before its end are what can be checked.
				break
			}
			if part.FileName() == "" && part.FormName() != "" {
				value, readErr := io.ReadAll(io.LimitReader(part, 1<<20))
				if readErr == nil {
					form[part.FormName()] = append(form[part.FormName()], string(value))
				}
			}
			_ = part.Close()
		}
		read.addForm(form)
		read.readable = true
	}
	return read
}

// addJSON adds the fields of a JSON object, or says it isn't one.
func (body *userKeyBody) addJSON(object []byte) bool {
	fields := map[string]jsontext.Value{}
	if readUserKeyBodyInto(object, &fields) != nil {
		return false
	}
	body.json = append(body.json, fields)
	return true
}

// addForm adds a form's values, or a query's, and the fields of the JSON it
// carries.
func (body *userKeyBody) addForm(values map[string][]string) {
	if body.form == nil {
		body.form = make(map[string][]string, len(values))
	}
	for name, given := range values {
		body.form[name] = append(body.form[name], given...)
	}
	for _, payload := range values[router.JSONPayloadKey] {
		body.addJSON([]byte(payload))
	}
}

// userKeyFieldNames takes out of a name what the decoder doesn't look at.
var userKeyFieldNames = strings.NewReplacer("_", "", "-", "")

// userKeyFieldNamed says whether a name in a body is this field's, as the
// decoder matches them.
func userKeyFieldNamed(name, field string) bool {
	return strings.EqualFold(userKeyFieldNames.Replace(name), userKeyFieldNames.Replace(field))
}

// values are the strings a body gives a field, by any spelling of its name:
// a string, a list's strings, a form's values.
func (body userKeyBody) values(field string) []string {
	found := []string{}
	for _, fields := range body.json {
		for name, raw := range fields {
			if !userKeyFieldNamed(name, field) {
				continue
			}
			var single string
			var several []string
			if json.Unmarshal(raw, &single) == nil {
				found = append(found, single)
			} else if json.Unmarshal(raw, &several) == nil {
				found = append(found, several...)
			}
		}
	}
	for name, values := range body.form {
		if userKeyFieldNamed(name, field) {
			found = append(found, values...)
		}
	}
	return found
}

// one is the single value a body gives a field; two different ones, under
// different spellings, can't tell which the handler takes.
func (body userKeyBody) one(field string) (string, bool) {
	value := ""
	for _, candidate := range body.values(field) {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		if value != "" && value != candidate {
			return "", false
		}
		value = candidate
	}
	return value, true
}

// userKeyBodyAction is the action a body names, as its handler takes it
// (without the spaces around it), or false where it can't be read.
func userKeyBodyAction(body []byte) (string, bool) {
	request := struct {
		Action string `json:"action"`
	}{}
	if readUserKeyBodyInto(body, &request) != nil {
		return "", false
	}
	return strings.TrimSpace(request.Action), true
}

// userKeyGraphChange is a content-graph change as a key's check reads it:
// the kinds of its operations, and the changes it holds to be taken in turn
// (graphMutationInput; content_graph_in_turn.go), each a change of its own.
type userKeyGraphChange struct {
	Operations []struct {
		Kind string `json:"kind"`
	} `json:"operations"`
	InTurn []userKeyGraphChange `json:"inTurn"`
	// The requests a change goes by that only a route of its own takes
	// (content_graph_route_turn.go): each needs what that route needs.
	ByRoute []struct {
		Method string `json:"method"`
		Path   string `json:"path"`
	} `json:"byRoute"`
}

// changesStructure says one of its operations, or of a change in its turn,
// changes structure. A kind is taken without the spaces around it, as the
// change is (validateGraphMutationWithAllReferenceCachesMode).
func (change userKeyGraphChange) changesStructure() bool {
	for _, operation := range change.Operations {
		if userKeyStructureOperations[strings.TrimSpace(operation.Kind)] {
			return true
		}
	}
	for _, call := range change.ByRoute {
		if rule, known := userKeyRuleFor(call.Method, call.Path); !known || rule.scope >= userKeyScopeStructure {
			return true
		}
	}
	for _, turn := range change.InTurn {
		if turn.changesStructure() {
			return true
		}
	}
	return false
}

// userKeyBodyChangesStructure says a content-graph body asks for a change of
// structure, by itself or among its changes in turn, or can't be read.
func userKeyBodyChangesStructure(body []byte) bool {
	change := userKeyGraphChange{}
	return readUserKeyBodyInto(body, &change) != nil || change.changesStructure()
}
