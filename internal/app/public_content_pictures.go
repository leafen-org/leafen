package app

import (
	"bytes"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A published page shows pictures other sites keep — a picture block's, a
// bookmark's, a cover, an icon, a row's file — through this server, as the
// app does for a signed-in reader (outside_image_ask.go). A visitor has no
// sign-in to ask for any picture with, so what a public read answers goes
// with a signature for each address it names that its screens may draw, and
// the visitor's browser asks by those: the server reads for a visitor only
// what it showed them.

// publicPicturesMost bounds the addresses signed beside one answer, past
// what a window of a page holds.
const publicPicturesMost = 2000

// publicPictureWords are the fields whose addresses no screen draws a
// picture from: words, and where they lead.
var publicPictureWords = map[string]bool{
	"text": true, "link": true, "href": true, "title": true, "description": true, "metadataUrl": true, "linkedUrl": true, "preview": true,
}

// publicPictureSignatures signs each address on another site the parts of an
// answer name, by the address as it stands there; nil for none. They are
// found in the answer as it is sent, so whatever a screen is given to draw
// by, in whatever field, has its signature beside it.
func publicPictureSignatures(app core.App, parts ...any) (map[string]string, error) {
	var signatures map[string]string
	for _, part := range parts {
		written, err := json.Marshal(part)
		if err != nil {
			return nil, err
		}
		for at := 0; len(signatures) < publicPicturesMost; {
			next := bytes.Index(written[at:], []byte(`"http`))
			if next < 0 {
				break
			}
			start := at + next
			end := writtenStringEnd(written, start)
			at = end
			// A quote within words is written with a backslash before it.
			if start > 0 && written[start-1] == '\\' {
				continue
			}
			if publicPictureWords[writtenFieldBefore(written, start)] {
				continue
			}
			address := ""
			if err := json.Unmarshal(written[start:end], &address); err != nil || signatures[address] != "" {
				continue
			}
			if _, err := normalizeOutsidePictureURL(address); err != nil && !onOwnNetworkAsWritten(err) {
				continue
			}
			signature, err := outsidePictureSignature(app, address)
			if err != nil {
				return nil, err
			}
			if signatures == nil {
				signatures = map[string]string{}
			}
			signatures[address] = signature
		}
	}
	return signatures, nil
}

// writtenStringEnd is just past the closing quote of the JSON string that
// opens at start.
func writtenStringEnd(written []byte, start int) int {
	for index := start + 1; index < len(written); index++ {
		switch written[index] {
		case '\\':
			index++
		case '"':
			return index + 1
		}
	}
	return len(written)
}

// writtenFieldBefore is the name of the field the JSON value at start is of,
// "" for one in a list.
func writtenFieldBefore(written []byte, start int) string {
	if start < 3 || written[start-1] != ':' || written[start-2] != '"' {
		return ""
	}
	open := bytes.LastIndexByte(written[:start-2], '"')
	return string(written[open+1 : start-2])
}
