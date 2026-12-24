package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// Lists of another server's workspaces in the switcher. A page another
// Leafen server
// serves holds a list key for this server, one for each account signed in
// here: it reads that account's ID, name and email, and its workspaces and
// apps — names, icons, whether they are a guest, whether something is
// unread — and nothing else; no other route knows these keys. A person's full
// sign-in never leaves this server's own pages. People see and take back the
// pages that hold their keys; the administrator can turn the lists off.

const (
	switcherKeyPrefix     = "lsk_"
	switcherKeySecretSize = 43
	switcherKeyUseEvery   = int64(time.Minute / time.Millisecond)
)

var errSwitcherKeyUnknown = errors.New(errorCodeSwitcherKeyUnknown)

func registerSwitcherListRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+"/account/switcher-keys", issueSwitcherKeyRoute)
	event.Router.GET(apiRoot+"/account/switcher-keys", listSwitcherKeysRoute)
	event.Router.PUT(apiRoot+"/account/switcher-keys/{keyId}", keepSwitcherKeyRoute)
	event.Router.DELETE(apiRoot+"/account/switcher-keys/{keyId}", revokeSwitcherKeyRoute)
	event.Router.GET(apiRoot+"/switcher/list", readSwitcherListRoute)
}

func switcherKeyHash(key string) string {
	digest := sha256.Sum256([]byte(key))
	return hex.EncodeToString(digest[:])
}

// switcherHolder is a page's origin, as the key is given to it.
func switcherHolder(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	parsed, err := url.Parse(raw)
	if err != nil || utf8.RuneCountInString(raw) > maxSwitcherHolderRunes || parsed.Host == "" ||
		parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.User != nil ||
		strings.Trim(parsed.Path, "/") != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", false
	}
	return parsed.Scheme + "://" + strings.ToLower(parsed.Host), true
}

func switcherListsEnabled(app core.App) (bool, error) {
	settings, err := loadAdministratorSettings(app)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return err == nil && settings.SwitcherListsEnabled, err
}

func switcherFailure(event *core.RequestEvent, err error) error {
	return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeSwitcherFailed,
		"Couldn't read the workspace lists.", "switcher", "lists", errorCodeSwitcherFailed, err)
}

// issueSwitcherKeyRoute gives a page of another server a list key; one the
// same login gave that server's pages before ends, and so does the one this
// device names as its own from before (`replaces`), but none of another
// device's (account_switcher_key_logins.go). An account holds one for each
// server's pages on each device, however many servers it reaches: none ends
// to make room for another server's, which left that server's switcher
// without this account unsaid.
func issueSwitcherKeyRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := switcherKeyIssueInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeSwitcherKeyInvalid, "Name the page's address.")
	}
	if strings.TrimSpace(input.Holder) == "" {
		return refuseMissingInput(event, errorCodeSwitcherKeyInvalid, "holder", "the address of the server whose page shows the list, as https://host.")
	}
	holder, valid := switcherHolder(input.Holder)
	if !valid {
		return apiError(event, http.StatusBadRequest, errorCodeSwitcherKeyInvalid, "Name the page's address.")
	}
	enabled, err := switcherListsEnabled(event.App)
	if err != nil {
		return switcherFailure(event, err)
	}
	if !enabled {
		return apiError(event, http.StatusForbidden, errorCodeSwitcherListsOff, "This server doesn't share workspace lists with other servers.")
	}
	key := switcherKeyPrefix + security.RandomStringWithAlphabet(switcherKeySecretSize, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789")
	giver, userAgent := switcherKeyGiver(event)
	entry := switcherKeyResponse{
		ID: core.GenerateDefaultRandomId(), Holder: holder, CreatedAt: time.Now().UTC().UnixMilli(), UserAgent: userAgent, Here: giver != "",
	}
	err = event.App.RunInTransaction(func(txApp core.App) error {
		if err := endOtherSwitcherKeysOfGiver(txApp, user.Id, holder, giver, entry.ID, input.Replaces, entry.CreatedAt); err != nil {
			return err
		}
		if _, err := txApp.DB().Insert("leafen_switcher_keys", dbx.Params{
			"id": entry.ID, "user_id": user.Id, "holder": holder, "key_hash": switcherKeyHash(key),
			"created": entry.CreatedAt, "used_at": 0, "revoked_at": 0, "session_id": giver, "user_agent": userAgent,
		}).Execute(); err != nil {
			return err
		}
		return endSwitcherKeysPastRoom(txApp, user.Id, holder, entry.CreatedAt)
	})
	if err != nil {
		return switcherFailure(event, err)
	}
	return event.JSON(http.StatusOK, switcherKeyIssuedResponse{Key: key, Entry: entry})
}

