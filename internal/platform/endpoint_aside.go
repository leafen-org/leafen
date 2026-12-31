package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// An endpoint an administrator shut may be opened again: for a while, or by a
// slip of the switch. It was another opening then, so every screen that had
// left something there (endpoint_keeps.go) lost it — each television of a shop
// asked for its code anew — and the short address it had was gone from it
// (2026-12-30). So the server remembers, for shutKeptFor, when a shut endpoint
// was opened and its short address: opened again within that, it is the opening
// it was, at the name it had while no one else took it, and a browser that asks
// meanwhile is told to put what it has aside (keepsAside). Past it, or once the
// app is removed, it is opened anew, and what browsers have of it goes.
const shutKeptFor = 30 * 24 * time.Hour

// settingEndpointShut begins the names shut endpoints are remembered by
// (platform_settings.go), each with its app's ID and its key after it.
const settingEndpointShut = "endpoint.shut."

func shutSetting(appID, key string) string { return settingEndpointShut + appID + "/" + key }

// endpointShut is a shut endpoint as it is remembered: when it was opened, its
// short address, and when it was shut.
type endpointShut struct {
	Opened string    `json:"opened"`
	Short  string    `json:"short,omitempty"`
	At     time.Time `json:"at"`
}

// shutEndpoint is what is remembered of a shut endpoint; empty for one never
// opened, open now, or shut for longer than it is remembered.
func (service *Service) shutEndpoint(ctx context.Context, appID, key string) (endpointShut, error) {
	said, err := service.platformSetting(ctx, shutSetting(appID, key))
	shut := endpointShut{}
	if err != nil || said == "" {
		return shut, err
	}
	// One that doesn't read is as one that was forgotten.
	if json.Unmarshal([]byte(said), &shut) != nil || appNow().Sub(shut.At) > shutKeptFor {
		return endpointShut{}, nil
	}
	return shut, nil
}

// closeEndpoint shuts one of an app's public endpoints, and remembers it.
func (service *Service) closeEndpoint(ctx context.Context, appID, key, by string) error {
	tx, err := service.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	shut := endpointShut{At: appNow().UTC()}
	err = tx.QueryRowContext(ctx, `DELETE FROM endpoint_open WHERE app_id = ? AND endpoint = ? RETURNING opened_at, short`, appID, key).Scan(&shut.Opened, &shut.Short)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	said, err := json.Marshal(shut)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO platform_settings (key, value, set_by, set_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, set_by = excluded.set_by, set_at = excluded.set_at`,
		shutSetting(appID, key), string(said), by, stamp(shut.At)); err != nil {
		return err
	}
	return tx.Commit()
}

// shortBefore is the short address a shut endpoint had, "" for none, or one it
// can't have any more.
func (service *Service) shortBefore(ctx context.Context, app *installed, key string) (string, error) {
	shut, err := service.shutEndpoint(ctx, app.manifest.ID, key)
	if err != nil || shut.Short == "" {
		return "", err
	}
	if refused, err := service.shortRefused(ctx, app, key, shut.Short); err != nil || refused != "" {
		return "", err
	}
	return shut.Short, nil
}

// putAside says whether what a browser has of an opening of an app's endpoint
// is to wait there: the endpoint is shut and remembered, or its app is paused, but
// for one a catalog revoked. Who asks names the opening, as only a page of it can:
// anyone else is told what they are of an endpoint that never was.
func (service *Service) putAside(ctx context.Context, app *installed, key, opening, was string) (bool, error) {
	if was == "" || app.paused == pausedRevoked {
		return false, nil
	}
	if opening == "" {
		shut, err := service.shutEndpoint(ctx, app.manifest.ID, key)
		if err != nil || shut.Opened == "" {
			return false, err
		}
		opening = openingName(app.manifest.ID, key, shut.Opened)
	}
	return opening == was, nil
}
