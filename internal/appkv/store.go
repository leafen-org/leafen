// Package appkv is an app's volatile store, the page plugins' and the app
// platform's alike: for each app and the place it keeps it (an organization,
// or the server), a small in-memory store taking a fixed set of commands on
// strings, hashes, lists and sorted sets. A write that makes a key names how
// long it lives, within the app's declared maximum; a write past the app's
// declared size is refused; nothing survives a restart. What sits behind it
// can change without the apps noticing.
package appkv

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrRefused and ErrFull are a command the store doesn't take and a write
// past the app's declared size; a caller answers its apps with its own codes.
var (
	ErrRefused = errors.New("the store refused the command")
	ErrFull    = errors.New("the store is full")
)

// item is a key's value and when it ends.
type item struct {
	text    string
	hash    map[string]string
	list    []string
	scores  map[string]float64
	expires time.Time
	size    int64
}

// Space is what one app keeps in one place. Its lock holds only while a
// command runs, so nothing it guards leaves it: what a command answers is
// the answer's own (Run).
type Space struct {
	mu      sync.Mutex
	entries map[string]*item
	size    int64
}

// Store is the spaces of one kind of app, the page plugins' or the app
// platform's.
type Store struct {
	mu     sync.Mutex
	spaces map[string]*Space
}

// Default is the app platform's store; the page plugins have their own.
var Default = New()

// New makes an empty store.
func New() *Store { return &Store{spaces: map[string]*Space{}} }

// For is the space an app keeps in a place, made when it has none.
func (store *Store) For(installID, tenancy string) *Space {
	store.mu.Lock()
	defer store.mu.Unlock()
	key := installID + "\x00" + tenancy
	space := store.spaces[key]
	if space == nil {
		space = &Space{entries: map[string]*item{}}
		store.spaces[key] = space
	}
	return space
}

// Forget drops what an app keeps, as when it is taken off.
func (store *Store) Forget(installID string) {
	store.mu.Lock()
	defer store.mu.Unlock()
	for key := range store.spaces {
		if strings.HasPrefix(key, installID+"\x00") {
			delete(store.spaces, key)
		}
	}
}

// Sweep drops entries that ran out.
func (store *Store) Sweep(now time.Time) {
	store.mu.Lock()
	spaces := make([]*Space, 0, len(store.spaces))
	for _, space := range store.spaces {
		spaces = append(spaces, space)
	}
	store.mu.Unlock()
	for _, space := range spaces {
		space.mu.Lock()
		for key, entry := range space.entries {
			if !entry.expires.After(now) {
				space.size -= entry.size
				delete(space.entries, key)
			}
		}
		space.mu.Unlock()
	}
}

// Bytes is how much a space holds.
func (space *Space) Bytes() int64 {
	space.mu.Lock()
	defer space.mu.Unlock()
	return space.size
}

func entrySize(key string, entry *item) int64 {
	size := int64(len(key) + len(entry.text) + 48)
	for field, value := range entry.hash {
		size += int64(len(field) + len(value) + 16)
	}
	for _, value := range entry.list {
		size += int64(len(value) + 16)
	}
	for member := range entry.scores {
		size += int64(len(member) + 24)
	}
	return size
}

