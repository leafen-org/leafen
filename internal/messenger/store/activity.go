package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// stepActivityKeys makes a person's activity one item per what it is
// about — a message that calls on them, a thread, a direct message, a
// message's reactions, an invitation, a to-do's reminder — so a newer one
// takes its place, and lets them clear an item off their list.
const stepActivityKeys = `
ALTER TABLE activity ADD COLUMN key TEXT NOT NULL DEFAULT '';
ALTER TABLE activity ADD COLUMN cleared_at INTEGER;
CREATE UNIQUE INDEX activity_key ON activity(user, key) WHERE key != '';
`

// What an activity item is about, by the Web API's names for them.
const (
	ActivityMention  = "at_user"
	ActivityChannel  = "at_channel"
	ActivityEveryone = "at_everyone"
	ActivityThread   = "thread_v2"
	ActivityDM       = "dm"
	ActivityReaction = "message_reaction"
	ActivityInvite   = "internal_channel_invite"
	ActivityReminder = "reminder"
	ActivityKeyword  = "keyword"
	ActivityAllPosts = "channel_post"
	ActivityListItem = "list_record_assigned"
	ActivityComment  = "file_comment"
	ActivityCanvas   = "canvas_mention"
	// What an app says to someone directly: a direct message's item, picked
	// apart from people's (ActivityQuery).
	ActivityApp = "app"
)

// Activity is one item of a person's activity. At, its place in the list,
// is in microseconds: when it last changed, or a reminder's due time.
type Activity struct {
	ID           int64
	Key, Kind    string
	Conversation int64
	TS, ThreadTS int64
	Actor        int64
	Detail       string
	At           int64
	Read         bool
	Cleared      bool
}

// ActivityQuery picks a page of a person's activity: of some kinds (all
// when none), of people or apps alone ("people", "apps"), of their VIPs, in
// some conversations by their IDs, unread alone or not, the cleared ones
// instead of the rest, older than the cursor (an At and an ID) when it has one.
type ActivityQuery struct {
	Kinds      []string
	From       string
	VIPs       bool
	Channels   []string
	UnreadOnly bool
	Cleared    bool
	BeforeAt   int64
	BeforeID   int64
	Limit      int
}

var (
	userMention    = regexp.MustCompile(`<@([A-Z0-9]+)(?:\|[^>]*)?>`)
	groupMention   = regexp.MustCompile(`<!subteam\^(S[A-Z0-9]+)(?:\|[^>]*)?>`)
	specialMention = regexp.MustCompile(`<!(here|channel|everyone)(?:\|[^>]*)?>`)
)

// noticeTo marks a person whose activity changed in this write: once it is
// kept, the store tells whoever listens (OnActivity).
func (w *Writer) noticeTo(user int64) {
	if w.noticed == nil {
		w.noticed = map[int64]struct{}{}
	}
	w.noticed[user] = struct{}{}
}

// OnActivity sets who hears, after a write is kept, whose activity it
// changed. Set it before the store serves.
func (store *Store) OnActivity(listen func(users []int64)) {
	store.onActivity = listen
}

// putActivity keeps an item for its person, taking the place of the one
// with its key: unread again and back on the list.
func (w *Writer) putActivity(user int64, item Activity) error {
	var conversation, ts, thread, actor any
	if item.Conversation != 0 {
		conversation = item.Conversation
	}
	if item.TS != 0 {
		ts = item.TS
	}
	if item.ThreadTS != 0 {
		thread = item.ThreadTS
	}
	if item.Actor != 0 {
		actor = item.Actor
	}
	detail := item.Detail
	if detail == "" {
		detail = "{}"
	}
	// One the person hides (prefs' hidden_users) gives them none.
	if item.Actor != 0 {
		hidden := 0
		if err := w.row(`SELECT EXISTS (SELECT 1 FROM user_prefs p, users u WHERE p.user = ? AND p.key = 'hidden_users' AND u.pk = ?
			AND instr(',' || p.value || ',', ',' || u.id || ',') > 0)`, user, item.Actor).Scan(&hidden); err != nil {
			return err
		}
		if hidden == 1 {
			return nil
		}
	}
	if _, err := w.exec(`INSERT INTO activity (user, kind, conversation, ts, thread_ts, actor, detail, created_at, key)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user, key) WHERE key != '' DO UPDATE SET kind = excluded.kind, conversation = excluded.conversation,
			ts = excluded.ts, thread_ts = excluded.thread_ts, actor = excluded.actor, detail = excluded.detail,
			created_at = excluded.created_at, read_at = NULL, cleared_at = NULL`,
		user, item.Kind, conversation, ts, thread, actor, detail, item.At, item.Key); err != nil {
		return err
	}
	w.noticeTo(user)
	return nil
}

