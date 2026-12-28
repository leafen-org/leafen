package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/outbound"
)

// What a workspace's move asks the new server before anything of it begins:
// whether the code opens a workspace there, and the accounts there the
// workspace's people are offered (workspace_move_out.go).

// check reads the new server and offers each person here an account there.
func (out *workspaceMoveOut) check(event *core.RequestEvent) error {
	input := workspaceMoveOutInput{}
	authorization, code, ok := out.owner(event, &input)
	if !ok {
		return nil
	}
	check, _, err := workspaceMoveCheckOf(event.Request.Context(), event.App, authorization, code)
	if err != nil {
		return workspaceMoveCheckRefused(event, err)
	}
	return event.JSON(http.StatusOK, check)
}

// workspaceMoveCheckOf asks the new server, at the address that answers. That
// may be one inside this server's network, where someone keeps a server of
// their own; but anyone may start a workspace and make up a code, so one that
// takes no workspace is told at the same moments whatever is there, a machine
// or no one's name (outbound.ToldLater).
func workspaceMoveCheckOf(ctx context.Context, app core.App, authorization workspaceAuthorization, code serverMoveCode) (workspaceMoveCheck, string, error) {
	answer := workspaceMoveAccountsAnswer{}
	reached := ""
	asked := time.Now()
	var lastErr error
	for _, origin := range []string{code.To, code.Also} {
		if origin == "" {
			continue
		}
		if answer, lastErr = workspaceMoveAccountsAt(ctx, code, origin); lastErr == nil {
			reached = origin
			break
		}
	}
	if reached == "" {
		return workspaceMoveCheck{}, "", errors.Join(errors.New("no answer"), lastErr, outbound.ToldLater(ctx, asked))
	}
	schema, err := dataSchemaVersion(app)
	if err != nil {
		return workspaceMoveCheck{}, "", err
	}
	if answer.SchemaVersion < schema {
		return workspaceMoveCheck{}, "", errWorkspaceMoveOlder
	}
	people, err := workspaceMovePeopleOf(app, authorization)
	if err != nil {
		return workspaceMoveCheck{}, "", err
	}
	byEmail := map[string]string{}
	for _, account := range answer.Accounts {
		if account.Email != "" {
			byEmail[strings.ToLower(account.Email)] = account.ID
		}
	}
	for index := range people {
		people[index].Suggestion = byEmail[strings.ToLower(people[index].Email)]
	}
	pages, _, _, err := countWorkspaceMoveContents(app, authorization.WorkspaceID)
	if err != nil {
		return workspaceMoveCheck{}, "", err
	}
	stays, err := workspaceMoveKeptPagesOf(app, authorization)
	if err != nil {
		return workspaceMoveCheck{}, "", err
	}
	return workspaceMoveCheck{To: reached, Release: answer.Release, People: people, Accounts: answer.Accounts, PagesHere: pages, Stays: stays}, reached, nil
}

type workspaceMoveAccountsAnswer struct {
	Release       string                 `json:"release"`
	SchemaVersion int                    `json:"schemaVersion"`
	State         string                 `json:"state"`
	Accounts      []workspaceMoveAccount `json:"accounts"`
	NextCursor    string                 `json:"nextCursor"`
}

// workspaceMoveAccountsAt reads the new server's accounts at one address, a
// window at a time to the last.
func workspaceMoveAccountsAt(ctx context.Context, code serverMoveCode, origin string) (workspaceMoveAccountsAnswer, error) {
	all := workspaceMoveAccountsAnswer{}
	for cursor, first := "", true; first || cursor != ""; first = false {
		path := "/accounts"
		if cursor != "" {
			path += "?cursor=" + url.QueryEscape(cursor)
		}
		response, err := workspaceMoveAsk(ctx, code, origin, http.MethodGet, path, nil, "", 30*time.Second)
		if err != nil {
			return all, err
		}
		if response.StatusCode != http.StatusOK {
			err = workspaceMoveError(response)
			_ = response.Body.Close()
			return all, err
		}
		answer := workspaceMoveAccountsAnswer{}
		err = json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(&answer)
		_ = response.Body.Close()
		if err != nil {
			return all, err
		}
		accounts := append(all.Accounts, answer.Accounts...)
		all, all.Accounts = answer, accounts
		// A cursor that doesn't move on ends the list rather than ask again.
		if answer.NextCursor == cursor {
			break
		}
		cursor = answer.NextCursor
	}
	all.NextCursor = ""
	return all, nil
}
