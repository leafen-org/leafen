package app

import (
	"maps"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A block's write records two versions of its page — its structure's and its
// text's — and each asked again what nothing in the write can change: whether
// the workspace's webhooks want the kind of event, which app the workspace
// is (2026-10-21: a statement each, every block, while the write held the one
// write connection). A content change's transaction keeps those answers for
// its length; any other transaction, which might change them, asks each time.
// A change of many rows asks them for each row in the same way: the
// workspace's owner and organization, its database's page rules (which the
// change itself may take away, and forgets then).

var writeLookupMemos transactionKept[*writeLookupMemo]

type writeLookupMemo struct {
	mu      sync.Mutex
	answers map[any]any
}

// rememberWriteLookups keeps the lookups txApp's content change asks, until
// its transaction ends. The page's history tells a content change's text from
// typing by it (pageHistoryBlockChangeText).
func rememberWriteLookups(txApp core.App) {
	transaction := txApp.TxInfo()
	if transaction == nil {
		return
	}
	writeLookupMemos.keep(transaction, &writeLookupMemo{answers: map[any]any{}})
}

// writeLookup answers what compute does, once a content change's
// transaction; elsewhere each time.
func writeLookup[V any](app core.App, key any, compute func() (V, error)) (V, error) {
	transaction := app.TxInfo()
	if transaction == nil {
		return compute()
	}
	memo, kept := writeLookupMemos.find(transaction)
	if !kept {
		return compute()
	}
	memo.mu.Lock()
	value, found := memo.answers[key]
	memo.mu.Unlock()
	if found {
		return value.(V), nil
	}
	computed, err := compute()
	if err == nil {
		memo.mu.Lock()
		memo.answers[key] = computed
		memo.mu.Unlock()
	}
	return computed, err
}

// forgetWriteLookups drops the answers a content change's transaction kept
// whose keys match, after the change itself changed what they answer.
func forgetWriteLookups(app core.App, matches func(key any) bool) {
	transaction := app.TxInfo()
	if transaction == nil {
		return
	}
	memo, kept := writeLookupMemos.find(transaction)
	if !kept {
		return
	}
	memo.mu.Lock()
	defer memo.mu.Unlock()
	maps.DeleteFunc(memo.answers, func(key, _ any) bool { return matches(key) })
}
