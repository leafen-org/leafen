package messenger

import (
	"context"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"time"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What a guest is given of the people they don't see (guests_people.go) and
// of the conversations they don't read — a public channel they aren't in among
// them, as guests have only the channels they were let into: nothing. Every Web
// API answer to a guest (guarded) and every event on a guest's live line
// (shownLive) passes through here, the one place that takes those out — so a
// method or an event that names people or conversations, added and forgotten,
// names none a guest doesn't see. Taken out are such an ID in a list (a group's
// people or channels, a file's conversations) or as an object's key, an object
// that is one of them or is in such a conversation (an item of a list), and a
// field that names one (created_by, creator), left empty. What someone wrote or
// filled in — a message's words, blocks and attachments, a list's cells, a
// field's value — keeps its mentions as written; the screens draw one the
// reader doesn't see as a private user or channel (a channel's name in them
// goes by named_channels.go, for guests as for anyone). An event whose user or
// conversation is one of them a guest doesn't hear, as a person's own events go
// only to those who see them (sendPersonToOrg) — but for what is their own
// (selfKey), their leaving a channel among it. A reading method asked of a
// person (its user argument) answers a guest as if nobody they don't see were
// there (unseenAsked).

// idShape is a user's or a conversation's ID as JSON writes it: U or W for
// a user, C, G or D for a conversation, and upper-case letters and digits,
// as many as an imported ID has at least. Which of them name something is the
// store's to say (store.Unseen).
var idShape = regexp.MustCompile(`"([UWCGD][0-9A-Z]{8,})"`)

// written are the fields that hold what someone wrote or filled in — a list
// column's default among them —, which a guest may write back as they read it.
var written = map[string]bool{"text": true, "blocks": true, "attachments": true, "fields": true, "value": true, "default_value_typed": true}

// liveShownWait is how long an event's sending waits to learn what a guest
// hears of it.
const liveShownWait = 5 * time.Second

// idsIn are the IDs of users and conversations a value may name.
func idsIn(value any) ([]string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	found := map[string]bool{}
	for _, match := range idShape.FindAllSubmatch(encoded, -1) {
		found[string(match[1])] = true
	}
	return slices.Collect(maps.Keys(found)), nil
}

// hide is an answer as the caller is given it: whole to one who sees
// everyone.
func (s sight) hide(ctx context.Context, result slackapi.Result) (slackapi.Result, error) {
	if _, file := result[slackapi.FileKey]; file || s.guest == 0 || len(result) == 0 {
		return result, nil
	}
	named, err := idsIn(result)
	if err != nil || len(named) == 0 {
		return result, err
	}
	unseen, err := s.data.Unseen(ctx, s.guest, named)
	if err != nil || len(unseen) == 0 {
		return result, err
	}
	plain, err := slackapi.Plain(result)
	if err != nil {
		return nil, err
	}
	fields, _ := takenOut(plain, unseen).(map[string]any)
	return fields, nil
}

// hiddenFromGuest is a method's answer as its caller is given it (guarded).
func (w *web) hiddenFromGuest(ctx context.Context, call *slackapi.Call, result slackapi.Result) (slackapi.Result, error) {
	me, _, guest, err := w.guestCalling(ctx, call)
	if err != nil {
		return nil, err
	}
	if !guest {
		return result, nil
	}
	return sight{data: me.data, guest: me.user.PK}.hide(ctx, result)
}

// unseenWords are the errors a reading method answers a guest who asks it
// of someone they don't see, where that isn't the Web API's user_not_found:
// users.info's own word for it.
var unseenWords = map[string]string{"users.info": "user_not_visible"}

// unseenAsked refuses a guest's call of a reading method that asks of
// someone they don't see (its user argument): that person is no one to
// them, so what it would answer of them — their reactions, their files —
// they aren't given; nil for anyone else's call.
func (w *web) unseenAsked(ctx context.Context, method string, call *slackapi.Call) error {
	id := arg(call, "user")
	if id == "" {
		return nil
	}
	me, _, guest, err := w.guestCalling(ctx, call)
	if err != nil || !guest || id == me.user.ID {
		return err
	}
	unseen, err := me.data.Unseen(ctx, me.user.PK, []string{id})
	if err != nil || !unseen[id] {
		return err
	}
	if word, own := unseenWords[method]; own {
		return slackapi.Refuse(word)
	}
	return slackapi.Refuse("user_not_found")
}

// shownLive is what some of those an event is for hear in its place, by
// account (realtime.Hub.Shown): its guests, and whoever doesn't read a channel
// it names (namedLive). Where who they are can't be told, nobody hears
// it.
func (w *web) shownLive(accounts []string, event realtime.Event) map[string]realtime.Event {
	data := w.service.Data()
	if data == nil {
		return nil
	}
	named, err := idsIn(event)
	if err == nil && len(named) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), liveShownWait)
	defer cancel()
	var guests map[string]int64
	if err == nil {
		guests, err = data.GuestsAmong(ctx, accounts)
	}
	if err != nil {
		return none(accounts)
	}
	own := map[string]realtime.Event{}
	for account, guest := range guests {
		if theirs, other, err := shownTo(ctx, data, guest, ids.OfAccount(account), named, event); err != nil {
			own[account] = nil
		} else if other {
			own[account] = theirs
		}
	}
	if err := namedLive(ctx, data, accounts, event, own); err != nil {
		return none(accounts)
	}
	return own
}

