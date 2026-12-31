package app

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace's move goes on when a server it goes between starts again
// (2026-10-23: the sending server started again while the new one brought
// the workspace in, and the workspace stayed sending and reading only, the
// move done there). Once the move is handed over, the old server keeps its
// code, so it asks the new one again how bringing it in goes and ends the
// move moved or failed; the new server keeps the move it brings in — its
// code's secret by its SHA-256 alone — so it still answers. A move that
// stopped before it was handed over fails, its fence lifted: the new server
// brought nothing in. The old server's code goes when its move fails, and
// stays once it is moved, to ask what is public there
// (workspace_move_follow.go); neither goes in an instance's export.

// keepWorkspaceMoveOutCode keeps a move's code as it is handed over.
func keepWorkspaceMoveOutCode(app core.App, workspaceID string, code serverMoveCode, origin string) error {
	encoded, err := json.Marshal(code)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`INSERT OR REPLACE INTO {{leafen_workspace_move_out_codes}}
		([[workspace_id]], [[code_json]], [[origin]], [[created_at]]) VALUES ({:workspaceId}, {:code}, {:origin}, {:now})`).
		Bind(dbx.Params{"workspaceId": workspaceID, "code": string(encoded), "origin": origin, "now": time.Now().UnixMilli()}).Execute()
	return err
}

func forgetWorkspaceMoveOutCode(app core.App, workspaceID string) error {
	_, err := app.DB().NewQuery(`DELETE FROM {{leafen_workspace_move_out_codes}} WHERE [[workspace_id]] = {:workspaceId}`).
		Bind(dbx.Params{"workspaceId": workspaceID}).Execute()
	return err
}

// waitOn goes on with a move that waited for what goes on in its workspace
// when this server stopped (workspace_move_wait.go); false for one whose code
// or asking isn't kept.
func (out *workspaceMoveOut) waitOn(workspaceID string) bool {
	standing, err := readWorkspaceMoveStanding(out.app, workspaceID)
	code, kept := standing.code()
	if err != nil {
		out.app.Logger().Warn("workspace move: one that waited couldn't be read", "workspaceId", workspaceID, "error", err)
		return false
	}
	if !kept || standing.Report.Plan == nil {
		return false
	}
	move := workspaceMoveAsked{code: code, reached: standing.MovedTo, from: standing.Report.Plan.From,
		authorization: workspaceAuthorization{WorkspaceID: workspaceID, PrincipalID: standing.ActorID}}
	out.claim(workspaceID, false)
	if !serverBackgroundOf(out.app).run("workspace move", func(ctx context.Context) { out.run(ctx, move, *standing.Report.Plan, false) }) {
		out.done(workspaceID)
	}
	return true
}

// resume ends each move that was being sent when this server stopped: one
// handed over asks the new server again, one that wasn't fails.
func (out *workspaceMoveOut) resume(context.Context) {
	app := out.app
	rows := []struct {
		WorkspaceID string         `db:"workspace_id"`
		ActorID     string         `db:"actor_id"`
		MovedTo     string         `db:"moved_to"`
		Step        string         `db:"step"`
		Code        sql.NullString `db:"code_json"`
		Origin      sql.NullString `db:"origin"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[move]].[[workspace_id]], [[move]].[[actor_id]], [[move]].[[moved_to]], [[move]].[[step]],
			[[code]].[[code_json]], [[code]].[[origin]]
		FROM {{leafen_workspace_moves_out}} [[move]]
		LEFT JOIN {{leafen_workspace_move_out_codes}} [[code]] ON [[code]].[[workspace_id]] = [[move]].[[workspace_id]]
		WHERE [[move]].[[state]] = {:sending}`).Bind(dbx.Params{"sending": workspaceMoveSending}).All(&rows); err != nil {
		app.Logger().Warn("workspace move: couldn't read the moves under way", "error", err)
		return
	}
	for _, row := range rows {
		code := serverMoveCode{}
		if row.Step == workspaceMoveStepWait && out.waitOn(row.WorkspaceID) {
			continue
		}
		if row.Step != workspaceMoveStepBringIn && row.Step != workspaceMoveStepUnheard || !row.Code.Valid || !row.Origin.Valid || json.Unmarshal([]byte(row.Code.String), &code) != nil {
			app.Logger().Warn("workspace move: it stopped as this server did", "workspaceId", row.WorkspaceID, "step", row.Step)
			failWorkspaceMove(app, row.WorkspaceID, row.ActorID, row.MovedTo, row.Step, errorCodeWorkspaceMoveFailed, nil)
			continue
		}
		out.mu.Lock()
		out.busy[row.WorkspaceID] = true
		out.mu.Unlock()
		workspaceID, actorID, origin := row.WorkspaceID, row.ActorID, row.Origin.String
		if !serverBackgroundOf(app).run("workspace move", func(ctx context.Context) {
			defer out.done(workspaceID)
			out.awaitBringIn(ctx, workspaceID, actorID, code, origin)
		}) {
			out.done(workspaceID)
		}
	}
}

func workspaceMoveSecretSHA256(secret string) string {
	digest := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(digest[:])
}

