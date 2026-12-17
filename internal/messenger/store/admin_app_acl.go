package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// stepAdminAppACL keeps who an organization's administrators let use an app
// and in which channels (Slack's admin.apps.permissions.*): everyone, the
// people and user groups named, everyone but those, or no one; in all
// channels, the ones named, or all but those.
const stepAdminAppACL = `
CREATE TABLE admin_app_acl (
	app TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
	org TEXT NOT NULL,
	kind TEXT NOT NULL CHECK (kind IN ('everyone', 'named_entities', 'named_entities_exclude', 'no_one')),
	users TEXT NOT NULL DEFAULT '[]',
	usergroups TEXT NOT NULL DEFAULT '[]',
	channel_mode TEXT NOT NULL DEFAULT 'all_channels' CHECK (channel_mode IN ('all_channels', 'specific_channels', 'all_channels_except', 'no_one')),
	channels TEXT NOT NULL DEFAULT '[]',
	PRIMARY KEY (app, org)
) STRICT, WITHOUT ROWID;
`

// AdminAppACL is who may use an app and where ("" Kind: none set).
type AdminAppACL struct {
	Kind, ChannelMode           string
	Users, Usergroups, Channels []string
}

func (store *Store) AdminAppACLOf(ctx context.Context, app, org string) (AdminAppACL, error) {
	acl := AdminAppACL{}
	var users, groups, channels string
	err := store.db.QueryRowContext(ctx, `SELECT kind, users, usergroups, channel_mode, channels FROM admin_app_acl WHERE app = ? AND org = ?`, app, org).
		Scan(&acl.Kind, &users, &groups, &acl.ChannelMode, &channels)
	if errors.Is(err, sql.ErrNoRows) {
		return acl, nil
	}
	if err != nil {
		return acl, err
	}
	_ = json.Unmarshal([]byte(users), &acl.Users)
	_ = json.Unmarshal([]byte(groups), &acl.Usergroups)
	_ = json.Unmarshal([]byte(channels), &acl.Channels)
	return acl, nil
}

func (w *Writer) SetAdminAppACL(app, org string, acl AdminAppACL) error {
	users, _ := json.Marshal(acl.Users)
	groups, _ := json.Marshal(acl.Usergroups)
	channels, _ := json.Marshal(acl.Channels)
	_, err := w.exec(`INSERT INTO admin_app_acl (app, org, kind, users, usergroups, channel_mode, channels) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (app, org) DO UPDATE SET kind = excluded.kind, users = excluded.users, usergroups = excluded.usergroups,
			channel_mode = excluded.channel_mode, channels = excluded.channels`,
		app, org, acl.Kind, string(users), string(groups), acl.ChannelMode, string(channels))
	return err
}