// Run carries out one command for the app, bounded by its declared size and
// longest life. The answer is the caller's to keep: a hash, a list or a
// ranking is copied while the space is locked, for the caller reads it —
// writes it out as JSON — after, while other commands change the same key.
func (space *Space) Run(request Request, limits Limits, now time.Time) (any, error) {
	named, taken := commandNamed(request.Command)
	if !taken {
		return nil, fmt.Errorf("%w: %s isn't a command the store takes", ErrRefused, request.Command)
	}
	command := named.Name
	if request.Key == "" || len(request.Key) > 512 {
		return nil, fmt.Errorf("%w: a key up to 512 bytes", ErrRefused)
	}
	if request.TTL < 0 || request.TTL > limits.MaxTTLSeconds {
		return nil, fmt.Errorf("%w: ttl is 1 to %d seconds", ErrRefused, limits.MaxTTLSeconds)
	}
	space.mu.Lock()
	defer space.mu.Unlock()
	entry := space.entries[request.Key]
	if entry != nil && !entry.expires.After(now) {
		space.size -= entry.size
		delete(space.entries, request.Key)
		entry = nil
	}
	// A write that makes a key names how long it lives; one on a key keeps its time unless it names a new one.
	fresh := false
	create := func(kind string) (*item, error) {
		if entry != nil {
			if !holds(entry, kind) {
				return nil, fmt.Errorf("%w: %s holds another kind of value", ErrRefused, request.Key)
			}
			if request.TTL > 0 {
				entry.expires = now.Add(time.Duration(request.TTL) * time.Second)
			}
			return entry, nil
		}
		if request.TTL == 0 {
			return nil, fmt.Errorf("%w: a new key needs a ttl", ErrRefused)
		}
		made := &item{expires: now.Add(time.Duration(request.TTL) * time.Second)}
		switch kind {
		case "hash":
			made.hash = map[string]string{}
		case "list":
			made.list = []string{}
		case "zset":
			made.scores = map[string]float64{}
		}
		space.entries[request.Key] = made
		entry, fresh = made, true
		return made, nil
	}
	settle := func() error {
		if entry == nil {
			return nil
		}
		next := entrySize(request.Key, entry)
		if space.size-entry.size+next > limits.MaxBytes {
			// A key the write made goes again; the caller puts back what it changed in one that was there.
			if fresh {
				delete(space.entries, request.Key)
			}
			return ErrFull
		}
		space.size += next - entry.size
		entry.size = next
		if entry.hash != nil && len(entry.hash) == 0 || entry.list != nil && len(entry.list) == 0 || entry.scores != nil && len(entry.scores) == 0 {
			space.size -= entry.size
			delete(space.entries, request.Key)
		}
		return nil
	}
	value := request.Value
	switch command {
	case "GET":
		if entry == nil || entry.hash != nil || entry.list != nil || entry.scores != nil {
			return nil, nil
		}
		return entry.text, nil
	case "SET":
		if _, err := create("string"); err != nil {
			return nil, err
		}
		previous := *entry
		entry.text = value
		if err := settle(); err != nil {
			*entry = previous
			return nil, err
		}
		return "OK", nil
	case "INCR":
		if _, err := create("string"); err != nil {
			return nil, err
		}
		current, err := strconv.ParseInt(valueOr(entry.text, "0"), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: %s isn't a number", ErrRefused, request.Key)
		}
		by := int64(1)
		if request.Score != 0 {
			by = int64(request.Score)
		}
		entry.text = strconv.FormatInt(current+by, 10)
		return current + by, settle()
	case "DEL":
		if entry == nil {
			return 0, nil
		}
		space.size -= entry.size
		delete(space.entries, request.Key)
		return 1, nil
	case "EXISTS":
		if entry == nil {
			return 0, nil
		}
		return 1, nil
	case "EXPIRE":
		if entry == nil || request.TTL == 0 {
			return 0, nil
		}
		entry.expires = now.Add(time.Duration(request.TTL) * time.Second)
		return 1, nil
	case "TTL":
		if entry == nil {
			return -2, nil
		}
		return int64(math.Ceil(entry.expires.Sub(now).Seconds())), nil
	case "HGET", "HGETALL":
		if entry == nil || entry.hash == nil {
			if command == "HGETALL" {
				return map[string]string{}, nil
			}
			return nil, nil
		}
		if command == "HGETALL" {
			return maps.Clone(entry.hash), nil
		}
		found, ok := entry.hash[request.Field]
		if !ok {
			return nil, nil
		}
		return found, nil
	case "HSET":
		if _, err := create("hash"); err != nil {
			return nil, err
		}
		previous, had := entry.hash[request.Field]
		entry.hash[request.Field] = value
		if err := settle(); err != nil {
			if had {
				entry.hash[request.Field] = previous
			} else {
				delete(entry.hash, request.Field)
			}
			return nil, err
		}
		if had {
			return 0, nil
		}
		return 1, nil
	case "HDEL":
		if entry == nil || entry.hash == nil {
			return 0, nil
		}
		if _, ok := entry.hash[request.Field]; !ok {
			return 0, nil
		}
		delete(entry.hash, request.Field)
		return 1, settle()
	case "LPUSH", "RPUSH":
		if _, err := create("list"); err != nil {
			return nil, err
		}
		if command == "LPUSH" {
			entry.list = append([]string{value}, entry.list...)
		} else {
			entry.list = append(entry.list, value)
		}
		if err := settle(); err != nil {
			if command == "LPUSH" {
				entry.list = entry.list[1:]
			} else {
				entry.list = entry.list[:len(entry.list)-1]
			}
			return nil, err
		}
		return len(entry.list), nil
	case "LPOP", "RPOP":
		if entry == nil || len(entry.list) == 0 {
			return nil, nil
		}
		var popped string
		if command == "LPOP" {
			popped, entry.list = entry.list[0], entry.list[1:]
		} else {
			popped, entry.list = entry.list[len(entry.list)-1], entry.list[:len(entry.list)-1]
		}
		return popped, settle()
	case "LRANGE":
		if entry == nil || entry.list == nil {
			return []string{}, nil
		}
		start, stop := span(request.Start, request.Stop, len(entry.list))
		return append([]string{}, entry.list[start:stop]...), nil
	case "LLEN":
		if entry == nil {
			return 0, nil
		}
		return len(entry.list), nil
	case "ZADD":
		if _, err := create("zset"); err != nil {
			return nil, err
		}
		_, had := entry.scores[request.Member]
		previous := entry.scores[request.Member]
		entry.scores[request.Member] = request.Score
		if err := settle(); err != nil {
			if had {
				entry.scores[request.Member] = previous
			} else {
				delete(entry.scores, request.Member)
			}
			return nil, err
		}
		if had {
			return 0, nil
		}
		return 1, nil
	case "ZSCORE":
		if entry == nil || entry.scores == nil {
			return nil, nil
		}
		score, ok := entry.scores[request.Member]
		if !ok {
			return nil, nil
		}
		return score, nil
	case "ZREM":
		if entry == nil || entry.scores == nil {
			return 0, nil
		}
		if _, ok := entry.scores[request.Member]; !ok {
			return 0, nil
		}
		delete(entry.scores, request.Member)
		return 1, settle()
	case "ZRANGE":
		if entry == nil || entry.scores == nil {
			return []map[string]any{}, nil
		}
		members := make([]string, 0, len(entry.scores))
		for member := range entry.scores {
			members = append(members, member)
		}
		sort.Slice(members, func(left, right int) bool {
			if entry.scores[members[left]] != entry.scores[members[right]] {
				return entry.scores[members[left]] < entry.scores[members[right]]
			}
			return members[left] < members[right]
		})
		start, stop := span(request.Start, request.Stop, len(members))
		ranked := []map[string]any{}
		for _, member := range members[start:stop] {
			ranked = append(ranked, map[string]any{"member": member, "score": entry.scores[member]})
		}
		return ranked, nil
	}
	return nil, fmt.Errorf("%w: %s isn't a command the store takes", ErrRefused, command)
}

