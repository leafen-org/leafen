package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// errWorkspaceMoveNoAnswer is a new server that takes no workspace at any
// address its code names.
var errWorkspaceMoveNoAnswer = errors.New("no answer")

// errWorkspaceMoveOlder is a new server older than this one.
var errWorkspaceMoveOlder = errors.New("the new server is older than this one; update it first")

// workspaceMoveCheckRefused says why the new server, asked before a move,
// can't take the workspace: its code isn't open, it is older than this
// server, or it didn't answer.
func workspaceMoveCheckRefused(event *core.RequestEvent, err error) error {
	switch {
	case errors.Is(err, errWorkspaceMoveCodeRefused):
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceMoveCodeInvalid, "That move code isn't open any more; make a new one there.")
	case errors.Is(err, errWorkspaceMoveOlder):
		return apiError(event, http.StatusConflict, errorCodeWorkspaceMoveVersionOlder, "The new server is older than this one; update it first, then use the same code again or make a new one there.")
	case errors.Is(err, errWorkspaceMoveNotPublic):
		return apiErrorWithCause(event, http.StatusBadGateway, errorCodeWorkspaceMoveNotPublic,
			"The server the code is from didn't answer at a public address, where alone a guest of this server, or someone who signed up on their own, can move a workspace; check that the internet reaches it.",
			"workspace_move", "check", errorCodeWorkspaceMoveNotPublic, err)
	}
	return apiErrorWithCause(event, http.StatusBadGateway, errorCodeWorkspaceMoveFailed,
		"The server the code is from didn't answer; check its address is reachable from here.", "workspace_move", "check", errorCodeWorkspaceMoveFailed, err)
}

// workspaceMoveError is a move step's refusal, with what the other server said.
func workspaceMoveError(response *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	answer := struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}{}
	_ = json.Unmarshal(body, &answer)
	refusal := answer.Error
	if refusal.Message == "" {
		refusal.Message = response.Status
	}
	if refusal.Code == errorCodeWorkspaceMoveCodeInvalid {
		return fmt.Errorf("%w: %s", errWorkspaceMoveCodeRefused, refusal.Message)
	}
	return errors.New(strings.TrimSpace(refusal.Code + " " + refusal.Message))
}

// errorCodeWorkspaceMoveTooLarge is a move the new server refused as more
// than one of its requests takes: its people and their pairs, which the
// move's last request carries, the rest going apart as files.
const errorCodeWorkspaceMoveTooLarge = "LEAFEN_WORKSPACE_MOVE_TOO_LARGE"

// workspaceMoveRefusalCode is what a move that a step's refusal stopped says
// to its owner: that it was too large where the new server said so.
func workspaceMoveRefusalCode(response *http.Response) string {
	if response.StatusCode == http.StatusRequestEntityTooLarge {
		return errorCodeWorkspaceMoveTooLarge
	}
	return errorCodeWorkspaceMoveFailed
}
