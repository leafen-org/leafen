package app

import (
	"encoding/base64"
	"encoding/json"
)

// A public read's cursors: what the last answer gave to read on from, for
// this page, revision and query, refused when written by hand.

func encodePublicContentCursor(cursor publicContentCursor) (string, error) {
	payload, err := json.Marshal(cursor)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	if len(encoded) > maxPublicContentCursorBytes {
		return "", errPublicContentInvalid
	}
	return encoded, nil
}

// errPublicContentCursorNotGiven is a cursor the last answer for this page,
// at this revision and query, didn't give: one from another page, an older
// revision, or written by hand.
var errPublicContentCursorNotGiven = refuse(errPublicContentInvalid,
	"isn't one the last answer gave for this page, revision and query: start again without it")

func decodePublicContentCursor(
	input string,
	scope string,
	authorization publicVisibilityAuthorization,
	pageID string,
	queryHash string,
) (string, error) {
	if input == "" {
		return "", nil
	}
	if len(input) > maxPublicContentCursorBytes {
		return "", refuse(errPublicContentInvalid, "is at most %d characters", maxPublicContentCursorBytes)
	}
	payload, err := base64.RawURLEncoding.DecodeString(input)
	if err != nil {
		return "", errPublicContentCursorNotGiven
	}
	var cursor publicContentCursor
	if err := json.Unmarshal(payload, &cursor); err != nil || cursor.Value == "" ||
		cursor.Scope != scope || cursor.AuthorityID != authorization.AuthorityID ||
		cursor.SourceRevision != authorization.SourceRevision || cursor.PageID != pageID ||
		cursor.QueryHash != queryHash {
		return "", errPublicContentCursorNotGiven
	}
	canonical, err := encodePublicContentCursor(cursor)
	if err != nil || canonical != input {
		return "", errPublicContentCursorNotGiven
	}
	return cursor.Value, nil
}

func wrapPublicContentGraphCursor(
	authorization publicVisibilityAuthorization,
	pageID string,
	inner *string,
) (*string, error) {
	if inner == nil {
		return nil, nil
	}
	raw, err := decodeGraphCursor(*inner)
	if err != nil {
		return nil, err
	}
	encoded, err := encodePublicContentCursor(publicContentCursor{
		Scope: publicContentCursorGraph, AuthorityID: authorization.AuthorityID,
		SourceRevision: authorization.SourceRevision, PageID: pageID, Value: raw,
	})
	if err != nil {
		return nil, err
	}
	return &encoded, nil
}
