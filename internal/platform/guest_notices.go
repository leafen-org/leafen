package platform

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/appengine"
)

// What the app's people are told of what someone with no account did. Anyone
// may have an app tell them so, and a hundred bookings in an hour are one thing
// to look at: such notices are counted apart, so they take nothing of what the
// app tells its people itself, and stand as one until its person opens the app
// — how many there are, and what each says (withFolded). The first is pushed at
// once, and those after it together, guestPushRest later.

const (
	// maxGuestNoticesHour is how many of these an app sends a person in an hour.
	maxGuestNoticesHour = 300
	// guestPushRest is how long a person's device rests between two pushes of an app's guests' notices.
	guestPushRest = 10 * time.Minute
	// guestNotice starts the ID of such a notice, and foldedIn what one that stands in a later one was seen by.
	guestNotice = "guest-"
	foldedIn    = "in "
	// foldMark ends, in the ID of one with others in it, the ID of the first of them all: what each was folded in by (foldsOf).
	foldMark = "."
)

// foldsOf names what stands as one with a notice: the first of them. A notice
// is folded once, by that name, as the next comes; folded in the next itself,
// every one before it was written anew each time, thousands for a person who
// had not looked in a week.
func foldsOf(notice string) string {
	first, _, _ := strings.Cut(notice, foldMark)
	return first
}

type guestsTell struct{}

// guestNotifier is leafen_notify in a guest's run.
func (service *Service) guestNotifier(run performance) appengine.HostFunc {
	tells := service.notifier(run.app, run.person)
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		return tells(context.WithValue(ctx, guestsTell{}, true), payload)
	}
}

// byGuestsRun says a notice is asked for by a guest's run.
func byGuestsRun(ctx context.Context) bool { return ctx.Value(guestsTell{}) != nil }

