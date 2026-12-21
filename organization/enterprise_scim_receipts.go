package organization

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a connection's administrators check its provisioning by
// (internal/app/sso_directory_receipts.go): that its directory asked, and
// what it asked that was refused, in the words it was refused with. The
// directory's answer never waits on these notes or fails by them.

// noteSCIMAnswered keeps that the directory was answered, and a refusal of
// what it asked: not a user or a group looked for and not there, which is how
// a directory asks whether it sent them, nor a group still taking its last
// change, which it sends again.
func noteSCIMAnswered(app core.App, connectionID string, request *http.Request, recorder *httptest.ResponseRecorder, state *scimOperationRequestState) {
	now := time.Now().UTC().UnixMilli()
	err := leafen.NoteDirectoryReceived(app, connectionID, leafen.SSODirectorySourceSCIM, now)
	if err == nil && recorder.Code >= http.StatusBadRequest && state.errorCode != leafen.ErrorCodeSCIMOperationConflict &&
		!(recorder.Code == http.StatusNotFound && request.Method == http.MethodGet) {
		refusal := struct {
			Detail string `json:"detail"`
		}{}
		_ = json.Unmarshal(recorder.Body.Bytes(), &refusal)
		err = leafen.NoteDirectoryProblem(app, connectionID, leafen.SSODirectorySourceSCIM, leafen.SSODirectoryProblem{
			Code: leafen.SSOProblemRequestRefused, Operation: scimAsked(request), Detail: refusal.Detail,
		}, now)
	}
	if err != nil {
		app.Logger().Warn("leafen: a connection's check doesn't show what its directory last sent", "error", err)
	}
}

// scimAsked names what a request asked, without whose: "PATCH /Users".
func scimAsked(request *http.Request) string {
	kind, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(request.URL.Path, "/v2"), "/"), "/")
	return request.Method + " /" + kind
}

// noteSCIMTokenRefused keeps, for the connection a token was made for, that
// its directory came with one that no longer lets it in: revoked, run out, or
// the connection's provisioning turned off. The whole token is compared, so
// nobody without it writes there; one this server never made says nothing.
func noteSCIMTokenRefused(app core.App, secret, method string) {
	if !strings.HasPrefix(secret, scimSecretPrefix) || len(secret) < 24 {
		return
	}
	digest := sha256.Sum256([]byte(secret))
	held := struct {
		ConnectionID string `db:"connection_id"`
		Label        string `db:"label"`
		Status       string `db:"status"`
		ExpiresAt    int64  `db:"expires_at"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[connection_id]], [[label]], [[status]], [[expires_at]] FROM {{leafen_scim_tokens}}
		WHERE [[token_prefix]] = {:prefix} AND [[token_hash]] = {:hash}`).
		Bind(dbx.Params{"prefix": secret[:min(20, len(secret))], "hash": hex.EncodeToString(digest[:])}).One(&held); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			app.Logger().Warn("leafen: whose token a refused directory came with couldn't be read", "error", err)
		}
		return
	}
	now := time.Now().UTC().UnixMilli()
	code := leafen.SSOProblemSCIMOff
	if held.Status != scimTokenActive {
		code = leafen.SSOProblemTokenRevoked
	} else if held.ExpiresAt > 0 && held.ExpiresAt <= now {
		code = leafen.SSOProblemTokenExpired
	}
	if err := leafen.NoteDirectoryProblem(app, held.ConnectionID, leafen.SSODirectorySourceSCIM,
		leafen.SSODirectoryProblem{Code: code, Operation: method, Detail: held.Label}, now); err != nil {
		app.Logger().Warn("leafen: a connection's check doesn't show a token it refused", "error", err)
	}
}
