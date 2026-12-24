package drive

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"reflect"
	"strings"
)

// How the drive's tools say what they take, and what they ask of the drive's
// API in their person's name.

// schema is the JSON Schema of an object with these properties, the names
// after it required.
func schema(properties map[string]any, required ...string) json.RawMessage {
	shape := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		shape["required"] = required
	}
	encoded, _ := json.Marshal(shape)
	return encoded
}

func text(about string) map[string]any { return map[string]any{"type": "string", "description": about} }
func number(about string) map[string]any {
	return map[string]any{"type": "integer", "description": about}
}
func boolean(about string) map[string]any {
	return map[string]any{"type": "boolean", "description": about}
}

// decode reads a call's arguments into in, by their names in any case.
func decode(arguments json.RawMessage, in any) error {
	if len(arguments) == 0 {
		return nil
	}
	if err := json.Unmarshal(arguments, in); err != nil {
		return fmt.Errorf("the arguments don't fit the tool's input: %v", err)
	}
	return nil
}

// decodeRecord reads a call's arguments into a contract's record, saying of
// one that doesn't fit which argument it is and what it takes, in place of the
// record's Go.
func decodeRecord(arguments json.RawMessage, record any) error {
	if len(arguments) == 0 {
		return nil
	}
	err := json.Unmarshal(arguments, record)
	var wrong *json.UnmarshalTypeError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &wrong) && wrong.Field != "":
		return fmt.Errorf("give %s as %s", wrong.Field, kindTaken(wrong.Type))
	}
	return errors.New("the arguments don't fit the tool's input")
}

// kindTaken is what a value of a kind is, as the tools' arguments say it.
func kindTaken(kind reflect.Type) string {
	for kind.Kind() == reflect.Pointer {
		kind = kind.Elem()
	}
	switch kind.Kind() {
	case reflect.String:
		return "text"
	case reflect.Bool:
		return "true or false"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "a whole number"
	case reflect.Float32, reflect.Float64:
		return "a number"
	case reflect.Slice, reflect.Array:
		return "a list"
	}
	return "an object"
}

func fileID(arguments json.RawMessage) (string, error) {
	var in struct{ FileID string }
	if err := decode(arguments, &in); err != nil {
		return "", err
	}
	if in.FileID == "" {
		return "", errors.New("give fileId, the file's id")
	}
	return in.FileID, nil
}

// filePage reads the file a call names and the page of its list to give.
func filePage(arguments json.RawMessage) (string, string, error) {
	id, err := fileID(arguments)
	var in struct{ PageToken string }
	if err == nil {
		err = decode(arguments, &in)
	}
	return id, in.PageToken, err
}

func set(query url.Values, name, value string) {
	if value != "" {
		query.Set(name, value)
	}
}

func contentType(given string) string {
	if given == "" {
		return "text/plain; charset=utf-8"
	}
	return given
}

// multipartBody is an upload's body of metadata and content, as the Drive API's
// multipart upload takes them: a related multipart of the metadata's JSON and
// the content.
func multipartBody(metadata any, kind, content string) ([]byte, string, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return nil, "", err
	}
	part, err := writer.CreatePart(textproto.MIMEHeader{"Content-Type": {"application/json; charset=UTF-8"}})
	if err == nil {
		_, err = part.Write(encoded)
	}
	if err == nil {
		part, err = writer.CreatePart(textproto.MIMEHeader{"Content-Type": {kind}})
	}
	if err == nil {
		_, err = part.Write([]byte(content))
	}
	if err == nil {
		err = writer.Close()
	}
	if err != nil {
		return nil, "", err
	}
	return body.Bytes(), "multipart/related; boundary=" + writer.Boundary(), nil
}

// routed is a contract's path (the routes the tools ask at, generated beside
// them) with the values given put in for its parameters, in their order,
// each escaped as a part of a path is; a parameter that takes the rest of
// the path ({orgUnitPath...}) takes a value of parts, each escaped.
func routed(path string, values ...string) string {
	var out strings.Builder
	for _, value := range values {
		open := strings.IndexByte(path, '{')
		end := strings.IndexByte(path, '}')
		if open < 0 || end < open {
			break
		}
		out.WriteString(path[:open])
		if strings.HasSuffix(path[:end], "...") {
			parts := strings.Split(value, "/")
			for at, part := range parts {
				parts[at] = url.PathEscape(part)
			}
			out.WriteString(strings.Join(parts, "/"))
		} else {
			out.WriteString(url.PathEscape(value))
		}
		path = path[end+1:]
	}
	out.WriteString(path)
	return out.String()
}

