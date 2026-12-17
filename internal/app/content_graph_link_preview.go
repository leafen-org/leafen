package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// A link preview keeps the URL a Notion link preview was made from, so the
// block stays a link preview through import, duplication, trash and archives
// instead of turning into a bookmark. Its preview is not fetched from the
// provider; the URL is its whole content.

type graphLinkPreviewBlockContent struct {
	URL string `json:"url"`
}

func parseGraphLinkPreviewBlockContent(raw json.RawMessage) (graphLinkPreviewBlockContent, error) {
	content := graphLinkPreviewBlockContent{}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&content); err != nil {
		return content, graphContentRefused("Check the link preview block content.", strictJSONProblem("content", content, err))
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return content, graphContentRefused("Check the link preview block content.", strictJSONProblem("content", content, nil))
	}
	content.URL = strings.TrimSpace(content.URL)
	if !validGraphExternalFileURL(content.URL) {
		return content, graphContentRefused("Check the link preview block content.", fmt.Sprintf("content.url is an http:// or https:// address, not %.80q", content.URL))
	}
	return content, nil
}
