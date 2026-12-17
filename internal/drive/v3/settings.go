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

// settings is a person's drive settings as the API writes them: Leafen's
// resource beside Google's, for what Google Drive's settings page keeps.
type settings struct {
	StartPage          *string `json:"startPage"`
	Appearance         *string `json:"appearance"`
	Density            *string `json:"density"`
	OpenPdfs           *string `json:"openPdfs"`
	ShowWorkspaces     *bool   `json:"showWorkspaces"`
	HoverCards         *bool   `json:"hoverCards"`
	Sounds             *bool   `json:"sounds"`
	SharingSuggestions *bool   `json:"sharingSuggestions"`
	FoldersFirst       *bool   `json:"foldersFirst"`
	NotifyBrowser      *bool   `json:"notifyBrowser"`
	NotifyEmail        *bool   `json:"notifyEmail"`
	NotifyDigest       *bool   `json:"notifyDigest"`
	HangulFiles        *bool   `json:"hangulFiles"`
	ViewHistory        *bool   `json:"viewHistory"`
	// DefaultApps are the installed apps the person uses by default (installed_apps.go).
	DefaultApps *[]string `json:"defaultApps"`
	// DocumentStyles are the person's own default styles for documents, as the
	// document editor writes them (Format › Paragraph styles › Options): an
	// object, or null to forget them.
	DocumentStyles json.RawMessage `json:"documentStyles"`
	// OfficeView is the office editors' View toggles the person keeps (office_view.go).
	OfficeView *json.RawMessage `json:"officeView"`
}

// documentStylesMost is the most a person's document styles take, written.
const documentStylesMost = 16 << 10

var settingChoices = map[string]map[string]bool{
	"start_page": {"home": true, "my-drive": true},
	"appearance": {"light": true, "dark": true, "system": true},
	"density":    {"comfortable": true, "cozy": true, "compact": true},
	"open_pdfs":  {"new-tab": true, "preview": true},
}

func (api *API) getSettings(response http.ResponseWriter, request *http.Request, person member) {
	resource, err := api.readSettings(request, person)
	if err != nil {
		writeBackendError(response)
		return
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "*"
	}
	writeFields(response, fields, resource)
}

func (api *API) readSettings(request *http.Request, person member) (map[string]any, error) {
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
		return nil, err
	}
	// Making Hangul files is offered to a person whose screens are in Korean,
	// and stays offered once it was; to anyone else when they turn it on.
	// Opening the Hangul files there are is everyone's, whatever this says.
	var offered any = hangul.Bool
	if !hangul.Valid {
		offered = nil
		if strings.HasPrefix(api.languageOf(ctx, person.UserID), "ko") {
			if err := api.offerHangul(ctx, person.UserID); err != nil {
				return nil, err
			}
			offered = true
		}
	}
	lets, err := api.organizationLets(ctx, person.UserID)
	if err != nil {
		return nil, err
	}
	defaults, err := api.defaultAppsOf(ctx, api.store.DB(), person.UserID)
	if err != nil {
		return nil, err
	}
	// Suggestions are the person's to turn off, and the organization's to turn on.
	suggestions = suggestions && lets["sharingSuggestions"] == true
	return map[string]any{"kind": "drive#settings", "organization": lets, "startPage": startPage, "appearance": appearance,
		"density": density, "openPdfs": openPdfs, "showWorkspaces": workspaces, "hoverCards": hoverCards,
		"sounds": sounds, "sharingSuggestions": suggestions, "foldersFirst": foldersFirst,
		"notifyBrowser": browser, "notifyEmail": mail, "notifyDigest": digest, "hangulFiles": offered,
		"viewHistory": views && lets["viewHistory"] == true, "defaultApps": defaults, "documentStyles": documentStylesOf(styles),
		"officeView": officeViewRead(office)}, nil
}

// documentStylesOf is the person's document styles as kept, or nil for none.
func documentStylesOf(kept string) any {
	if kept == "" {
		return nil
	}
	return json.RawMessage(kept)
}

func (api *API) updateSettings(response http.ResponseWriter, request *http.Request, person member) {
	var wanted settings
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx := request.Context()
	db := api.store.DB()
	if _, err := db.ExecContext(ctx, `INSERT INTO user_settings (user_id, modified_time) VALUES (?, ?)
		ON CONFLICT (user_id) DO NOTHING`, person.UserID, Now()); err != nil {
		writeBackendError(response)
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
			writeBackendError(response)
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
			writeBackendError(response)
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
			writeBackendError(response)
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
			writeBackendError(response)
			return
		}
	}
	if wanted.DefaultApps != nil {
		if err := api.setDefaultApps(ctx, person.UserID, *wanted.DefaultApps); err != nil {
			writeBackendError(response)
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
