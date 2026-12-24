package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/searchengine"
)

// What a message has, in its marks, for search's has: filters.
const (
	MarkLink     = 1
	MarkFile     = 2
	MarkReaction = 4
	MarkPin      = 8
	// Someone called on, by name, by group or everyone there.
	MarkCall = 16
)

// TS writes a message time as the Web API does: seconds, a point, and six
// digits of microseconds.
func TS(micros int64) string {
	return fmt.Sprintf("%d.%06d", micros/1_000_000, micros%1_000_000)
}

// ParseTS reads a message time the Web API wrote (TS), false for anything
// else.
func ParseTS(ts string) (int64, bool) {
	whole, fraction, ok := strings.Cut(ts, ".")
	if !ok || len(fraction) != 6 || whole == "" || len(whole) > 10 {
		return 0, false
	}
	seconds, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || seconds < 0 || whole[0] == '+' {
		return 0, false
	}
	micros, err := strconv.ParseInt(fraction, 10, 64)
	if err != nil || fraction[0] == '+' || fraction[0] == '-' {
		return 0, false
	}
	return seconds*1_000_000 + micros, seconds*1_000_000+micros > 0
}

// Message is a message to post.
type Message struct {
	Conversation int64
	// User is who sent it; a bot's message has its bot's user.
	User int64
	Bot  string
	// ThreadTS is the thread's parent's time for a reply, 0 otherwise.
	ThreadTS int64
	// Broadcast sends a reply to the channel's view too.
	Broadcast bool
	Subtype   string
	Text      string
	// SearchTerms is what the index holds beside the text's words; empty, the
	// store makes them as the shared search engine does (searchTerms).
	SearchTerms string
	Blocks      string
	ClientMsgID string
	// Once refuses it (ErrSentAlready) when its sender's message under its
	// ClientMsgID stands in the conversation already.
	Once  bool
	Marks int
	// Metadata is the message's metadata as JSON (for one, who added someone to
	// a channel: {"inviter": "U…"}), "" for none.
	Metadata string
	// Attachments are its attachments as JSON (a forwarded message's original),
	// "" for none.
	Attachments string
	// At is when it was sent. Its time is At, or just after the
	// conversation's newest when that is later, so times never repeat or go
	// back; Exact keeps At as it is — a message brought over with its
	// original time — and fails if the conversation already has one then.
	At    time.Time
	Exact bool
	// Come is for one that keeps its time though it is said now: one of a
	// channel another server keeps, as it comes from there. Its people hear
	// of it as of any.
	Come bool
	// Quiet is for one said a while ago that comes now, among many: whom it
	// calls on find it in their activity and as unread, and hear nothing of
	// it away from the screens.
	Quiet bool
}

// Post adds a message and returns its time. A reply counts on its thread's
// parent, which becomes a thread's parent with its first reply.
func (w *Writer) Post(message Message) (int64, error) {
	if message.Once {
		if ts, err := w.sentAs(message); err != nil {
			return 0, err
		} else if ts != 0 {
			return 0, ErrSentAlready
		}
	}
	var high int64
	var latest sql.NullInt64
	if err := w.row(`SELECT ts_high, latest_ts FROM conversations WHERE pk = ?`, message.Conversation).
		Scan(&high, &latest); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	at := message.At
	if at.IsZero() {
		at = time.Now()
	}
	ts := at.UnixMicro()
	if !message.Exact && ts <= high {
		ts = high + 1
	}
	var thread any
	if message.ThreadTS != 0 {
		thread = message.ThreadTS
	}
	var user, bot, blocks, client, metadata, attachments any
	if message.User != 0 {
		user = message.User
	}
	if message.Bot != "" {
		bot = message.Bot
	}
	if message.Blocks != "" {
		blocks = message.Blocks
	}
	if message.ClientMsgID != "" {
		client = message.ClientMsgID
	}
	if message.Metadata != "" {
		metadata = message.Metadata
	}
	if message.Attachments != "" {
		attachments = message.Attachments
	}
	terms := message.SearchTerms
	if terms == "" {
		terms = searchTerms(message.Text)
	}
	message.Marks |= textMarks(message.Text)
	if _, err := w.exec(`INSERT INTO messages
		(conversation, ts, thread_ts, user, bot, subtype, text, search_terms, blocks, client_msg_id, reply_broadcast, marks, metadata, attachments)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		message.Conversation, ts, thread, user, bot, message.Subtype, message.Text, terms, blocks, client,
		message.Broadcast, message.Marks, metadata, attachments); err != nil {
		return 0, err
	}
	if message.User != 0 && sentKind(message.Subtype) {
		place := int64(0)
		if message.ThreadTS != 0 && message.ThreadTS != ts && !message.Broadcast {
			place = message.ThreadTS
		}
		if err := w.keepSentPlace(message.User, message.Conversation, place, ts); err != nil {
			return 0, err
		}
	}
	// A person's message written now counts on their day; one brought over
	// at its old time, or a bot's, doesn't.
	if message.User != 0 && message.Bot == "" && (!message.Exact || message.Come) && (sentKind(message.Subtype) || message.Subtype == "me_message") {
		if err := w.noteDay(message.User, message.Conversation, use{posted: 1}); err != nil {
			return 0, err
		}
	}
	shown := message.ThreadTS == 0 || message.Broadcast
	if shown && (!latest.Valid || ts > latest.Int64) {
		latest = sql.NullInt64{Int64: ts, Valid: true}
	}
	if _, err := w.exec(`UPDATE conversations SET ts_high = max(ts_high, ?), latest_ts = ? WHERE pk = ?`,
		ts, latest, message.Conversation); err != nil {
		return 0, err
	}
	if message.ThreadTS != 0 {
		if err := w.countReply(message, ts); err != nil {
			return 0, err
		}
	}
	if err := w.noteActivity(message, ts); err != nil {
		return 0, err
	}
	return ts, nil
}

// ErrNoThread is a reply to a message that isn't there or is a reply
// itself: no way of posting makes a thread of one.
var ErrNoThread = errors.New("messenger store: no such thread")

// countReply counts a reply on its thread's parent: how many, who replied
// first to last, and the newest.
func (w *Writer) countReply(message Message, ts int64) error {
	var repliers sql.NullString
	var of sql.NullInt64
	if err := w.row(`SELECT reply_users, thread_ts FROM messages WHERE conversation = ? AND ts = ?`,
		message.Conversation, message.ThreadTS).Scan(&repliers, &of); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoThread
		}
		return err
	}
	if of.Valid && of.Int64 != message.ThreadTS {
		return ErrNoThread
	}
	users := []int64{}
	if repliers.Valid {
		if err := json.Unmarshal([]byte(repliers.String), &users); err != nil {
			return err
		}
	}
	if message.User != 0 && !slices.Contains(users, message.User) {
		users = append(users, message.User)
	}
	encoded, err := json.Marshal(users)
	if err != nil {
		return err
	}
	_, err = w.exec(`UPDATE messages SET thread_ts = ts, reply_count = reply_count + 1, reply_users = ?,
		latest_reply = max(ifnull(latest_reply, 0), ?) WHERE conversation = ? AND ts = ?`,
		string(encoded), ts, message.Conversation, message.ThreadTS)
	return err
}

// searchTerms is what the index holds beside a text's own words, as the
// server's shared search engine reads text.
func searchTerms(text string) string {
	return searchengine.Grams(searchengine.Fold(text))
}
