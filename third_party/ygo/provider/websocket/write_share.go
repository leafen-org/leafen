package websocket

import (
	"sync"
	"sync/atomic"
)

// keyBudget is what waits for all the connections of one
// ConnectionConfig.WriteQueueKey (Server.KeyWriteQueueBytes; Leafen fork):
// the frames queued for them and the one each writer holds while it writes.
// PeerWriteQueueBytes bounds one connection; this bounds one key however
// many connections it opens, so connections that read nothing can't pin a
// copy of a large document each.
type keyBudget struct {
	limit int64
	held  atomic.Int64
	peers int // connections sharing it, guarded by keyBudgets.mu
}

// keyBudgets are the budgets of the keys with a connection open.
type keyBudgets struct {
	mu    sync.Mutex
	byKey map[string]*keyBudget
}

// peerShare is a connection's part of its key's budget, under its wmu; budget
// and key are set as the peer is made and stay until the connection ends.
type peerShare struct {
	budget *keyBudget
	key    string
	// held is what this connection has charged to the budget and not given
	// back: its charged frames queued, and the one being written.
	held int64
	// writing is the charged frame its writer holds now, 0 for none.
	writing int64
}

// shareFor is the part of key's budget a new connection takes, none where
// the server keeps no budgets by key or the connection names no key.
func (s *Server) shareFor(key string) peerShare {
	if key == "" || s.KeyWriteQueueBytes <= 0 {
		return peerShare{}
	}
	s.keyBudgets.mu.Lock()
	defer s.keyBudgets.mu.Unlock()
	if s.keyBudgets.byKey == nil {
		s.keyBudgets.byKey = map[string]*keyBudget{}
	}
	budget := s.keyBudgets.byKey[key]
	if budget == nil {
		budget = &keyBudget{limit: s.KeyWriteQueueBytes}
		s.keyBudgets.byKey[key] = budget
	}
	budget.peers++
	return peerShare{budget: budget, key: key}
}

// takeLocked charges a frame of n bytes to the key's budget, unless what the
// key's connections hold already reaches it. This connection's own frame in
// the writer doesn't count against it, so a document larger than the budget
// still reaches the connection that asked for it while others' changes
// follow; the frame that crosses the budget is still taken.
func (share *peerShare) takeLocked(n int64) bool {
	if share.budget == nil {
		return true
	}
	after := share.budget.held.Add(n)
	if after-n-share.writing >= share.budget.limit {
		share.budget.held.Add(-n)
		return false
	}
	share.held += n
	return true
}

// giveBackLocked gives n bytes this connection charged back to its key.
func (share *peerShare) giveBackLocked(n int64) {
	if share.budget == nil || n == 0 {
		return
	}
	share.budget.held.Add(-n)
	share.held -= n
}

// writtenLocked gives back the frame the writer held, once written or failed.
func (share *peerShare) writtenLocked() {
	share.giveBackLocked(share.writing)
	share.writing = 0
}

// releaseShare gives back all a connection still holds, the frames left in its
// queue with it, and lets go of its key's budget once its last connection
// has. Called once, with wmu held, after the connection's writer has stopped
// and nothing more is queued for it.
func (s *Server) releaseShare(share *peerShare) {
	if share.budget == nil {
		return
	}
	share.giveBackLocked(share.held)
	share.writing = 0
	s.keyBudgets.mu.Lock()
	defer s.keyBudgets.mu.Unlock()
	if share.budget.peers--; share.budget.peers <= 0 && s.keyBudgets.byKey[share.key] == share.budget {
		delete(s.keyBudgets.byKey, share.key)
	}
	share.budget = nil
}
