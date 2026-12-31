package app

import (
	"bytes"
	"encoding/json"
	"strings"
)

// An empty file block whose file is still on its way from a person's device
// (put in with no connection, or a slow one) names it, so that everyone who
// has the page sees what the block waits for, not an empty block to fill.
const (
	graphComingFileKey          = "uploading"
	maxGraphComingFileIDRunes   = 100
	maxGraphComingFileNameRunes = 1024
)

type graphComingFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Size is in bytes, and At when the device last said so, in milliseconds.
	Size float64 `json:"size"`
	At   float64 `json:"at"`
}

// takeGraphComingFile returns the file a block says is on its way to it. Only
// a file block with no file and no link yet waits for one: from any other's
// content, and where it doesn't read as one, it is taken out.
func takeGraphComingFile(block *graphBlock) *graphComingFile {
	if !bytes.Contains(block.Content, []byte(`"`+graphComingFileKey+`"`)) {
		return nil
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal(block.Content, &fields) != nil {
		return nil
	}
	raw, present := fields[graphComingFileKey]
	if !present {
		return nil
	}
	coming := graphComingFile{}
	if _, managed := graphManagedFileBlockTypes[block.Type]; managed && emptyFileBlockContent(string(block.Content)) &&
		json.Unmarshal(raw, &coming) == nil && strings.TrimSpace(coming.ID) != "" &&
		len([]rune(coming.ID)) <= maxGraphComingFileIDRunes && len([]rune(coming.Name)) <= maxGraphComingFileNameRunes &&
		coming.Size >= 0 && coming.At >= 0 {
		return &coming
	}
	delete(fields, graphComingFileKey)
	if encoded, err := json.Marshal(fields); err == nil {
		block.Content = encoded
	}
	return nil
}