// listSwitcherKeysRoute lists the pages that hold the person's list keys, on
// each of their devices, for that person alone: what a key reads names
// neither its device nor another key.
func listSwitcherKeysRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	enabled, err := switcherListsEnabled(event.App)
	if err != nil {
		return switcherFailure(event, err)
	}
	rows := []struct {
		ID        string `db:"id"`
		Holder    string `db:"holder"`
		Created   int64  `db:"created"`
		UsedAt    int64  `db:"used_at"`
		SessionID string `db:"session_id"`
		UserAgent string `db:"user_agent"`
	}{}
	if err := event.App.DB().NewQuery(`SELECT [[id]], [[holder]], [[created]], [[used_at]], [[session_id]], [[user_agent]]
		FROM {{leafen_switcher_keys}} WHERE [[user_id]] = {:user} AND [[revoked_at]] = 0 AND NOT ` + switcherKeyLapsedSQL + `
		ORDER BY [[created]] DESC`).
		Bind(switcherKeyLapseParams(time.Now().UTC().UnixMilli(), dbx.Params{"user": user.Id})).All(&rows); err != nil {
		return switcherFailure(event, err)
	}
	keys := []switcherKeyResponse{}
	giver, _ := switcherKeyGiver(event)
	for _, row := range rows {
		keys = append(keys, switcherKeyResponse{
			ID: row.ID, Holder: row.Holder, CreatedAt: row.Created, UsedAt: row.UsedAt,
			UserAgent: row.UserAgent, Here: giver != "" && row.SessionID == giver,
		})
	}
	return event.JSON(http.StatusOK, switcherKeyListResponse{Keys: keys, Enabled: enabled})
}

func revokeSwitcherKeyRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	result, err := event.App.DB().NewQuery(`UPDATE {{leafen_switcher_keys}} SET [[revoked_at]] = {:now}, [[revoked_reason]] = {:reason}
		WHERE [[id]] = {:id} AND [[user_id]] = {:user} AND [[revoked_at]] = 0`).
		Bind(dbx.Params{"now": time.Now().UTC().UnixMilli(), "id": event.Request.PathValue("keyId"), "user": user.Id,
			"reason": switcherKeyRevokeReason(event)}).Execute()
	if err != nil {
		return switcherFailure(event, err)
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		return apiError(event, http.StatusNotFound, errorCodeSwitcherKeyUnknown, "No such key.")
	}
	return event.NoContent(http.StatusNoContent)
}

