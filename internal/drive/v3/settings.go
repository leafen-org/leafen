package v3

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// A person's drive settings are a resource of Leafen's own, as the Drive API
// has none; contracts/drive-settings-wire.json writes what settings.get answers
// and what settings.update takes.

// documentStylesMost is the most a person's document styles take, written.
const documentStylesMost = 16 << 10

var settingChoices = map[string]map[string]bool{
	"start_page": {"home": true, "my-drive": true},
	"appearance": {"light": true, "dark": true, "system": true},
	"density":    {"comfortable": true, "cozy": true, "compact": true},
	"open_pdfs":  {"new-tab": true, "preview": true},
}

// getSettings answers settings.get, and settings.update with what it left.
func (api *API) getSettings(response http.ResponseWriter, request *http.Request, person member) {
	resource, err := api.readSettings(request, person)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "*"
	}
	writeFields(response, fields, resource)
}

func (api *API) readSettings(request *http.Request, person member) (settingsWire, error) {
	var startPage, appearance, density, openPdfs string
	var workspaces, hoverCards, sounds, suggestions, foldersFirst, browser, mail, digest, views bool
	var hangul sql.NullBool
	var styles string
	var office sql.NullString
	ctx := request.Context()
	err := api.store.DB().QueryRowContext(ctx, `SELECT start_page, appearance, density, open_pdfs,
		show_workspaces, hover_cards, sounds, sharing_suggestions, folders_first, notify_browser, notify_email, notify_digest, hangul_files, show_view_history,
		document_styles, office_view
		FROM user_settings WHERE user_id = ?`,
		person.UserID).Scan(&startPage, &appearance, &density, &openPdfs, &workspaces, &hoverCards, &sounds,
		&suggestions, &foldersFirst, &browser, &mail, &digest, &hangul, &views, &styles, &office)
	if errors.Is(err, sql.ErrNoRows) {
		startPage, appearance, density, openPdfs = "home", "system", "comfortable", "new-tab"
		workspaces, hoverCards, suggestions, foldersFirst, browser, mail, digest, views = true, true, true, true, true, true, true, true
	} else if err != nil {
		return settingsWire{}, err
	}
	// Making Hangul files is offered to a person whose screens are in Korean,
	// and stays offered once it was; to anyone else when they turn it on.
	// Opening the Hangul files there are is everyone's, whatever this says.
	var offered *bool
	if hangul.Valid {
		offered = &hangul.Bool
	} else if strings.HasPrefix(api.languageOf(ctx, person.UserID), "ko") {
		if err := api.offerHangul(ctx, person.UserID); err != nil {
			return settingsWire{}, err
		}
		offered = new(true)
	}
	lets, err := api.organizationLets(ctx, person.UserID)
	if err != nil {
		return settingsWire{}, err
	}
	defaults, err := api.defaultAppsOf(ctx, api.store.DB(), person.UserID)
	if err != nil {
		return settingsWire{}, err
	}
	return settingsWire{Kind: "drive#settings", Organization: lets, StartPage: startPage, Appearance: appearance,
		Density: density, OpenPdfs: openPdfs, ShowWorkspaces: workspaces, HoverCards: hoverCards, Sounds: sounds,
		// Suggestions are the person's to turn off, and the organization's to turn on.
		SharingSuggestions: suggestions && lets.SharingSuggestions, FoldersFirst: foldersFirst,
		NotifyBrowser: browser, NotifyEmail: mail, NotifyDigest: digest, HangulFiles: offered,
		ViewHistory: views && lets.ViewHistory, DefaultApps: defaults, DocumentStyles: documentStylesOf(styles),
		OfficeView: officeViewRead(office)}, nil
}

// documentStylesOf is the person's document styles as kept, or nil (null) for none.
func documentStylesOf(kept string) json.RawMessage {
	if kept == "" {
		return nil
	}
	return json.RawMessage(kept)
}

func (api *API) updateSettings(response http.ResponseWriter, request *http.Request, person member) {
	var wanted settingsChangeWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx := request.Context()
	db := api.store.DB()
	if _, err := db.ExecContext(ctx, `INSERT INTO user_settings (user_id, modified_time) VALUES (?, ?)
		ON CONFLICT (user_id) DO NOTHING`, person.UserID, Now()); err != nil {
		writeBackendError(response, err)
		return
	}
	for column, value := range map[string]*string{"start_page": wanted.StartPage, "appearance": wanted.Appearance,
		"density": wanted.Density, "open_pdfs": wanted.OpenPdfs} {
		if value == nil {
			continue
		}
		if !settingChoices[column][*value] {
			writeInvalid(response, "Invalid value: "+*value)
			return
		}
		if _, err := db.ExecContext(ctx, `UPDATE user_settings SET `+column+` = ?, modified_time = ? WHERE user_id = ?`,
			*value, Now(), person.UserID); err != nil {
			writeBackendError(response, err)
			return
		}
	}
	for column, value := range map[string]*bool{"show_workspaces": wanted.ShowWorkspaces, "hover_cards": wanted.HoverCards,
		"sounds": wanted.Sounds, "sharing_suggestions": wanted.SharingSuggestions, "folders_first": wanted.FoldersFirst,
		"notify_browser": wanted.NotifyBrowser, "notify_email": wanted.NotifyEmail, "notify_digest": wanted.NotifyDigest,
		"hangul_files": wanted.HangulFiles, "show_view_history": wanted.ViewHistory} {
		if value == nil {
			continue
		}
		if _, err := db.ExecContext(ctx, `UPDATE user_settings SET `+column+` = ?, modified_time = ? WHERE user_id = ?`,
			boolInt(*value), Now(), person.UserID); err != nil {
			writeBackendError(response, err)
			return
		}
	}
	if wanted.OfficeView != nil {
		kept, err := officeViewKept(*wanted.OfficeView)
		if err != nil {
			writeInvalid(response, err.Error())
			return
		}
		if _, err := db.ExecContext(ctx, `UPDATE user_settings SET office_view = ?, modified_time = ? WHERE user_id = ?`,
			kept, Now(), person.UserID); err != nil {
			writeBackendError(response, err)
			return
		}
	}
	if wanted.DocumentStyles != nil {
		kept := ""
		if trimmed := bytes.TrimSpace(wanted.DocumentStyles); !bytes.Equal(trimmed, []byte("null")) {
			if len(trimmed) > documentStylesMost || trimmed[0] != '{' || !json.Valid(trimmed) {
				writeInvalid(response, "documentStyles is an object of up to 16 KB, or null.")
				return
			}
			kept = string(trimmed)
		}
		if _, err := db.ExecContext(ctx, `UPDATE user_settings SET document_styles = ?, modified_time = ? WHERE user_id = ?`,
			kept, Now(), person.UserID); err != nil {
			writeBackendError(response, err)
			return
		}
	}
	if wanted.DefaultApps != nil {
		if err := api.setDefaultApps(ctx, person.UserID, *wanted.DefaultApps); err != nil {
			writeBackendError(response, err)
			return
		}
	}
	api.getSettings(response, request, person)
}

// offerHangul turns making Hangul files on for good for a person, as their
// screens first show in Korean.
func (api *API) offerHangul(ctx context.Context, userID string) error {
	db := api.store.DB()
	if _, err := db.ExecContext(ctx, `INSERT INTO user_settings (user_id, modified_time) VALUES (?, ?) ON CONFLICT (user_id) DO NOTHING`,
		userID, Now()); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `UPDATE user_settings SET hangul_files = 1 WHERE user_id = ? AND hangul_files IS NULL`, userID)
	return err
}