// holdsSecret says whether a secret is the slot's code's.
func (slot *workspaceMoveInSlot) holdsSecret(secret string) bool {
	return subtle.ConstantTimeCompare([]byte(workspaceMoveSecretSHA256(secret)), []byte(slot.secretSHA256)) == 1
}

// keepWorkspaceMoveInSlot keeps a move this server brings in.
func keepWorkspaceMoveInSlot(app core.App, slot *workspaceMoveInSlot) error {
	spaces, err := json.Marshal(workspaceMoveInKept{Made: slot.made, From: slot.from, Heard: slot.heard.Load(), Kept: slot.kept.Load(), Short: slot.short.Load()})
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`INSERT OR REPLACE INTO {{leafen_workspace_move_in_slots}}
		([[workspace_id]], [[code_id]], [[secret_sha256]], [[expires]], [[owner_id]], [[job_id]], [[spaces_json]], [[created_at]])
		VALUES ({:workspaceId}, {:codeId}, {:secret}, {:expires}, {:ownerId}, {:jobId}, {:spaces}, {:now})`).
		Bind(dbx.Params{"workspaceId": slot.workspaceID, "codeId": slot.code.ID, "secret": slot.secretSHA256, "expires": slot.code.Expires,
			"ownerId": slot.ownerID, "jobId": slot.jobID, "spaces": string(spaces), "now": time.Now().UnixMilli()}).Execute()
	return err
}

func forgetWorkspaceMoveInSlot(app core.App, workspaceID string) error {
	_, err := app.DB().NewQuery(`DELETE FROM {{leafen_workspace_move_in_slots}} WHERE [[workspace_id]] = {:workspaceId}`).
		Bind(dbx.Params{"workspaceId": workspaceID}).Execute()
	return err
}

// restore takes back the moves this server was bringing in when it stopped.
func (in *workspaceMoveIn) restore() {
	rows := []struct {
		WorkspaceID string `db:"workspace_id"`
		CodeID      string `db:"code_id"`
		Secret      string `db:"secret_sha256"`
		Expires     int64  `db:"expires"`
		OwnerID     string `db:"owner_id"`
		JobID       string `db:"job_id"`
		Spaces      string `db:"spaces_json"`
	}{}
	if err := in.app.DB().NewQuery(`SELECT [[workspace_id]], [[code_id]], [[secret_sha256]], [[expires]], [[owner_id]], [[job_id]], [[spaces_json]]
		FROM {{leafen_workspace_move_in_slots}}`).All(&rows); err != nil {
		in.app.Logger().Warn("workspace move: couldn't read the moves coming in", "error", err)
		return
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	for _, row := range rows {
		kept := readWorkspaceMoveInKept(row.Spaces)
		slot := &workspaceMoveInSlot{code: serverMoveCode{ID: row.CodeID, Expires: row.Expires}, secretSHA256: row.Secret,
			workspaceID: row.WorkspaceID, ownerID: row.OwnerID, state: workspaceMoveInImporting, jobID: row.JobID, made: kept.Made, from: kept.From}
		slot.heard.Store(kept.Heard)
		slot.kept.Store(kept.Kept)
		slot.short.Store(kept.Short)
		in.slots[row.WorkspaceID] = slot
	}
	// The codes that waited when it stopped wait again in their hour
	// (move_code_kept.go), what each was taking in let go of: the old server
	// sends it again from the start. One handed over meanwhile is the move
	// above.
	waiting := keptMoveCodes(in.app, workspaceMoveCodeKept, workspaceMoveCodePrefix, time.Now(), func(id string) { dropWorkspaceMoveTaken(in.app, id) })
	for name, kept := range waiting {
		workspaceID := strings.TrimPrefix(name, workspaceMoveCodeKept)
		if _, err := in.app.FindRecordById(workspacesCollection, workspaceID); errors.Is(err, sql.ErrNoRows) || in.slots[workspaceID] != nil {
			forgetMoveCode(in.app, name)
			continue
		}
		dropWorkspaceMoveTaken(in.app, kept.code.ID)
		in.slots[workspaceID] = &workspaceMoveInSlot{code: kept.code, encoded: kept.encoded, secretSHA256: workspaceMoveSecretSHA256(kept.code.Secret),
			workspaceID: workspaceID, ownerID: kept.ownerID, state: workspaceMoveInWaiting}
	}
}

// workspaceMoveFilePrefix begins the names of what a workspace's move takes
// in, its code's ID after it.
const workspaceMoveFilePrefix = "workspace-move-"

// dropWorkspaceMoveTaken lets go of what a move's code took in before the
// server stopped: its bundle, history, files and who could open what, all
// named by the code (workspace_move_in.go).
func dropWorkspaceMoveTaken(app core.App, codeID string) {
	directory := filepath.Join(app.DataDir(), workspaceImportDirectory)
	entries, err := os.ReadDir(directory)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if name := entry.Name(); strings.HasPrefix(name, workspaceMoveFilePrefix+codeID+".") || strings.HasPrefix(name, workspaceMoveFilePrefix+codeID+"-file-") {
			_ = os.Remove(filepath.Join(directory, name))
		}
	}
}