// noteActivity gives a posted message's people their activity: whom it calls on
// by name, or everyone; a reply, the thread's other people; a direct message,
// its other people; a join someone else made, the joined person's invitation. A
// message brought over with its time gives none.
func (w *Writer) noteActivity(message Message, ts int64) error {
	if message.Exact && !message.Come || message.User == 0 {
		return nil
	}
	at := time.Now().UnixMicro()
	if message.Subtype == "channel_join" {
		return w.noteInvite(message, at)
	}
	huddle := message.Subtype == "huddle_thread"
	if !sentKind(message.Subtype) && message.Subtype != "bot_message" && !huddle {
		return nil
	}
	var kind string
	if err := w.row(`SELECT kind FROM conversations WHERE pk = ?`, message.Conversation).Scan(&kind); err != nil {
		return err
	}
	// A huddle calls on whoever it is had with; in a channel it is there to
	// join.
	if huddle && kind != "im" && kind != "mpim" {
		return nil
	}
	reply := message.ThreadTS != 0 && message.ThreadTS != ts
	direct := kind == "im" || kind == "mpim"
	names := userMention.FindAllStringSubmatch(message.Text, -1)
	specials := specialMention.FindAllStringSubmatch(message.Text, -1)
	thread := int64(0)
	if reply {
		thread = message.ThreadTS
	}
	// Everyone in it is read only when everyone may hear: a big channel's
	// ordinary message reads none of them.
	var members map[int64]bool
	if len(specials) > 0 || direct {
		var err error
		if members, err = w.members(message.Conversation, "1"); err != nil {
			return err
		}
		delete(members, message.User)
	}
	member := func(user int64) (bool, error) {
		if user == message.User {
			return false, nil
		}
		if members != nil {
			return members[user], nil
		}
		var in bool
		err := w.row(`SELECT EXISTS (SELECT 1 FROM conversation_members WHERE conversation = ? AND user = ?)`,
			message.Conversation, user).Scan(&in)
		return in, err
	}
	called := map[int64]string{}
	for _, found := range names {
		var user int64
		if err := w.row(`SELECT pk FROM users WHERE id = ?`, found[1]).Scan(&user); err != nil {
			if err == sql.ErrNoRows {
				continue
			}
			return err
		}
		if in, err := member(user); err != nil {
			return err
		} else if in {
			called[user] = ActivityMention
		}
	}
	grouped, err := w.usergroupPeople(message.Text)
	if err != nil {
		return err
	}
	for _, user := range grouped {
		if in, err := member(user); err != nil {
			return err
		} else if in && called[user] == "" {
			called[user] = ActivityMention
		}
	}
	uncalled := map[int64]bool{}
	if len(specials) > 0 {
		if uncalled, err = w.members(message.Conversation, "broadcasts = 0"); err != nil {
			return err
		}
	}
	for _, found := range specials {
		everyone := ActivityChannel
		if found[1] == "everyone" {
			everyone = ActivityEveryone
		}
		for user := range members {
			if !uncalled[user] && (called[user] == "" || called[user] == ActivityChannel) {
				called[user] = everyone
			}
		}
	}
	// Someone's own words to hear of (their keywords), where nothing else
	// called on them.
	keywords, err := w.keywordListeners(message.Conversation, message.User)
	if err != nil {
		return err
	}
	lower := strings.ToLower(message.Text)
	for user, words := range keywords {
		if called[user] != "" {
			continue
		}
		for _, word := range words {
			if word != "" && strings.Contains(lower, word) {
				called[user] = ActivityKeyword
				break
			}
		}
	}
	now := time.Now().Unix()
	muted := func(user int64) (bool, error) {
		var until int64
		err := w.row(`SELECT muted FROM conversation_members WHERE conversation = ? AND user = ?`, message.Conversation, user).Scan(&until)
		if err == sql.ErrNoRows {
			return false, nil
		}
		return until == 1 || until > now, err
	}
	// Whom it may notify away from the screens: those it called on, and (in
	// a channel's view) whoever hears of every post.
	candidate := PushCandidate{Conversation: message.Conversation, TS: ts, Author: message.User}
	if message.Quiet {
		// What is noted is kept, and pushed to nobody.
		waiting := len(w.pushes)
		defer func() { w.pushes = w.pushes[:waiting] }()
	}
	for user := range called {
		one := candidate
		one.User = user
		w.pushTo(one)
	}
	if !direct && (!reply || message.Broadcast) {
		w.pushTo(candidate)
	}
	key := fmt.Sprintf("m:%d:%d", message.Conversation, ts)
	for user, calledAs := range called {
		if err := w.putActivity(user, Activity{Key: key, Kind: calledAs, Conversation: message.Conversation, TS: ts,
			ThreadTS: thread, Actor: message.User, At: at}); err != nil {
			return err
		}
	}
	switch {
	case reply:
		if err := w.followEveryThread(message.Conversation, message.ThreadTS, message.User, time.Now()); err != nil {
			return err
		}
		people, err := w.threadPeople(message.Conversation, message.ThreadTS)
		if err != nil {
			return err
		}
		// Whoever is named in a thread follows it from then on.
		for user, calledAs := range called {
			if calledAs == ActivityMention {
				if err := w.FollowThread(user, message.Conversation, message.ThreadTS, true, false, time.Now()); err != nil {
					return err
				}
			}
		}
		key := fmt.Sprintf("t:%d:%d", message.Conversation, message.ThreadTS)
		for _, user := range people {
			if called[user] != "" {
				continue
			}
			if in, err := member(user); err != nil {
				return err
			} else if !in {
				continue
			}
			if quiet, err := muted(user); err != nil {
				return err
			} else if quiet {
				continue
			}
			if err := w.putActivity(user, Activity{Key: key, Kind: ActivityThread, Conversation: message.Conversation, TS: ts,
				ThreadTS: thread, Actor: message.User, At: at}); err != nil {
				return err
			}
			one := candidate
			one.User = user
			w.pushTo(one)
		}
	case direct:
		key := fmt.Sprintf("d:%d", message.Conversation)
		for user := range members {
			if called[user] != "" {
				continue
			}
			if quiet, err := muted(user); err != nil {
				return err
			} else if quiet {
				continue
			}
			if err := w.putActivity(user, Activity{Key: key, Kind: ActivityDM, Conversation: message.Conversation, TS: ts,
				Actor: message.User, At: at}); err != nil {
				return err
			}
			one := candidate
			one.User = user
			w.pushTo(one)
		}
	}
	return nil
}