// switcherListUser is the person a list key reads for, or the person signed
// in on this server (a packaged client asks with its sign-in).
func switcherListUser(event *core.RequestEvent) (*core.Record, error) {
	header := strings.TrimSpace(event.Request.Header.Get("Authorization"))
	key, bearer := strings.CutPrefix(header, "Bearer ")
	if !bearer || !strings.HasPrefix(key, switcherKeyPrefix) {
		if user, ok := authenticatedUser(event); ok {
			return user, nil
		}
		return nil, errSwitcherKeyUnknown
	}
	now := time.Now().UTC().UnixMilli()
	stored, err := switcherKeyShown(event.App, key, event.Request.Header.Get("Origin"), now)
	if err != nil {
		return nil, err
	}
	user, err := event.App.FindRecordById("users", stored.UserID)
	if err != nil {
		return nil, refusedUnlessStorage(errSwitcherKeyUnknown, err)
	}
	// No state row is an active account; a state not read is no answer.
	var status string
	if found, err := queryRow(event.App.DB().NewQuery(`SELECT [[status]] FROM {{leafen_administrator_account_states}} WHERE [[user_id]] = {:user}`).
		Bind(dbx.Params{"user": user.Id}), &status); err != nil {
		return nil, err
	} else if found && status != administratorAccountStatusActive {
		return nil, errSwitcherKeyUnknown
	}
	if now-stored.UsedAt > switcherKeyUseEvery {
		_, _ = event.App.DB().NewQuery(`UPDATE {{leafen_switcher_keys}} SET [[used_at]] = {:now} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"now": now, "id": stored.ID}).Execute()
	}
	return user, nil
}

// readSwitcherListRoute answers the person's workspaces and apps here.
func readSwitcherListRoute(event *core.RequestEvent) error {
	enabled, err := switcherListsEnabled(event.App)
	if err != nil {
		return switcherFailure(event, err)
	}
	user, err := switcherListUser(event)
	if errors.Is(err, errSwitcherKeySignedOut) {
		return apiError(event, http.StatusUnauthorized, errorCodeSwitcherKeySignedOut, "The list key's account logged out of the page that gave it.")
	}
	if errors.Is(err, errSwitcherKeyUnknown) {
		return apiError(event, http.StatusUnauthorized, errorCodeSwitcherKeyUnknown, "The list key is unknown or was revoked.")
	}
	if err != nil {
		return switcherFailure(event, err)
	}
	if !enabled {
		return apiError(event, http.StatusForbidden, errorCodeSwitcherListsOff, "This server doesn't share workspace lists with other servers.")
	}
	// The list reads the workspaces the person sees as the app's own start
	// does, once the jobs touching them are done (2026-11-11: a workspace
	// just made or joined was left out until the projection caught up).
	if ready, err := ensureBootstrapVisibilityProjectionReadiness(
		event, user.Id, errorCodeSwitcherFailed, "Couldn't read the workspace lists.", "switcher",
	); !ready {
		return err
	}
	settings, _ := loadAdministratorSettings(event.App) // dropped read: the server's name in the list only; unread, its default
	response := switcherListResponse{
		Origin:     requestOrigin(event.Request),
		ServerName: settings.ServerName, ServerAlias: settings.ServerAlias,
		// The account's ID tells a page holding several of this server's keys which account each reads.
		Account:    switcherListAccount{ID: user.Id, Name: user.GetString("name"), Email: user.Email(), Avatar: user.GetString("profile_avatar")},
		Workspaces: []switcherListWorkspace{}, Apps: []switcherListApp{},
	}
	rows, guests, err := loadSwitcherWorkspaces(event.App, user.Id)
	if err != nil {
		return switcherFailure(event, err)
	}
	ids := []string{}
	for index, row := range append(rows, guests...) {
		if row.AppInstallID != "" {
			continue
		}
		response.Workspaces = append(response.Workspaces, switcherListWorkspace{
			ID: row.ID, Name: row.Name, Icon: row.Icon, Guest: index >= len(rows),
		})
		ids = append(ids, row.ID)
	}
	// In the order the person dragged them to, as their own menu shows them.
	order, err := loadAccountWorkspaceOrder(event.App, user.Id)
	if err != nil {
		return switcherFailure(event, err)
	}
	switcherWorkspacesInOrder(response.Workspaces, order.WorkspaceIDs)
	unread, err := readWorkspaceUnread(event.App, user.Id, ids)
	if err != nil {
		return switcherFailure(event, err)
	}
	marked := map[string]bool{}
	for _, id := range unread.Unread {
		marked[id] = true
	}
	for index := range response.Workspaces {
		response.Workspaces[index].Unread = marked[response.Workspaces[index].ID]
	}
	apps, err := usableApps(event.App, user.Id)
	if err != nil {
		return switcherFailure(event, err)
	}
	for _, usable := range apps {
		// An app that only opens files has no page to switch to (2026-11-05).
		if usable.Manifest.Surfaces.FullPage == nil {
			continue
		}
		response.Apps = append(response.Apps, switcherListApp{Slug: usable.Install.Slug, Name: usable.Manifest.Name, TenancyKey: usable.TenancyKey})
	}
	return event.JSON(http.StatusOK, response)
}

// loadSwitcherWorkspaces reads every workspace the person is in, a window at a
// time, and every one they are a guest in.
func loadSwitcherWorkspaces(app core.App, userID string) ([]storedBootstrapWorkspace, []storedBootstrapWorkspace, error) {
	rows := []storedBootstrapWorkspace{}
	for cursor := (bootstrapCursor{}); ; {
		window, done, err := loadBootstrapWorkspaces(app, userID, cursor, switcherListWorkspaceLimit)
		if err != nil {
			return nil, nil, err
		}
		rows = append(rows, window...)
		if done || len(window) == 0 {
			break
		}
		cursor.WorkspaceCreated, cursor.WorkspaceID = window[len(window)-1].Created, window[len(window)-1].ID
	}
	guests, err := loadBootstrapGuestWorkspaces(app, userID)
	return rows, guests, err
}
