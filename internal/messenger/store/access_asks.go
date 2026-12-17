package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

// UserOfAccount is a Leafen account's user, ErrNotFound for an account that
// never came into the messenger.
func (store *Store) UserOfAccount(ctx context.Context, account string) (User, error) {
	user := User{}
	err := store.db.QueryRowContext(ctx, `SELECT pk, id FROM users WHERE account_id = ?`, account).Scan(&user.PK, &user.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return user, ErrNotFound
	}
	return user, err
}

// ServiceBot is the bot of an organization that speaks for one of the
// server's other services (the pages', the drive's) — its requests for
// access told to whoever may grant them —, going by name; made the first
// time it is asked for, the same one after.
func (w *Writer) ServiceBot(org, service, name string, at time.Time) (User, error) {
	user := User{ID: ServiceBotID(org, service)}
	err := w.row(`SELECT pk FROM users WHERE id = ?`, user.ID).Scan(&user.PK)
	if err == nil || !errors.Is(err, sql.ErrNoRows) {
		return user, err
	}
	user.PK, err = w.NewBot(user.ID, org, name, at)
	return user, err
}

// ServiceBots are the services that have bots (ServiceBot), by the name
// each goes by: the workspace's people list them, as an app's bot.
var ServiceBots = []string{"pages", "drive"}

// ServiceBotID is the ID of an organization's bot for a service, the same
// each time.
func ServiceBotID(org, service string) string {
	digest := sha256.Sum256([]byte("service-bot\x00" + org + "\x00" + service))
	return "U" + strings.ToUpper(hex.EncodeToString(digest[:6]))
}

// IsServiceBot says whether a user is an organization's bot for a service.
func IsServiceBot(org, id string) bool {
	for _, service := range ServiceBots {
		if ServiceBotID(org, service) == id {
			return true
		}
	}
	return false
}
