package platform

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

// How many mails apps send, and whom they no longer send any. A day is the
// last 24 hours, as the mail services that take so many a day count one: the
// server has its number for all apps together, which its administrator
// raises; one app half of it, so another's still goes; and what people with
// no account set going half of the app's, so they can't use up what its own
// people send. One address is sent a few a day of those. The server's own
// mail counts for none of it.
//
// An address is counted and stopped by a digest of it made with a key of the
// server's own, kept sealed as an app's secrets are: whoever gets hold of
// platform.db alone can't try addresses against it.

const (
	mailDay = 24 * time.Hour
	// mailNamesKept is how long the name of a mail a run may ask for again is
	// kept: what an app does behind its people is tried again for at most 30 days.
	mailNamesKept = 31 * 24 * time.Hour
	// settingMailKey is the key addresses are digested with, sealed.
	settingMailKey = "mail.key"
	// mostMailsADay bounds what the administrator may raise the day's number to.
	mostMailsADay = 100_000
	// mailUnsent begins the mail column of one that never went: it doesn't count.
	mailUnsent = "-"
)

// mailKey is the server's key for the apps' mail, made the first time it is
// needed. One that no longer opens — the server's own key lost for good — is
// made anew, and with it who stopped an app's mail is forgotten, as no one
// can tell any more whom the digests were of.
func (service *Service) mailKey(ctx context.Context) ([]byte, error) {
	service.mails.mu.Lock()
	defer service.mails.mu.Unlock()
	if service.mails.key != nil {
		return service.mails.key, nil
	}
	if service.checks.Seal == nil || service.checks.Unseal == nil {
		return nil, errors.New("this server can't keep secrets for apps")
	}
	sealed, err := service.platformSetting(ctx, settingMailKey)
	if err != nil {
		return nil, err
	}
	if sealed != "" {
		if plain, err := service.checks.Unseal(sealed); err == nil {
			if key, err := hex.DecodeString(plain); err == nil && len(key) == sha256.Size {
				service.mails.key = key
				return key, nil
			}
		}
	}
	key := make([]byte, sha256.Size)
	_, _ = rand.Read(key)
	if sealed, err = service.checks.Seal(hex.EncodeToString(key)); err != nil {
		return nil, err
	}
	if err := service.setPlatformSetting(ctx, settingMailKey, sealed, ""); err != nil {
		return nil, err
	}
	service.mails.key = key
	return key, nil
}

// keyed is a digest made with the key, of what it is for and its parts.
func keyed(key []byte, parts ...string) string {
	digest := hmac.New(sha256.New, key)
	for _, part := range parts {
		digest.Write([]byte(strconv.Itoa(len(part)) + ":" + part))
	}
	return hex.EncodeToString(digest.Sum(nil)[:16])
}

// addressKey is a mail address as it is counted and stopped by, whatever its case.
func addressKey(key []byte, address string) string {
	return keyed(key, "address", strings.ToLower(strings.TrimSpace(address)))
}

// mailsPerDay is how many mails the server sends for all its apps in a day.
func (service *Service) mailsPerDay(ctx context.Context) (int, error) {
	set, err := service.platformSetting(ctx, settingMailsADay)
	if err != nil || set == "" {
		return mailsADay, err
	}
	number, err := strconv.Atoi(set)
	if err != nil || number < 0 || number > mostMailsADay {
		return mailsADay, nil
	}
	return number, nil
}

// mailRoom refuses one mail more where the day has had enough of them:
// too_many, with when there is room again.
func (service *Service) mailRoom(ctx context.Context, appID, address string, guest bool, now time.Time) error {
	perDay, err := service.mailsPerDay(ctx)
	if err != nil {
		return err
	}
	type limit struct {
		most  int
		where string
		args  []any
		why   string
	}
	limits := []limit{
		{perDay, ``, nil, "the server sent as many mails for its apps today as its administrator lets it"},
		{(perDay + 1) / 2, ` AND app_id = ?`, []any{appID}, "the app sent as many mails today as one app may, half of what the server sends for all"},
	}
	if guest {
		limits = append(limits,
			limit{(perDay + 3) / 4, ` AND app_id = ? AND guest = 1`, []any{appID}, "people with no account had the app send as many mails today as they may"},
			limit{guestMailsADay, ` AND address_key = ? AND guest = 1`, []any{address}, "this address was sent as many mails today as people with no account may have one sent"})
	}
	db, from := service.records(), stamp(now.Add(-mailDay))
	for _, each := range limits {
		where := `FROM app_mails WHERE at > ? AND substr(mail, 1, 1) <> '` + mailUnsent + `'` + each.where
		args, count := append([]any{from}, each.args...), 0
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) `+where, args...).Scan(&count); err != nil {
			return err
		}
		if count < each.most {
			continue
		}
		no := saysNo(reasonTooMany, "%s", each.why)
		no.RetryAfter = int(mailDay / time.Second)
		if each.most > 0 {
			// There is room once those past it but one are a day old.
			oldest := ""
			if err := db.QueryRowContext(ctx, `SELECT at `+where+` ORDER BY at LIMIT 1 OFFSET ?`, append(args, count-each.most)...).Scan(&oldest); err != nil {
				return err
			}
			if at, err := time.Parse(time.RFC3339, oldest); err == nil {
				no.RetryAfter = max(int(at.Add(mailDay).Sub(now)/time.Second)+1, 1)
			}
		}
		return no
	}
	return nil
}

// tidyMails lets go of the mails whose day is over, a piece at a time: what
// is left of one is its time and whom it was to, as digests. Of one a run may
// ask for again its name stays, and nothing that says whom it was to.
func (service *Service) tidyMails(ctx context.Context, now time.Time) (int64, error) {
	db, day := service.records(), stamp(now.Add(-mailDay))
	waits := `id NOT IN (SELECT notification_id FROM ` + mailOutbox + ` WHERE status IN ('pending', 'claimed'))`
	if err := deleteOnePiece(ctx, db, "app_mails", `at < ? AND once = '' AND `+waits, day); err != nil {
		return -1, err
	}
	if err := deleteOnePiece(ctx, db, "app_mails", `at < ? AND `+waits, stamp(now.Add(-mailNamesKept))); err != nil {
		return -1, err
	}
	_, err := db.ExecContext(ctx, `UPDATE app_mails SET address_key = '', user_id = '' WHERE rowid IN (SELECT rowid FROM app_mails
		WHERE at < ? AND (address_key <> '' OR user_id <> '') AND `+waits+` LIMIT ?)`, day, deletePiece)
	return -1, err
}

// mailsToday is how many mails the server sent for its apps in the last day.
func (service *Service) mailsToday(ctx context.Context, now time.Time) (int, error) {
	count := 0
	err := service.records().QueryRowContext(ctx, `SELECT COUNT(*) FROM app_mails WHERE at > ? AND substr(mail, 1, 1) <> '`+mailUnsent+`'`,
		stamp(now.Add(-mailDay))).Scan(&count)
	return count, err
}
