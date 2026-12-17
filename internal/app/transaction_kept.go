package app

import (
	"runtime"
	"sync"
	"weak"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// transactionKept is what is kept for each transaction under way, by what
// keeps it: the statements it prepared, the answers its change asked for, the
// pages it named. It goes as the transaction ends. One a defect ends tells
// nobody that it did (PocketBase calls OnComplete after a commit or a
// rollback, not after a panic), and what was kept for it stayed in memory
// until the server stopped: it is kept by a pointer that doesn't hold the
// transaction, and goes with that at the latest.
type transactionKept[Kept any] struct {
	mu sync.Mutex
	of map[weak.Pointer[core.TxAppInfo]]Kept
}

// find is what is kept for a transaction, and whether something is.
func (table *transactionKept[Kept]) find(transaction *core.TxAppInfo) (Kept, bool) {
	table.mu.Lock()
	defer table.mu.Unlock()
	kept, known := table.of[weak.Make(transaction)]
	return kept, known
}

// keep keeps kept for a transaction until it ends, unless something is, and
// answers what is and whether it was before. Kept must not lead back to the
// transaction.
func (table *transactionKept[Kept]) keep(transaction *core.TxAppInfo, kept Kept) (Kept, bool) {
	key := weak.Make(transaction)
	table.mu.Lock()
	defer table.mu.Unlock()
	if known, ok := table.of[key]; ok {
		return known, true
	}
	if table.of == nil {
		table.of = map[weak.Pointer[core.TxAppInfo]]Kept{}
	}
	table.of[key] = kept
	transaction.OnComplete(func(error) error {
		table.forget(key)
		return nil
	})
	runtime.AddCleanup(transaction, table.forget, key)
	return kept, false
}

// set keeps kept for a transaction until it ends, in place of what was.
func (table *transactionKept[Kept]) set(transaction *core.TxAppInfo, kept Kept) {
	if _, known := table.keep(transaction, kept); known {
		table.mu.Lock()
		defer table.mu.Unlock()
		table.of[weak.Make(transaction)] = kept
	}
}

func (table *transactionKept[Kept]) forget(key weak.Pointer[core.TxAppInfo]) {
	table.mu.Lock()
	defer table.mu.Unlock()
	delete(table.of, key)
}
