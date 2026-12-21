package app

import (
	"context"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The app asks for what a screen starts with in batches (read_batch.go):
// some thirty reads as it loads, six or so as a page opens in it, each
// counted as it would be alone. Counted with everything else a person does,
// they used up the count their saves go by: twenty-four pages made and each
// reloaded within a minute came to 1,850 of 1,200, two thirds of it these
// reads, and the next page wasn't made until the minute was over. So what
// someone signed in reads in batches has a count of its own, as large and no
// larger, and a screen's reads refuse no one's save. A program that batches
// its reads has no more than the two counts together, and with no one signed
// in a batch is counted as before, by its address with the rest.

// readBatchKey marks a read the server runs for a batch, which no request off
// the network can carry.
type readBatchKey struct{}

func withReadBatch(ctx context.Context) context.Context {
	return context.WithValue(ctx, readBatchKey{}, true)
}

// requestReadInBatch says whether a request is a batch of someone signed in,
// or a read in one that no narrower limit counts.
func requestReadInBatch(event *core.RequestEvent) bool {
	if _, signedIn := authenticatedUser(event); !signedIn {
		return false
	}
	if batched, _ := event.Request.Context().Value(readBatchKey{}).(bool); batched {
		return strings.HasPrefix(event.Request.URL.Path, apiRoot+"/")
	}
	return event.Request.URL.Path == apiRoot+readBatchPath
}
