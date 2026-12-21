package messenger

import (
	"context"
	"sync"
	"time"
)

// previewsRead are the pages read for a preview lately: a link said again
// soon — in another channel, by someone else — shows what was read of it,
// its page not asked again. A page that couldn't be read is.
type previewsRead struct {
	mu   sync.Mutex
	read map[string]previewRead
}

type previewRead struct {
	at      time.Time
	preview LinkPreview
}

const (
	previewKept       = 10 * time.Minute
	mostPreviewsRead  = 500
	previewLinkLength = 2048
)

// reading is a way of reading a page that goes by what was read lately.
func (kept *previewsRead) reading(now func() time.Time, read func(context.Context, string) (LinkPreview, error)) func(context.Context, string) (LinkPreview, error) {
	return func(ctx context.Context, link string) (LinkPreview, error) {
		kept.mu.Lock()
		had, ok := kept.read[link]
		kept.mu.Unlock()
		if ok && now().Sub(had.at) < previewKept {
			return had.preview, nil
		}
		preview, err := read(ctx, link)
		if err != nil || len(link) > previewLinkLength {
			return preview, err
		}
		kept.mu.Lock()
		defer kept.mu.Unlock()
		if kept.read == nil {
			kept.read = map[string]previewRead{}
		}
		if len(kept.read) >= mostPreviewsRead {
			for one, was := range kept.read {
				if now().Sub(was.at) >= previewKept || len(kept.read) >= mostPreviewsRead {
					delete(kept.read, one)
				}
			}
		}
		kept.read[link] = previewRead{at: now(), preview: preview}
		return preview, nil
	}
}
