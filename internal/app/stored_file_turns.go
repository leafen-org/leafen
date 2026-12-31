package app

import (
	"context"
	"sync"
)

// A file whose key says what it is — an app's file by its fingerprint, a
// video's still by its video — may be kept by two requests at once. The
// storage writes a file's type beside it before the file itself, so the
// second to write emptied the type of a file already there for a moment, and
// whoever looked at it just then failed: one of five asking for the same app
// at once was answered 500 (2026-12-30). So a key like that is written by one
// at a time, and who waited looks again whether the file is there by then.
var storedFileTurns = struct {
	sync.Mutex
	taken map[string]chan struct{}
}{taken: map[string]chan struct{}{}}

// takeStoredFileTurn waits, until ctx ends, for the turn to write key, and
// returns what gives it back.
func takeStoredFileTurn(ctx context.Context, key string) (func(), error) {
	for {
		storedFileTurns.Lock()
		before, taken := storedFileTurns.taken[key]
		if !taken {
			mine := make(chan struct{})
			storedFileTurns.taken[key] = mine
			storedFileTurns.Unlock()
			return func() {
				storedFileTurns.Lock()
				delete(storedFileTurns.taken, key)
				storedFileTurns.Unlock()
				close(mine)
			}, nil
		}
		storedFileTurns.Unlock()
		select {
		case <-before:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}
