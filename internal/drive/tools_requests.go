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

// multipartBody is an upload's body of metadata and content, as Google's
// multipart upload takes them: a related multipart of the metadata's JSON
// and the content.
func multipartBody(metadata map[string]any, kind, content string) ([]byte, string, error) {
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

// requestID is a new shared drive's request id, which makes its creation
// safe to send again.
func requestID() string {
	var bytes [16]byte
	_, _ = rand.Read(bytes[:])
	return hex.EncodeToString(bytes[:])
}
