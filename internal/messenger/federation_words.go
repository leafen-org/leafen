package messenger

import (
	"context"
	"crypto/sha256"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What a connected server may say. Its signature says which server it is,
// not that what it says is its own to say: a channel's host speaks for its
// own people and for the channel it keeps, and for nobody here — someone
// here said something in a copy only where this server sent it there for
// them a moment ago, and is in a copy only as they came into it here. Its
// events are told here as of that channel, whatever channel they name.

// sentWords are what people here said, changed and reacted through the
// servers keeping their channels, for as long as those take to send it back.
type sentWords struct {
	mu   sync.Mutex
	sent map[sentWord]time.Time
}

// sentWord is one: who did it in which conversation, and what they did.
type sentWord struct {
	conversation, user int64
	what               [sha256.Size]byte
}

const sentLasts = 10 * time.Minute

func wordOf(conversation, user int64, what ...string) sentWord {
	return sentWord{conversation, user, sha256.Sum256([]byte(strings.Join(what, "\x00")))}
}

func (words *sentWords) note(one sentWord, now time.Time) {
	words.mu.Lock()
	defer words.mu.Unlock()
	if words.sent == nil {
		words.sent = map[sentWord]time.Time{}
	}
	for old, at := range words.sent {
		if now.Sub(at) > sentLasts {
			delete(words.sent, old)
		}
	}
	words.sent[one] = now
}

func (words *sentWords) was(one sentWord, now time.Time) bool {
	words.mu.Lock()
	defer words.mu.Unlock()
	at, ok := words.sent[one]
	return ok && now.Sub(at) <= sentLasts
}

// noteSent keeps what a request to a channel's host says or does as someone
// here, before it goes.
func (w *web) noteSent(channel store.Channel, user int64, op string, job map[string]any) {
	var what []string
	switch op {
	case "message.post":
		what = []string{"said", mcpArg(job, "text")}
	case "file.complete":
		what = []string{"shared"}
	case "message.update":
		what = []string{"changed", mcpArg(job, "ts"), mcpArg(job, "text")}
	case "reaction.set":
		what = []string{"reacted", mcpArg(job, "ts"), mcpArg(job, "name")}
	default:
		return
	}
	w.sentWords.note(wordOf(channel.PK, user, what...), w.now())
	// What a rule there hides comes back with no words.
	if op == "message.post" || op == "message.update" {
		what[len(what)-1] = ""
		w.sentWords.note(wordOf(channel.PK, user, what...), w.now())
	}
}

// hostSays is an event of a copied channel as its host tells it.
type hostSays struct {
	web     *web
	data    *store.Store
	server  store.RemoteServer
	channel store.Channel
	names   map[string]string
	// yours are the IDs in it that are of people of this server, as the
	// host renamed them: any other is of its own people, though someone
	// here goes by the same.
	yours []string
	// runs is what those it names may run of other organizations'
	// workflows (connect_workflows.go).
	runs map[string]string
}

// joinLines are the lines of who came and went, which say nothing of their
// own: a host's word that someone here came is taken as one.
var joinLines = map[string]bool{"channel_join": true, "channel_leave": true}

// nobody is the ID whoever a host names without the right to goes by.
const nobody = "UNOBODY"

// here is someone of this server an ID names, 0 for none.
func (said hostSays) here(ctx context.Context, id string) int64 {
	if !slices.Contains(said.yours, id) {
		return 0
	}
	if pk, kind, err := said.data.UserPK(ctx, id); err == nil && kind != "remote" {
		return pk
	}
	return 0
}

// slackbot is the ID a host's Slackbot goes by here: one of that server's,
// never this one's own.
const slackbot = "UTHEIRSLACKBOT"

// who is whom the host names as having done something: one of its people —
// known by the ID they have there, or met now —, or someone here that this
// server sent the same of (one of did). Anyone else here is not taken at
// its word: it is kept as by nobody known, under the host's name.
func (said hostSays) who(ctx context.Context, id string, did ...[]string) int64 {
	if id == "" {
		return 0
	}
	name := said.names[id]
	if name == "" {
		name = id
	}
	if id == "USLACKBOT" {
		id, name = slackbot, "Slackbot"
	}
	if slices.Contains(said.yours, id) {
		pk := said.here(ctx, id)
		if pk != 0 && slices.ContainsFunc(did, func(one []string) bool {
			return said.web.sentWords.was(wordOf(said.channel.PK, pk, one...), said.web.now())
		}) {
			return pk
		}
		id, name = nobody, said.server.Name
	}
	if user, err := said.data.RemoteUserOf(ctx, said.server.ID, id); err == nil {
		return user.PK
	}
	var user store.User
	_ = said.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		user, err = writer.RemoteUser(said.channel.Org, said.server.ID, id, name, "", said.web.now())
		return err
	})
	return user.PK
}

// wordsRefused is a refusal of what another server said of itself: an ID
// that is none, or what is another's already.
func wordsRefused(err error) error {
	if errors.Is(err, store.ErrWords) || errors.Is(err, store.ErrAnothers) {
		return slackapi.Refuse("invalid_arguments")
	}
	if errors.Is(err, store.ErrCut) {
		return slackapi.Refuse("invite_before_cutoff")
	}
	return err
}

// fileEvents are the changes of a canvas or a list its keeper tells.
var fileEvents = map[string]bool{"list_items_changed": true, "list_changed": true, "file_change": true, "file_deleted": true, "file_access_changed": true, "file_comment": true, "file_reaction": true}

// eventOf is a file's event as it is told here: of that file alone, whatever
// it names.
func eventOf(file string, event realtime.Event) (realtime.Event, bool) {
	kind, _ := event["type"].(string)
	if !fileEvents[kind] {
		return nil, false
	}
	for _, name := range []string{"file_id", "list_id", "file"} {
		if _, named := event[name]; named {
			event[name] = file
		}
	}
	return event, true
}
