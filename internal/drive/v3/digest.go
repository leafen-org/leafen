package v3

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"leafen.org/leafen/internal/countwords"
	"leafen.org/leafen/internal/delivery"
)

// The digest of files shared with someone who has been away, mailed to a person
// who hasn't used the drive for a week and has more than one file shared with
// them lately that they never opened. It goes once for what waited, again only
// for files shared since, and not at all to who turned it off in the drive's
// settings.

const (
	digestAway   = 7 * 24 * time.Hour
	digestRecent = 30 * 24 * time.Hour
	digestFiles  = 2 // how many files are worth a mail
	digestShown  = 5
	// digestCounted is how many it looks at to say how many wait.
	digestCounted = 500
	digestID      = "digest:"
	dayLayout     = "2006-01-02"
)

// unopened selects the files, as k and f, shared lately with a person that
// they never opened. It takes the person and the time since when.
const unopened = ` FROM file_user_state k INDEXED BY file_user_state_shared CROSS JOIN files f ON f.id = k.file_id
	WHERE k.user_id = ? AND k.shared_with_me_time > ? AND k.viewed_by_me_time IS NULL AND k.removed = 0 AND k.spam_time IS NULL
	AND f.trashed = 0 AND f.owner_id IS NOT k.user_id`

// seenToday keeps the day a person last used the drive, written once a day.
func (api *API) seenToday(ctx context.Context, userID, last string) {
	if today := time.Now().UTC().Format(dayLayout); last != today {
		_, _ = api.store.DB().ExecContext(ctx, `UPDATE members SET seen_day = ? WHERE user_id = ?`, today, userID)
	}
}

