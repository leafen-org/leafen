package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// An oEmbed answer is a few hundred bytes.
const (
	urlMetadataOEmbedMaxBytes = 64 * 1024
	urlMetadataMaxVideoSide   = 16384
)

// readOEmbedVideoSize is a video's frame: the player's width and height its
// page's oEmbed answer names, read through the same guarded client as the
// page. A Loom video is drawn in that box whatever its still is (a GIF still
// of 1024×640 or 1024×578, or a JPEG one of 1280×720, drawn 4:3 in its box,
// the picture with bars over and under it), no longer in its still's shape.
// Anything else, or a failed answer, gives no
// size: the page's other facts still stand.
func (fetcher *urlMetadataFetcher) readOEmbedVideoSize(ctx context.Context, address string) (int, int) {
	body, ok := fetcher.readOEmbedPart(ctx, address, "application/json")
	if !ok {
		return 0, 0
	}
	raw, err := io.ReadAll(io.LimitReader(body, urlMetadataOEmbedMaxBytes+1))
	_ = body.Close()
	if err != nil || len(raw) > urlMetadataOEmbedMaxBytes {
		return 0, 0
	}
	var answer struct {
		Type   string `json:"type"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}
	if json.Unmarshal(raw, &answer) != nil || !strings.EqualFold(answer.Type, "video") {
		return 0, 0
	}
	if videoSideFits(answer.Width) && videoSideFits(answer.Height) {
		return answer.Width, answer.Height
	}
	return 0, 0
}

func videoSideFits(side int) bool { return side >= 1 && side <= urlMetadataMaxVideoSide }

// readOEmbedPart opens one public address the oEmbed reading needs, with no redirects.
func (fetcher *urlMetadataFetcher) readOEmbedPart(ctx context.Context, address, accept string) (io.ReadCloser, bool) {
	target, err := normalizeURLMetadataURL(address)
	if err != nil {
		return nil, false
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, false
	}
	request.Header.Set("Accept", accept)
	request.Header.Set("User-Agent", "LeafenBot/1.0")
	response, err := fetcher.client.Do(request)
	if err != nil {
		return nil, false
	}
	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()
		return nil, false
	}
	return response.Body, true
}
