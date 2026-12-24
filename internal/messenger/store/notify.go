package store

import (
	"context"
	"database/sql"
	"time"
)

// stepNoticesByConversation keeps what a person set apart for one
// conversation of how they hear of it: whether their computers and their
// phones do (NULL as their own settings say), what their phones hear of
// (NotifyApart's MobileLevel), whether every new message counts on its
// badge, whether what calls on everyone there calls on them, and whether they
// follow every thread in it — those who do found by an index of their own, so
// a reply elsewhere reads nobody.
const stepNoticesByConversation = `
ALTER TABLE conversation_members ADD COLUMN desktop_push INTEGER;
ALTER TABLE conversation_members ADD COLUMN mobile_push INTEGER;
ALTER TABLE conversation_members ADD COLUMN mobile_level TEXT NOT NULL DEFAULT '' CHECK (mobile_level IN ('', 'same', 'all', 'mentions'));
ALTER TABLE conversation_members ADD COLUMN badge_all INTEGER NOT NULL DEFAULT 0;
ALTER TABLE conversation_members ADD COLUMN broadcasts INTEGER NOT NULL DEFAULT 1;
ALTER TABLE conversation_members ADD COLUMN follow_threads INTEGER NOT NULL DEFAULT 0;
CREATE INDEX conversation_members_followers ON conversation_members(conversation, user) WHERE follow_threads = 1;
`

// NotifyPref is how a person hears of one conversation, as the channel's
// notification menu sets it: Notify "default" (as their global setting), "all"
// (every new post), "mentions" or "nothing"; MutedUntil 0 when not muted, 1
// when muted until they unmute it, else the unix second a short mute ends.
type NotifyPref struct {
	Conversation int64
	ID           string
	Notify       string
	MutedUntil   int64
	NotifyApart
}

// NotifyApart is what is set for one conversation apart from the person's
// own settings: whether their computers and their phones hear of it (not
// Valid: as those say); what their phones hear of — "" as their own settings
// say, "same" as their computers there, "all" or "mentions" —; whether its
// badge counts every new message; whether @channel, @here and @everyone call
// on them; whether they follow every thread in it.
type NotifyApart struct {
	DesktopPush, MobilePush sql.NullBool
	MobileLevel             string
	BadgeAll, Broadcasts    bool
	FollowThreads           bool
}

// notifyApart are its columns, as scan reads them.
const notifyApart = `cm.desktop_push, cm.mobile_push, cm.mobile_level, cm.badge_all, cm.broadcasts, cm.follow_threads`

func (apart *NotifyApart) scan() []any {
	return []any{&apart.DesktopPush, &apart.MobilePush, &apart.MobileLevel, &apart.BadgeAll, &apart.Broadcasts, &apart.FollowThreads}
}

// Muted says whether a pref mutes its conversation at a time.
func (pref NotifyPref) Muted(now time.Time) bool {
	return pref.MutedUntil == 1 || pref.MutedUntil > now.Unix()
}

// mutedNow is the SQL for a membership muted at ?: always, or until later.
const mutedNow = `(cm.muted = 1 OR cm.muted > ?)`

// SetNotify keeps how a person hears of a conversation they are in: notify
// as NotifyPref's, or "" to keep it; muted as MutedUntil, or -1 to keep it.
// Choosing what to hear of starts over what goes with it — phones apart from
// computers, the badge, what calls on everyone and every thread —, but not
// which kinds of device hear.
func (w *Writer) SetNotify(conversation, user int64, notify string, muted int64) error {
	return w.setMembership(`notify = CASE WHEN ?1 = '' THEN notify ELSE ?1 END,
		mobile_level = CASE WHEN ?1 = '' THEN mobile_level ELSE '' END, badge_all = CASE WHEN ?1 = '' THEN badge_all ELSE 0 END,
		broadcasts = CASE WHEN ?1 = '' THEN broadcasts ELSE 1 END, follow_threads = CASE WHEN ?1 = '' THEN follow_threads ELSE 0 END,
		muted = CASE WHEN ?2 < 0 THEN muted ELSE ?2 END WHERE conversation = ?3 AND user = ?4`, notify, muted, conversation, user)
}

// SetNotifyApart keeps what is set for one conversation a person is in apart
// from their own settings.
func (w *Writer) SetNotifyApart(conversation, user int64, apart NotifyApart) error {
	return w.setMembership(`desktop_push = ?, mobile_push = ?, mobile_level = ?, badge_all = ?, broadcasts = ?, follow_threads = ?
		WHERE conversation = ? AND user = ?`, apart.DesktopPush, apart.MobilePush, apart.MobileLevel, apart.BadgeAll, apart.Broadcasts, apart.FollowThreads, conversation, user)
}

func (w *Writer) setMembership(change string, args ...any) error {
	result, err := w.exec(`UPDATE conversation_members SET `+change, args...)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		return ErrNotFound
	}
	return nil
}

// NotifyApart reads what is set for one conversation a person is in apart
// from their own settings.
func (w *Writer) NotifyApart(conversation, user int64) (NotifyApart, error) {
	apart := NotifyApart{}
	err := w.row(`SELECT `+notifyApart+` FROM conversation_members AS cm WHERE cm.conversation = ? AND cm.user = ?`,
		conversation, user).Scan(apart.scan()...)
	if err == sql.ErrNoRows {
		return apart, ErrNotFound
	}
	return apart, err
}

// NotifyPrefs are the conversations a person hears of otherwise than by
// default: set to something, muted, or with something set apart.
func (store *Store) NotifyPrefs(ctx context.Context, user int64) ([]NotifyPref, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT cm.conversation, c.id, cm.notify, cm.muted, `+notifyApart+`
		FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation
		WHERE cm.user = ? AND (cm.notify != 'default' OR cm.muted != 0 OR cm.desktop_push IS NOT NULL OR cm.mobile_push IS NOT NULL
			OR cm.mobile_level != '' OR cm.badge_all = 1 OR cm.broadcasts = 0 OR cm.follow_threads = 1)`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	prefs := []NotifyPref{}
	for rows.Next() {
		pref := NotifyPref{}
		if err := rows.Scan(append([]any{&pref.Conversation, &pref.ID, &pref.Notify, &pref.MutedUntil}, pref.scan()...)...); err != nil {
			return nil, err
		}
		prefs = append(prefs, pref)
	}
	return prefs, rows.Err()
}
