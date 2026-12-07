package websocket

import (
	"strconv"
	"strings"
	"time"

	"github.com/reearth/ygo/encoding"
	ygsync "github.com/reearth/ygo/sync"
)

// Kinds of message a peer sends, as inboundKinds counts them.
const (
	inboundSyncStep1 = iota
	inboundSyncStep2
	inboundSyncUpdate
	inboundAwareness
	inboundQueryAwareness
	inboundSyncReply
	inboundStateless
	inboundBroadcastStateless
	inboundPing
	inboundOther
	inboundKindCount
)

var inboundKindNames = [inboundKindCount]string{
	"sync_step1", "sync_step2", "sync_update", "awareness", "query_awareness",
	"sync_reply", "stateless", "broadcast_stateless", "ping", "other",
}

// inboundKinds counts the messages one peer sent since it connected, by kind
// (Leafen fork), so a peer the inbound limits disconnect is named in the
// server's warning with what it sent: a client sending one kind over and over
// in a loop shows as that kind, beside the connection's name
// (ConnectionConfig.Name). Only the peer's read loop touches it.
type inboundKinds struct {
	since  time.Time
	total  int
	counts [inboundKindCount]int
}

// note counts one message as read from the wire.
func (k *inboundKinds) note(data []byte, hocuspocusFraming bool) {
	k.total++
	k.counts[inboundKindOf(data, hocuspocusFraming)]++
}

func inboundKindOf(data []byte, hocuspocusFraming bool) int {
	dec := encoding.NewDecoder(data)
	if hocuspocusFraming {
		if _, err := dec.ReadVarString(); err != nil {
			return inboundOther
		}
	}
	outer, err := dec.ReadVarUint()
	if err != nil {
		return inboundOther
	}
	switch outer {
	case msgSync:
		sub, err := dec.ReadVarUint()
		switch {
		case err != nil:
			return inboundOther
		case sub == ygsync.MsgSyncStep1:
			return inboundSyncStep1
		case sub == ygsync.MsgSyncStep2:
			return inboundSyncStep2
		case sub == ygsync.MsgUpdate:
			return inboundSyncUpdate
		}
	case msgAwareness:
		return inboundAwareness
	case msgQueryAwareness:
		return inboundQueryAwareness
	case msgSyncReply:
		return inboundSyncReply
	case msgStateless:
		return inboundStateless
	case msgBroadcastStateless:
		return inboundBroadcastStateless
	case msgPing:
		return inboundPing
	}
	return inboundOther
}

// inboundAttrs names, for a warning about the peer, who it is — its name and
// the awareness clients it answers for, the presence each of its tabs shows —
// and what it sent: how many messages over how long, and how many of each
// kind, most first.
func (p *peer) inboundAttrs() []any {
	p.cidMu.Lock()
	clients := make([]string, 0, len(p.clientIDs))
	for id := range p.clientIDs {
		clients = append(clients, strconv.FormatUint(id, 10))
	}
	p.cidMu.Unlock()
	attrs := p.inbound.attrs()
	if len(clients) > 0 {
		attrs = append([]any{"clients", strings.Join(clients, " ")}, attrs...)
	}
	if p.name != "" {
		attrs = append([]any{"peer", p.name}, attrs...)
	}
	return attrs
}

func (k *inboundKinds) attrs() []any {
	kinds := make([]int, 0, inboundKindCount)
	for kind, count := range k.counts {
		if count > 0 {
			kinds = append(kinds, kind)
		}
	}
	for i := 1; i < len(kinds); i++ {
		for j := i; j > 0 && k.counts[kinds[j]] > k.counts[kinds[j-1]]; j-- {
			kinds[j], kinds[j-1] = kinds[j-1], kinds[j]
		}
	}
	parts := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		parts = append(parts, inboundKindNames[kind]+"="+strconv.Itoa(k.counts[kind]))
	}
	return []any{"messages", k.total, "since_connect", time.Since(k.since).Round(time.Millisecond), "kinds", strings.Join(parts, " ")}
}
