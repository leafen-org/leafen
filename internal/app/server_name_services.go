package app

import (
	"context"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// The server's name as the services beside the documents read and write it
// (account.Checks.ServerName, RenameServer): one name for the whole server,
// which the messenger calls its organization and the drive and the office
// theirs, kept in Server admin's server name alone — a service's own place
// for its organization's name writes it there, so no screen calls the server
// one thing and another screen another.

// serviceServerName is what the server is called, as a person reading
// language reads it: the name its administrators gave it (given), else its
// alias in Korean or English (serverDisplayNameIn).
func serviceServerName(app core.App, language string) (string, bool, error) {
	settings, err := loadAdministratorSettings(app)
	if err != nil {
		return "", false, err
	}
	if settings.ServerName != "" {
		return settings.ServerName, true, nil
	}
	return serverDisplayNameIn(language, "", settings.ServerAlias), false, nil
}

// renameServerForService names the server for the person a service's
// request is, its administrator alone, as Server admin's server name does:
// the settings' next revision, and its line in the server's audit log.
func renameServerForService(ctx context.Context, app core.App, name string) error {
	identity, ok := account.FromContext(ctx)
	if !ok {
		return account.ErrNotServerAdministrator
	}
	if administrator, err := isAdministrator(app, identity.UserID); err != nil {
		return err
	} else if !administrator {
		return account.ErrNotServerAdministrator
	}
	name, err := normalizeServerName(name)
	if err != nil {
		return account.ErrServerNameInvalid
	}
	return app.RunInTransaction(func(txApp core.App) error {
		current, err := loadAdministratorSettings(txApp)
		if err != nil || current.ServerName == name {
			return err
		}
		next := current
		next.ServerName = name
		at := time.Now().UnixMilli()
		result, err := txApp.DB().NewQuery(`UPDATE {{leafen_server_settings}} SET [[server_name]] = {:name},
			[[revision]] = [[revision]] + 1, [[updated_at]] = {:at} WHERE [[id]] = 'default' AND [[revision]] = {:revision}`).
			WithContext(ctx).Bind(map[string]any{"name": name, "at": at, "revision": current.Revision}).Execute()
		if err != nil {
			return err
		}
		if changed, err := result.RowsAffected(); err != nil {
			return err
		} else if changed != 1 {
			return errors.New("the server settings changed while the server was renamed")
		}
		_, err = recordServerSettingsAudit(txApp, identity.UserID, current.Revision+1, current, next, at)
		return err
	})
}