func holds(entry *item, kind string) bool {
	switch kind {
	case "hash":
		return entry.hash != nil
	case "list":
		return entry.list != nil
	case "zset":
		return entry.scores != nil
	}
	return entry.hash == nil && entry.list == nil && entry.scores == nil
}

// span turns Redis-style start and stop, negative from the end and
// stop included, into a slice's bounds.
func span(start, stop, length int) (int, int) {
	if start < 0 {
		start += length
	}
	if stop < 0 {
		stop += length
	}
	start = max(start, 0)
	stop = min(stop+1, length)
	if start >= stop {
		return 0, 0
	}
	return start, stop
}

func valueOr[T comparable](value, fallback T) T {
	var zero T
	if value == zero {
		return fallback
	}
	return value
}

// Request is one command: its name, the key, and what the command takes.
type Request struct {
	Command string  `json:"command"`
	Key     string  `json:"key"`
	Field   string  `json:"field,omitempty"`
	Value   string  `json:"value,omitempty"`
	Member  string  `json:"member,omitempty"`
	Score   float64 `json:"score,omitzero"`
	Start   int     `json:"start,omitzero"`
	Stop    int     `json:"stop,omitzero"`
	TTL     int64   `json:"ttl,omitzero"`
	Tenancy string  `json:"tenancy,omitempty"`
}

// Limits are what an app's manifest declares of its store: its most bytes,
// and the longest a key lives (kv.maxBytes, kv.maxTtlSeconds).
type Limits struct {
	MaxBytes      int64 `json:"maxBytes"`
	MaxTTLSeconds int64 `json:"maxTtlSeconds"`
}

// Bounds an app's declaration is held to: 64 MB and 7 days.
const (
	MostBytes = 64 << 20
	MostTTL   = 7 * 24 * 60 * 60
)
