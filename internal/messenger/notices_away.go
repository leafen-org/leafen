package messenger

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/store"
)

// A person away from the messenger two weeks or more is told on their
// phones what they missed, once: those who let it (inactive_summary, on by
// default), whose phones hear of notices, who read nothing in the messenger for
// two weeks and have something waiting unread. Told, they aren't told again
// until they have read something since.

const (
	// awayFor is how long one reads nothing before one is told.
	awayFor = 14 * 24 * time.Hour
	// awayLooks is how often the people away are looked for.
	awayLooks = 6 * time.Hour
	// awayNotice names an away notice's item: "a:<user>:<day>".
	awayNotice = "a"
	// prefAwayTold is when one was last told (Unix seconds), kept with
	// one's preferences.
	prefAwayTold = "away_summary_told"
)

// awayWords are the summary's words in the languages the server writes: its
// title, and what waits where it is one and where it is more.
var awayWords = map[string][3]string{
	"en": {"What you missed", "%d unread notification is waiting in the messenger", "%d unread notifications are waiting in the messenger"},
	"ko": {"놓친 활동", "메신저에 읽지 않은 알림이 %d개 있습니다", "메신저에 읽지 않은 알림이 %d개 있습니다"},
}

// tellAway looks for the people away, now and every awayLooks, for as long
// as the file is open.
func (service *Service) tellAway(beside loops) {
	for {
		_ = service.awayTurn(beside.ctx(), time.Now())
		wait := time.NewTimer(awayLooks)
		select {
		case <-wait.C:
		case <-beside.over():
			wait.Stop()
			return
		}
	}
}

// awayTurn queues the summary of each person away who should hear it.
func (service *Service) awayTurn(ctx context.Context, now time.Time) error {
	data := service.Data()
	service.mu.RLock()
	push := service.notices.push
	service.mu.RUnlock()
	if data == nil || push == nil {
		return nil
	}
	// Each person's last read anywhere in the messenger, of those with
	// something to read.
	rows, err := data.DB().QueryContext(ctx, `SELECT u.pk, u.account_id, max(cm.last_read) FROM users AS u
		JOIN conversation_members AS cm ON cm.user = u.pk
		WHERE u.kind = 'person' AND u.deactivated_at IS NULL AND u.account_id != '' AND u.created_at < ?
		GROUP BY u.pk HAVING max(cm.last_read) < ?`, now.Add(-awayFor).Unix(), now.Add(-awayFor).UnixMicro())
	if err != nil {
		return err
	}
	type away struct {
		user     int64
		account  string
		lastRead int64
	}
	people := []away{}
	for rows.Next() {
		one := away{}
		if err := rows.Scan(&one.user, &one.account, &one.lastRead); err != nil {
			rows.Close()
			return err
		}
		people = append(people, one)
	}
	rows.Close()
	items := []delivery.Queued{}
	for _, one := range people {
		prefs, err := data.Prefs(ctx, one.user)
		if err != nil {
			return err
		}
		told, _ := strconv.ParseInt(prefs[prefAwayTold], 10, 64)
		if prefs["inactive_summary"] == "false" || prefs["notify_mobile"] == "false" || told*1_000_000 > one.lastRead {
			continue
		}
		items = append(items, delivery.Queued{ID: fmt.Sprintf("%s:%d:%d", awayNotice, one.user, now.Unix()/86400), Place: Name, UserID: one.account,
			Due: now.UnixMilli()})
	}
	if len(items) == 0 {
		return nil
	}
	return push.Queue(ctx, nil, now.UnixMilli(), items...)
}

// awayPush is an away person's summary, as it falls due: to their phones,
// while something still waits unread; it marks them told.
func (service *Service) awayPush(ctx context.Context, item delivery.Queued, now time.Time) (delivery.Push, bool, error) {
	data := service.Data()
	parts := strings.Split(item.ID, ":")
	user, err := strconv.ParseInt(parts[min(1, len(parts)-1)], 10, 64)
	if data == nil || len(parts) != 3 || err != nil {
		return delivery.Push{}, false, nil
	}
	if away, err := data.TurnedAway(ctx, user); err != nil || away {
		return delivery.Push{}, false, err
	}
	waiting, err := data.UnreadCalls(ctx, user)
	if err != nil || waiting == 0 {
		return delivery.Push{}, false, err
	}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		return writer.SetPref(user, prefAwayTold, strconv.FormatInt(now.Unix(), 10))
	}); err != nil {
		return delivery.Push{}, false, err
	}
	language := "en"
	service.mu.RLock()
	said := service.language
	service.mu.RUnlock()
	if said != nil {
		if tag, err := said(ctx, item.UserID); err == nil {
			language = delivery.WrittenLanguage(tag)
		}
	}
	words, ok := awayWords[language]
	if !ok {
		words = awayWords["en"]
	}
	body := words[2]
	if waiting == 1 {
		body = words[1]
	}
	return delivery.Push{Title: words[0], Body: fmt.Sprintf(body, waiting), URL: Prefix, Tag: "messenger-away", Only: delivery.Phones}, true, nil
}