// toolRequest is a tool's request to the drive's path with query: a JSON
// body for a value, or bytes as kind says.
func toolRequest(ctx context.Context, method, path string, query url.Values, body any, kind string) (*http.Request, error) {
	var payload []byte
	switch value := body.(type) {
	case nil:
	case []byte:
		payload = value
	default:
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		payload, kind = encoded, "application/json"
	}
	target := path
	if encoded := query.Encode(); encoded != "" {
		target += "?" + encoded
	}
	request, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	if kind != "" {
		request.Header.Set("Content-Type", kind)
	}
	return request, nil
}

// inOrder is a request's body made of a contract's record, written with its
// keys in order at every depth, as a map's are: a tool whose change its
// person is asked about shows them the body as it is sent, which stays as the
// tools' maps wrote it.
type inOrder struct{ record any }

func (body inOrder) MarshalJSON() ([]byte, error) {
	written, err := json.Marshal(body.record)
	if err != nil {
		return nil, err
	}
	value, err := numbered(written)
	if err != nil {
		return nil, err
	}
	return json.Marshal(value)
}

// numbered is a JSON value read with its numbers as they were written, not
// as floats.
func numbered(raw []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	err := decoder.Decode(&value)
	return value, err
}

// without is a contract's record as a request's body with the fields named
// left out, at any depth by their path ("fields.id"): those the tool doesn't
// give, which the record writes empty, as a screen's Omit<…> leaves them out.
// Its keys are in order, as inOrder writes them.
type without struct {
	record any
	names  []string
}

func (body without) MarshalJSON() ([]byte, error) {
	written, err := json.Marshal(body.record)
	if err != nil {
		return nil, err
	}
	value, err := numbered(written)
	if err != nil {
		return nil, err
	}
	for _, name := range body.names {
		leaveOut(value, strings.Split(name, "."))
	}
	return json.Marshal(value)
}

// asGiven is a contract's record read from what an agent gave (given), as a
// request's body: written with the fields the agent gave alone, at any depth,
// and its keys in order — the agent's own arguments as the record takes them,
// in place of passing them on as they came.
type asGiven struct {
	record any
	given  json.RawMessage
}

func (body asGiven) MarshalJSON() ([]byte, error) {
	raw, err := json.Marshal(body.record)
	if err != nil {
		return nil, err
	}
	written, err := numbered(raw)
	if err != nil {
		return nil, err
	}
	// Nothing given is an empty object, as the tools read no arguments.
	given := any(map[string]any{})
	if len(bytes.TrimSpace(body.given)) > 0 {
		if given, err = numbered(body.given); err != nil {
			return nil, err
		}
	}
	return json.Marshal(keptAsGiven(written, given))
}

// keptAsGiven is what the record wrote of the names given there, whatever
// their case, as encoding/json reads them; a list's of each of the given's.
func keptAsGiven(written, given any) any {
	switch one := written.(type) {
	case map[string]any:
		shape, isMap := given.(map[string]any)
		if !isMap {
			return one
		}
		kept := map[string]any{}
		for name, value := range one {
			for asked, inner := range shape {
				if strings.EqualFold(name, asked) {
					kept[name] = keptAsGiven(value, inner)
					break
				}
			}
		}
		return kept
	case []any:
		if shape, isList := given.([]any); isList {
			for at := range one {
				if at < len(shape) {
					one[at] = keptAsGiven(one[at], shape[at])
				}
			}
		}
	}
	return written
}

// leaveOut takes the field at path out of value, of each of a list's.
func leaveOut(value any, path []string) {
	switch one := value.(type) {
	case map[string]any:
		if len(path) == 1 {
			delete(one, path[0])
		} else {
			leaveOut(one[path[0]], path[1:])
		}
	case []any:
		for _, each := range one {
			leaveOut(each, path)
		}
	}
}

// requestID is a new shared drive's request id, which makes its creation
// safe to send again.
func requestID() string {
	var bytes [16]byte
	_, _ = rand.Read(bytes[:])
	return hex.EncodeToString(bytes[:])
}