// queueDigests queues the mail of each person who has been away a week and
// has files waiting; the hourly upkeep's.
func (api *API) queueDigests(ctx context.Context, now time.Time) error {
	api.delivery.mutex.Lock()
	mail := api.delivery.mail
	api.delivery.mutex.Unlock()
	if mail == nil {
		return nil
	}
	db := api.store.DB()
	away := now.Add(-digestAway).UTC().Format(dayLayout)
	people, err := idsOf(ctx, db, `SELECT m.user_id FROM members m LEFT JOIN user_settings s ON s.user_id = m.user_id
		WHERE m.seen_day <> '' AND m.seen_day <= ? AND m.digest_day <= ? AND COALESCE(s.notify_digest, 1) = 1`, away, away)
	if err != nil {
		return err
	}
	for _, person := range people {
		since, err := api.digestSince(ctx, person, now)
		if err != nil {
			return err
		}
		var count int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT 1`+unopened+` LIMIT ?)`, person, since, digestFiles).Scan(&count); err != nil {
			return err
		}
		if count < digestFiles {
			continue
		}
		at := now.UnixMilli()
		if err := mail.Queue(ctx, nil, at, delivery.Queued{ID: digestID + person + ":" + since, Place: "drive-digest", UserID: person, Due: at}); err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, `UPDATE members SET digest_day = ? WHERE user_id = ?`, now.UTC().Format(dayLayout), person); err != nil {
			return err
		}
	}
	return nil
}

// digestSince is the time a person's digest tells of files from: the last
// one's, or a month ago.
func (api *API) digestSince(ctx context.Context, person string, now time.Time) (string, error) {
	var last string
	if err := api.store.DB().QueryRowContext(ctx, `SELECT digest_day FROM members WHERE user_id = ?`, person).Scan(&last); err != nil {
		return "", err
	}
	return max(last, now.Add(-digestRecent).UTC().Format(timeLayout)), nil
}

var digestWords = map[string]map[string]string{
	delivery.Korean: {
		"subject": "나와 공유된 파일 %d개를 아직 열어 보지 않았습니다", "by": "%s님이 공유함 · %s", "more": "외 %d개", "open": "활동 더 보기",
		"subjectOver": "나와 공유된 파일 %d개 이상을 아직 열어 보지 않았습니다", "moreOver": "외 %d개 이상",
		"foot": "드라이브 알림 설정", "off": "이 메일은 드라이브 설정의 알림에서 끌 수 있습니다.", "day": "2006. 1. 2.",
	},
	delivery.English: {
		"subject": "You haven’t opened %d files shared with you", "by": "Shared by %s · %s", "more": "and %d more", "open": "See more activity",
		"subjectOver": "You haven’t opened %d+ files shared with you", "moreOver": "and %d+ more",
		"foot": "Drive notification settings", "off": "You can turn this mail off in the drive’s settings, under Notifications.", "day": "January 2, 2006",
	},
}

// digest writes the mail of files still waiting as it goes: none, if the
// person opened them meanwhile or turned it off.
func (api *API) digest(ctx context.Context, userID string, item delivery.Queued) (delivery.Letter, error) {
	gone := delivery.Letter{Skip: map[string]string{item.ID: "gone"}}
	db := api.store.DB()
	since := strings.TrimPrefix(item.ID, digestID+userID+":")
	var wanted bool
	err := db.QueryRowContext(ctx, `SELECT COALESCE(s.notify_digest, 1) FROM members m LEFT JOIN user_settings s ON s.user_id = m.user_id WHERE m.user_id = ?`,
		userID).Scan(&wanted)
	if err == sql.ErrNoRows || err == nil && !wanted {
		return gone, nil
	}
	if err != nil {
		return delivery.Letter{}, err
	}
	// One more than it counts says there are more than it says: "500 or more".
	ids, err := idsOf(ctx, db, `SELECT f.id`+unopened+` ORDER BY k.shared_with_me_time DESC LIMIT ?`, userID, since, digestCounted+1)
	if err != nil {
		return delivery.Letter{}, err
	}
	over := len(ids) > digestCounted
	ids = ids[:min(len(ids), digestCounted)]
	person := member{}
	person.UserID = userID
	if err := db.QueryRowContext(ctx, `SELECT organization_id, root_folder_id FROM members WHERE user_id = ?`, userID).
		Scan(&person.organizationID, &person.rootFolderID); err != nil {
		return delivery.Letter{}, err
	}
	// Only what they may still open is told of.
	found, err := items(ctx, db, person, ids)
	if err != nil {
		return delivery.Letter{}, err
	}
	var files []*file
	held := api.rolesOf(db, person)
	for _, item := range found {
		role, err := held.of(ctx, item)
		if err != nil {
			return delivery.Letter{}, err
		}
		if role != "" {
			files = append(files, item)
		}
	}
	if len(files) < digestFiles {
		return gone, nil
	}
	language := api.languageOf(ctx, userID)
	words, origin := digestWords[language], api.linkOrigin()
	var plain strings.Builder
	for _, one := range files[:min(digestShown, len(files))] {
		plain.WriteString(one.Name + "\r\n")
		var who string
		_ = db.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(display_name, ''), email_address) FROM members WHERE user_id = ?`, one.Owner.String).Scan(&who)
		if at, err := time.Parse(timeLayout, one.SharedAt.String); err == nil && who != "" {
			plain.WriteString("  " + fmt.Sprintf(words["by"], who, at.Format(words["day"])) + "\r\n")
		}
		if origin != "" {
			link := "/drive/file/d/" + one.ID + "/view"
			if one.isFolder() {
				link = "/drive/folders/" + one.ID
			}
			plain.WriteString("  " + origin + link + "\r\n")
		}
	}
	more, subject := words["more"], words["subject"]
	if over {
		more, subject = words["moreOver"], words["subjectOver"]
	}
	if len(files) > digestShown {
		plain.WriteString(fmt.Sprintf(more, len(files)-digestShown) + "\r\n")
	}
	mail := delivery.Mail{Subject: countwords.Sprintf(subject, len(files)), Plain: plain.String(), Language: language, Origin: origin, FootNote: words["off"]}
	if origin != "" {
		mail.Action = delivery.MailAction{Label: words["open"], URL: origin + "/drive/activity"}
		mail.FootLinks = []delivery.MailAction{{Label: words["foot"], URL: origin + "/drive/settings?tab=notifications"}}
	}
	return delivery.Letter{Write: func(context.Context) (delivery.Mail, error) { return mail, nil }}, nil
}

// linkOrigin is the server's address the drive's mail links go by, "" where
// it has none a reader elsewhere could open.
func (api *API) linkOrigin() string {
	api.delivery.mutex.Lock()
	defer api.delivery.mutex.Unlock()
	if api.delivery.server == nil {
		return ""
	}
	return api.delivery.server.LinkOrigin()
}
