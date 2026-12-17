package messenger

import (
	"bytes"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

// canvasHTML writes a canvas's Markdown as HTML — its lists of tasks,
// tables and struck words too —, for canvases.getContent's content_type
// html. HTML written in the Markdown is left out, never run.
var canvasHTML = goldmark.New(goldmark.WithExtensions(extension.GFM))

func markdownHTML(markdown string) (string, error) {
	var written bytes.Buffer
	if err := canvasHTML.Convert([]byte(markdown), &written); err != nil {
		return "", err
	}
	return written.String(), nil
}