// tellOfGuest keeps a notice of a guest's for someone the app is open to, in
// place of the one before that they haven't seen.
func (service *Service) tellOfGuest(ctx context.Context, appID, userID string, asked noticeRequest, now time.Time) (why string, err error) {
	// One at a time for each: two at once would stand beside each other.
	service.guestTells.Lock()
	defer service.guestTells.Unlock()
	db, sent := service.records(), 0
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM notices WHERE app_id = ? AND user_id = ? AND at >= ? AND at <= ? AND substr(id, 1, ?) = ?`,
		appID, userID, stamp(now.Add(-time.Hour)), yetToCome(now), len(guestNotice), guestNotice).Scan(&sent); err != nil {
		return "", err
	}
	if sent >= maxGuestNoticesHour {
		return "too_many", nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	notice, whose := guestNotice+rand.Text(), appID+"\x00"+userID
	before, err := service.guestTells.standing(ctx, tx, whose, appID, userID)
	if err != nil {
		return "", err
	}
	if before != "" {
		notice = foldsOf(before) + foldMark + rand.Text()
		if _, err := tx.ExecContext(ctx, `UPDATE notices SET seen_at = ? WHERE id = ?`, foldedIn+foldsOf(before), before); err != nil {
			return "", err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO notices (id, app_id, user_id, title, text, open, at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		notice, appID, userID, oneLine(asked.Title), strings.TrimSpace(asked.Text), asked.Open, stamp(now)); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	service.guestTells.last[whose] = notice
	service.queuePush(ctx, notice, userID, service.guestTells.due(whose, now))
	return "", nil
}

// noticeSaid is a notice as its person is shown it: its words, and the place in
// the app it opens.
type noticeSaid struct{ title, text, open string }

const (
	// foldedShown is how many of the notices that stand as one are said each on
	// a line, the latest first, and foldedLine how long a line is: together no
	// longer than one notice's text.
	foldedShown = 7
	foldedLine  = 70
)

var foldedSays, foldedMore = worded{"%d notices", "알림 %d개"}, worded{"%d more", "외 %d개"}

// withFolded is a notice as it reads with those before it that stand in it. One
// that stands for others says how many there are, and what each says on a line
// of its own: the latest's title over them all read as if every one had been
// that, seven bookings and a cancellation as eight cancelled. It opens where
// they all do, or else the app's own page.
func (service *Service) withFolded(ctx context.Context, appID, userID, language, notice string, said noticeSaid) noticeSaid {
	if !strings.HasPrefix(notice, guestNotice) {
		return said
	}
	in, count, opens := []any{appID, userID, foldedIn + foldsOf(notice), notice}, 0, 0
	const which = ` FROM notices WHERE app_id = ? AND user_id = ? AND (seen_at = ? OR id = ?)`
	// dropped read: unread, the notice is told alone
	if service.records().QueryRowContext(ctx, `SELECT COUNT(*), COUNT(DISTINCT open)`+which, in...).Scan(&count, &opens) != nil || count < 2 {
		return said
	}
	rows, err := service.records().QueryContext(ctx, `SELECT title, text`+which+` ORDER BY rowid DESC LIMIT ?`, append(in, foldedShown)...)
	if err != nil {
		return said
	}
	defer rows.Close()
	lines := []string{}
	for rows.Next() {
		title, text := "", ""
		if rows.Scan(&title, &text) != nil {
			return said
		}
		if text = oneLine(text); text != "" {
			title += ": " + text
		}
		lines = append(lines, cutTo(title, foldedLine))
	}
	if rows.Err() != nil {
		return said
	}
	if count > len(lines) {
		lines = append(lines, foldedMore.with(language, count-len(lines)))
	}
	if opens > 1 {
		said.open = ""
	}
	return noticeSaid{title: foldedSays.with(language, count), text: strings.Join(lines, "\n"), open: said.open}
}

// guestTells holds the guests' notices to one at a time, and when each person's
// devices may hear the next of each app's.
type guestTells struct {
	sync.Mutex
	next map[string]guestPush
	// last is the latest notice of each app's to each person since the server began: the one that stands, unless it was seen.
	last map[string]string
}

// standing is the notice that stands for an app's guests to a person unseen,
// "" for none. The caller holds the lock. It is looked for among all of them
// once, as the server's first of them comes: after that it is the last told.
func (tells *guestTells) standing(ctx context.Context, tx *sql.Tx, whose, appID, userID string) (notice string, err error) {
	if tells.last == nil {
		tells.last = map[string]string{}
	}
	if last := tells.last[whose]; last != "" {
		seen := ""
		err = tx.QueryRowContext(ctx, `SELECT seen_at FROM notices WHERE id = ?`, last).Scan(&seen)
		if err == nil && seen == "" {
			return last, nil
		}
		// One not there went with its app or its days, or another server's data came in its place.
		if err == nil || !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	}
	err = tx.QueryRowContext(ctx, `SELECT id FROM notices WHERE app_id = ? AND user_id = ? AND seen_at = '' AND substr(id, 1, ?) = ?`,
		appID, userID, len(guestNotice), guestNotice).Scan(&notice)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return notice, err
}

type guestPush struct {
	// at is when the next push may go, and waits says one goes then.
	at    time.Time
	waits bool
}

// due is when a push goes: at once, or with what else comes till the device
// has rested. The caller holds the lock.
func (tells *guestTells) due(whose string, now time.Time) time.Time {
	if tells.next == nil {
		tells.next = map[string]guestPush{}
	}
	for each, held := range tells.next {
		if now.Sub(held.at) > guestPushRest {
			delete(tells.next, each)
		}
	}
	held := tells.next[whose]
	if held.waits && !now.Before(held.at) {
		held = guestPush{at: held.at.Add(guestPushRest)}
	}
	if now.Before(held.at) {
		held.waits = true
		tells.next[whose] = held
		return held.at
	}
	tells.next[whose] = guestPush{at: now.Add(guestPushRest)}
	return now
}