// noteInvite gives someone another person added to a channel their
// invitation.
func (w *Writer) noteInvite(message Message, at int64) error {
	var said struct {
		Inviter string `json:"inviter"`
	}
	if message.Metadata == "" || json.Unmarshal([]byte(message.Metadata), &said) != nil || said.Inviter == "" {
		return nil
	}
	var inviter int64
	if err := w.row(`SELECT pk FROM users WHERE id = ?`, said.Inviter).Scan(&inviter); err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return err
	}
	if inviter == message.User {
		return nil
	}
	return w.putActivity(message.User, Activity{Key: fmt.Sprintf("i:%d", message.Conversation), Kind: ActivityInvite,
		Conversation: message.Conversation, Actor: inviter, At: at})
}

// noteReaction gives a message's author the reactions others put on it:
// one item for the message, its newest reaction on top; when no one else's
// is left, the item goes.
func (w *Writer) noteReaction(conversation, ts int64, name string, user int64, added bool) error {
	var author sql.NullInt64
	var thread sql.NullInt64
	if err := w.row(`SELECT user, thread_ts FROM messages WHERE conversation = ? AND ts = ?`, conversation, ts).
		Scan(&author, &thread); err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return err
	}
	if !author.Valid || author.Int64 == user {
		return nil
	}
	key := fmt.Sprintf("r:%d:%d", conversation, ts)
	if !added {
		var others int
		if err := w.row(`SELECT count(*) FROM reactions WHERE conversation = ? AND ts = ? AND user != ?`,
			conversation, ts, author.Int64).Scan(&others); err != nil {
			return err
		}
		if others > 0 {
			return nil
		}
		result, err := w.exec(`DELETE FROM activity WHERE user = ? AND key = ? AND key != ''`, author.Int64, key)
		if err != nil {
			return err
		}
		if gone, _ := result.RowsAffected(); gone > 0 {
			w.noticeTo(author.Int64)
		}
		return nil
	}
	var member bool
	if err := w.row(`SELECT EXISTS (SELECT 1 FROM conversation_members WHERE conversation = ? AND user = ?)`,
		conversation, author.Int64).Scan(&member); err != nil || !member {
		return err
	}
	threadTS := int64(0)
	if thread.Valid && thread.Int64 != ts {
		threadTS = thread.Int64
	}
	detail, err := json.Marshal(map[string]string{"name": name})
	if err != nil {
		return err
	}
	return w.putActivity(author.Int64, Activity{Key: key, Kind: ActivityReaction, Conversation: conversation, TS: ts,
		ThreadTS: threadTS, Actor: user, Detail: string(detail), At: time.Now().UnixMicro()})
}
