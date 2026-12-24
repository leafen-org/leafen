package platform

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// What the administrator sets for every app on the platform at once, each a
// value under a name of its own here, so another needs no table: a number as
// its digits, a switch as "on".
const (
	// settingMailsADay is how many mails the server sends for all its apps in a day (mailsADay unset).
	settingMailsADay = "mail.per_day"
	// settingContactName and settingContact are whom people with no account
	// are told the server is, and where they reach it: a mail's answers go there.
	settingContactName = "contact.name"
	settingContact     = "contact.address"
	// settingOutsideClosed is the switch that shuts every app's ways out of Leafen at once.
	settingOutsideClosed = "outside.closed"
)

// platformSetting is a value the administrator set for every app, "" for one they didn't.
func (service *Service) platformSetting(ctx context.Context, key string) (string, error) {
	value := ""
	err := service.records().QueryRowContext(ctx, `SELECT value FROM platform_settings WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

// setPlatformSetting keeps a value for every app, and with "" lets go of it.
func (service *Service) setPlatformSetting(ctx context.Context, key, value, by string) error {
	if value == "" {
		_, err := service.records().ExecContext(ctx, `DELETE FROM platform_settings WHERE key = ?`, key)
		return err
	}
	_, err := service.records().ExecContext(ctx, `INSERT INTO platform_settings (key, value, set_by, set_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, set_by = excluded.set_by, set_at = excluded.set_at`, key, value, by, stamp(time.Now()))
	return err
}
