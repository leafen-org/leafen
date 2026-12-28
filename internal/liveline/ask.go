package liveline

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json/v2"
	"io"
	"net/http"
	"strings"
)

// Answers says whether the door of the server at address answers, as a
// screen asks before it goes by it (shared-web/src/liveLine.ts).
func Answers(ctx context.Context, client *http.Client, address string) bool {
	head, err := json.Marshal(said{First: 1, Frames: []frame{}})
	if err != nil {
		return false
	}
	asks := append(binary.BigEndian.AppendUint32(nil, uint32(len(head))), head...)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(address, "/")+Path, bytes.NewReader(asks))
	if err != nil {
		return false
	}
	response, err := client.Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	_, err = read(io.LimitReader(response.Body, 64<<10))
	return response.StatusCode == http.StatusOK && err == nil
}
