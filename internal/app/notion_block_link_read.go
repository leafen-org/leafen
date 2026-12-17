package app

import (
	"context"
	"encoding/json"
	"image"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A video's or an embed's link that the block API makes the block with is
// read once, as the block is made: what the address answers it is — a
// picture and its size, a sound, a PDF — is kept on the block, and the
// editor draws the block by it (web videoLinkDrawnKind.ts). A link that
// answers nothing of these, or not in time, is kept as given and drawn as
// before. A block made from page Markdown, or whose link is written again,
// is not read: its link alone decides how it is drawn.
//
// The read goes through the same public-only guards as a link the editor
// reads (url_metadata_fetch.go, outbound_public_network_policy.go): no
// private, loopback, link-local or shared address, checked again at each
// connection and each redirect, the server's outside connections switch, and
// the person's reads held to a few at once (outbound_fetch_gate.go). Only
// the answer's head is read, and of a picture as much as its size needs.

const (
	// The whole read waits no longer than this for the write that asks it;
	// what isn't answered by then is drawn by its link alone.
	notionBlockLinkReadWait = 3 * time.Second
	// notionBlockLinkReadsAtOnce stays under the person's reads at once
	// (outboundFetchesPerPerson), leaving one for their editor.
	notionBlockLinkReadsAtOnce = 3
	// A picture's size is in its first bytes; one that says none by then is
	// kept unread.
	notionBlockLinkPictureBytes = 1 << 20
	// The most links one request reads.
	notionBlockLinkReadsMost = 100
)

// The keys a read block keeps: what its link is ("image", "audio", "pdf"),
// a picture's size in pixels, and the address that was read, so a link
// changed after is drawn by itself, not by an answer for another.
const (
	notionBlockLinkedTypeKey = "linkedType"
	notionBlockLinkedURLKey  = "linkedUrl"
)

type notionBlockLinkRead struct {
	Type          string
	Width, Height int
}

// notionBlockLinkReader reads the links of the blocks a block API request
// makes, for personID, while the request lasts.
type notionBlockLinkReader struct {
	ctx      context.Context
	personID string
}

func notionBlockLinkReaderFor(event *core.RequestEvent, personID string) *notionBlockLinkReader {
	return &notionBlockLinkReader{ctx: event.Request.Context(), personID: personID}
}

var notionBlockLinkClient = sync.OnceValue(newURLMetadataHTTPClient)

// read keeps on each new video and embed among operations what its link is,
// all of them read together within notionBlockLinkReadWait.
func (reader *notionBlockLinkReader) read(operations []graphOperation) {
	if reader == nil {
		return
	}
	type linked struct {
		content map[string]any
		block   *graphBlock
		url     string
	}
	blocks := []linked{}
	for _, operation := range operations {
		block := operation.Block
		if operation.Kind != graphOperationKindUpsertBlock || block == nil ||
			block.Type != graphBlockTypeVideo && block.Type != graphBlockTypeEmbed {
			continue
		}
		content := map[string]any{}
		if json.Unmarshal(block.Content, &content) != nil {
			continue
		}
		address, _ := content["url"].(string)
		if _, file := content["fileUploadId"]; file || !notionBlockLinkReadable(address) {
			continue
		}
		if blocks = append(blocks, linked{content: content, block: block, url: address}); len(blocks) == notionBlockLinkReadsMost {
			break
		}
	}
	if len(blocks) == 0 {
		return
	}
	// An address several blocks hold is read once.
	addresses, answers := []string{}, map[string]notionBlockLinkRead{}
	for _, block := range blocks {
		if _, listed := answers[block.url]; !listed {
			answers[block.url] = notionBlockLinkRead{}
			addresses = append(addresses, block.url)
		}
	}
	ctx, cancel := context.WithTimeout(reader.ctx, notionBlockLinkReadWait)
	defer cancel()
	reads := make([]notionBlockLinkRead, len(addresses))
	turns := make(chan int)
	var wait sync.WaitGroup
	for range min(notionBlockLinkReadsAtOnce, len(addresses)) {
		wait.Go(func() {
			for index := range turns {
				reads[index] = reader.readOne(ctx, addresses[index])
			}
		})
	}
	for index := range addresses {
		turns <- index
	}
	close(turns)
	wait.Wait()
	for index, address := range addresses {
		answers[address] = reads[index]
	}
	for index := range blocks {
		read := answers[blocks[index].url]
		if read.Type == "" {
			continue
		}
		content := blocks[index].content
		content[notionBlockLinkedTypeKey] = read.Type
		content[notionBlockLinkedURLKey] = blocks[index].url
		if read.Type == "image" {
			content["pixelWidth"], content["pixelHeight"] = read.Width, read.Height
		}
		if encoded, err := json.Marshal(content); err == nil {
			blocks[index].block.Content = encoded
		}
	}
}

// notionBlockLinkReadable says whether an address is a web address, the
// only kind read (the guards then keep the read to public ones).
func notionBlockLinkReadable(address string) bool {
	lower := strings.ToLower(strings.TrimSpace(address))
	return strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://")
}

// readOne reads one address as one of the person's outside reads, waiting
// for one of theirs to come free, or reads nothing when none does before the
// wait ends.
func (reader *notionBlockLinkReader) readOne(ctx context.Context, address string) notionBlockLinkRead {
	release, admitted := outboundFetches.acquire(ctx, reader.personID)
	for !admitted {
		select {
		case <-ctx.Done():
			return notionBlockLinkRead{}
		case <-time.After(50 * time.Millisecond):
		}
		release, admitted = outboundFetches.acquire(ctx, reader.personID)
	}
	defer release()
	return readNotionBlockLink(ctx, notionBlockLinkClient(), address)
}

// readNotionBlockLink is what an address answers it is, following its
// redirects as a link read does.
func readNotionBlockLink(ctx context.Context, client *http.Client, address string) notionBlockLinkRead {
	current, err := normalizeURLMetadataURL(address)
	if err != nil {
		return notionBlockLinkRead{}
	}
	for redirects := 0; redirects <= urlMetadataMaxRedirects; redirects++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, current, nil)
		if err != nil {
			return notionBlockLinkRead{}
		}
		request.Header.Set("Accept", "*/*")
		request.Header.Set("User-Agent", "LeafenBot/1.0")
		response, err := client.Do(request)
		if err != nil {
			return notionBlockLinkRead{}
		}
		if response.StatusCode >= http.StatusMultipleChoices && response.StatusCode < http.StatusBadRequest {
			location := strings.TrimSpace(response.Header.Get("Location"))
			_ = response.Body.Close()
			if location == "" {
				return notionBlockLinkRead{}
			}
			if current, err = resolveURLMetadataRedirect(current, location); err != nil {
				return notionBlockLinkRead{}
			}
			continue
		}
		read := notionBlockLinkAnswer(response)
		_ = response.Body.Close()
		return read
	}
	return notionBlockLinkRead{}
}

// notionBlockLinkAnswer is what a page's answer says it is: a picture whose
// size its first bytes give, a sound, a PDF, or nothing of these.
func notionBlockLinkAnswer(response *http.Response) notionBlockLinkRead {
	if response.StatusCode != http.StatusOK {
		return notionBlockLinkRead{}
	}
	kind := urlMetadataMediaType(response.Header.Get("Content-Type"))
	switch {
	case strings.HasPrefix(kind, "image/"):
		config, _, err := image.DecodeConfig(io.LimitReader(response.Body, notionBlockLinkPictureBytes))
		if err != nil || config.Width <= 0 || config.Height <= 0 {
			return notionBlockLinkRead{}
		}
		return notionBlockLinkRead{Type: "image", Width: config.Width, Height: config.Height}
	case strings.HasPrefix(kind, "audio/"):
		return notionBlockLinkRead{Type: "audio"}
	case kind == "application/pdf":
		return notionBlockLinkRead{Type: "pdf"}
	}
	return notionBlockLinkRead{}
}
