package app

import (
	"encoding/json"
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A move says that everything is there only when both servers counted it. The
// old server counts what is to go as its bundle is made: the workspace's
// pages, the database items among them and their comments, without the
// private pages that stay, and the files the bundle carries. The new server
// counts what came in as it is first shown there. Fewer of anything there
// ends the move failed, as bodies that didn't arrive do
// (workspace_move_bodies.go), its report saying how many of what; where the
// import itself says what it had to leave out, the move ends and its report
// says how many places those are. A server of a version that doesn't count
// leaves the report uncompared, which says neither that everything is there
// nor that anything is missing.
//
// What comes into the workspace here once its bundle is made didn't go
// either, so the counts are read here again at the end: a move once took
// what an import had made so far and stopped the import, and both servers
// counted the same few pages of it.

// workspaceMoveSent is what a move takes, kept while the new server brings
// it in.
type workspaceMoveSent struct {
	workspaceMoveBodies
	// Going is what goes and Stays what stays here; nil in a move a version
	// that didn't count them began.
	Going *workspaceMoveCounts `json:"going,omitempty"`
	Stays workspaceMoveCounts  `json:"stays,omitzero"`
	// FilesOut are the files its pages name that the bundle couldn't take:
	// still arriving here, or gone.
	FilesOut int `json:"filesOut,omitzero"`
}

// workspaceMoveSentOf counts what a move takes, its bundle made by a job and
// carrying the private pages of the people in carried.
func workspaceMoveSentOf(app core.App, authorization workspaceAuthorization, jobID string, carried []string) (*workspaceMoveSent, error) {
	job, err := loadStoredJob(app, jobID, authorization.PrincipalID)
	if err != nil {
		return nil, err
	}
	payload := workspaceExportJobPayload{}
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
		return nil, err
	}
	if payload.Taken == nil {
		return nil, errors.New("the bundle has no counts")
	}
	goes := map[string]bool{}
	for _, person := range carried {
		goes[person] = true
	}
	private, err := workspaceMovePrivatePagesOf(app, authorization)
	if err != nil {
		return nil, err
	}
	stays := []string{}
	for _, page := range private {
		if !goes[page.Person] {
			stays = append(stays, page.ID)
		}
	}
	going, err := countWorkspaceMoveContents(app, authorization.WorkspaceID, stays)
	if err != nil {
		return nil, err
	}
	all, err := countWorkspaceMoveContents(app, authorization.WorkspaceID, nil)
	if err != nil {
		return nil, err
	}
	sent := workspaceMoveSent{workspaceMoveBodies: payload.Taken.Bodies, Going: &going, Stays: all.less(going), FilesOut: payload.OmittedFiles}
	// The workspace also holds files no page shows any more, which stay.
	err = app.DB().NewQuery(`SELECT COUNT(*) FROM {{` + workspaceExportFilesTable + `}} WHERE [[job_id]] = {:job}`).
		Bind(dbx.Params{"job": jobID}).Row(&going.Files)
	return &sent, err
}

// countWorkspaceMoveArrival counts what a move brought in, once, before its
// history's files join it.
func (r *durableJobRunner) countWorkspaceMoveArrival(job storedJob, payload workspaceImportJobPayload) error {
	bodies, err := countWorkspaceMoveBodies(r.app, job.WorkspaceID)
	if err != nil {
		return err
	}
	counts, err := countWorkspaceMoveContents(r.app, job.WorkspaceID, nil)
	if err != nil {
		return err
	}
	payload.Arrived = &workspaceMoveArrived{workspaceMoveBodies: bodies, Counts: &counts}
	return r.updateWorkspaceImportPayload(r.app, job, payload, job.Cursor, job.Processed, false)
}

// workspaceMoveReportOf compares what a move took with what the new server
// says came in.
func workspaceMoveReportOf(app core.App, standing workspaceMoveStanding, there workspaceMoveInStatus) (workspaceMoveReport, error) {
	report := workspaceMoveReport{Apart: standing.Report.Apart,
		There: workspaceMoveCounts{Pages: there.Pages, Files: there.Files, Comments: there.Comments}}
	now, err := countWorkspaceMoveContents(app, standing.WorkspaceID, nil)
	if err != nil {
		return report, err
	}
	sent := standing.Report.Sent
	if sent == nil || sent.Going == nil {
		report.Here = now
		return report, nil
	}
	report.Here, report.Stays, report.FilesOut = *sent.Going, sent.Stays.Pages, sent.FilesOut
	// One that took changes here again says which itself (Apart).
	if report.Apart == nil {
		now = now.less(sent.Stays)
		report.Here = workspaceMoveCounts{Pages: max(report.Here.Pages, now.Pages), Rows: new(max(report.Here.rows(), now.rows())),
			Files: report.Here.Files, Comments: max(report.Here.Comments, now.Comments)}
	}
	if there.Arrived != nil && there.Arrived.Counts != nil {
		report.There, report.Compared, report.LeftOut = *there.Arrived.Counts, true, there.Arrived.LeftOut
	}
	return report, nil
}

// workspaceMoveShort is what is missing where a move arrived, or nil, its
// report saying so of the bodies too.
func workspaceMoveShort(sent *workspaceMoveSent, arrived *workspaceMoveArrived, report *workspaceMoveReport) error {
	if sent == nil || arrived == nil || arrived.LeftOut > 0 {
		return nil
	}
	bodies := arrived.Blocks < sent.Blocks || arrived.Pages < sent.Pages
	if !bodies && !(report.Compared && report.There.fewer(report.Here)) {
		return nil
	}
	if bodies {
		report.Here.Bodies, report.There.Bodies = &sent.workspaceMoveBodies, &arrived.workspaceMoveBodies
	}
	return fmt.Errorf("%d of %d pages, %d of %d database items, %d of %d files, %d of %d comments, %d of %d blocks and %d of %d pages with words arrived",
		report.There.Pages, report.Here.Pages, report.There.rows(), report.Here.rows(), report.There.Files, report.Here.Files,
		report.There.Comments, report.Here.Comments, arrived.Blocks, sent.Blocks, arrived.Pages, sent.Pages)
}