// shownTo is what a guest — their user's ID at self — hears of an event,
// nil for nothing, and whether that is other than the event: it is the
// event itself where it names nobody and nothing they don't see.
func shownTo(ctx context.Context, data *store.Store, guest int64, self string, named []string, event realtime.Event) (realtime.Event, bool, error) {
	unseen, err := data.Unseen(ctx, guest, named)
	if err != nil || len(unseen) == 0 {
		return event, false, err
	}
	where := channelOfEvent(event)
	if event[selfKey] == self {
		// What is their own keeps where it was: their leaving a channel.
		delete(unseen, where)
	} else if unseen[where] {
		return nil, true, nil
	}
	if namesUnseen(event["user"], unseen) {
		return nil, true, nil
	}
	if len(unseen) == 0 {
		return event, false, nil
	}
	plain, err := slackapi.Plain(map[string]any(event))
	if err != nil {
		return nil, true, err
	}
	fields, _ := takenOut(plain, unseen).(map[string]any)
	return fields, true, nil
}

// none is nothing for each of some accounts.
func none(accounts []string) map[string]realtime.Event {
	own := make(map[string]realtime.Event, len(accounts))
	for _, account := range accounts {
		own[account] = nil
	}
	return own
}

// takenOut is a plain value (slackapi.Plain) without the users it names
// that are unseen.
func takenOut(node any, unseen map[string]bool) any {
	switch node := node.(type) {
	case []any:
		kept := make([]any, 0, len(node))
		for _, one := range node {
			if !namesUnseen(one, unseen) {
				kept = append(kept, takenOut(one, unseen))
			}
		}
		return kept
	case map[string]any:
		for name, value := range node {
			switch word, isWord := value.(string); {
			case unseen[name], !isWord && namesUnseen(value, unseen):
				delete(node, name)
			case written[name]:
			case isWord && unseen[word]:
				node[name] = ""
			default:
				node[name] = takenOut(value, unseen)
			}
		}
	}
	return node
}

// namesUnseen says whether a value is the ID of an unseen user or
// conversation, an object that is one, or one in such a conversation.
func namesUnseen(value any, unseen map[string]bool) bool {
	switch value := value.(type) {
	case string:
		return unseen[value]
	case map[string]any:
		for _, key := range []string{"id", "channel", "channel_id"} {
			if id, _ := value[key].(string); unseen[id] {
				return true
			}
		}
	}
	return false
}
