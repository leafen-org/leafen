package app

import (
	"context"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace moved here by a version that named only some of its people
// anew keeps the old server's accounts in the rest: whom a button notifies
// or gives a page to, whom an automation waits for, whom a to-do is given
// to, whom a view filters on. The move's import keeps who each of them was
// there and the account here they were paired with
// (workspaceImportJobPayload.People), so when a server starts, each such
// workspace is gone over once and what still names an account of the old
// server names the one here, or the stand-in of someone not paired. It is
// Leafen's own upkeep: no page reads as edited by it, and nothing is taken
// away. An ID that is an account of this server's too is that account's and
// stays.

// nameMovedWorkspacesPeople goes over the workspaces moved here whose people
// aren't all named yet. One it couldn't finish is gone over at the next
// start.
func nameMovedWorkspacesPeople(ctx context.Context, app core.App, ygo *pocketBaseYgoPersistence) {
	jobs, err := movedWorkspacesToName(app)
	if err != nil { // dropped read: a start's upkeep only; unread, the next start reads them again
		return
	}
	for _, job := range jobs {
		// One that moved on takes no changes, and is named where it went.
		if _, moved := workspaceMovedTo(app, job.WorkspaceID); moved {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		pages, err := nameMovedWorkspacePeople(ctx, app, ygo, job.ID, job.WorkspaceID)
		if err != nil {
			app.Logger().Warn("moved workspace: its people couldn't all be named", "workspaceId", job.WorkspaceID, "error", err)
		} else if pages > 0 {
			app.Logger().Info("moved workspace: its people are named", "workspaceId", job.WorkspaceID, "pages", pages)
		}
	}
}

type movedWorkspaceToName struct {
	ID          string `db:"id"`
	WorkspaceID string `db:"workspace_id"`
}

// movedWorkspacesToName are the moves here whose people aren't all named yet,
// by the import that brought each.
func movedWorkspacesToName(app core.App) ([]movedWorkspaceToName, error) {
	jobs := []movedWorkspaceToName{}
	err := app.DB().NewQuery(`SELECT [[job]].[[id]], [[job]].[[workspace_id]] FROM {{leafen_jobs}} AS [[job]]
		JOIN {{leafen_workspaces}} AS [[workspace]] ON [[workspace]].[[id]] = [[job]].[[workspace_id]]
		WHERE [[job]].[[kind]] = {:kind} AND [[job]].[[status]] = {:completed} AND json_array_length([[job]].[[payload_json]], '$.people') > 0
			AND json_extract([[job]].[[payload_json]], '$.peopleNamed') IS NULL
		ORDER BY [[job]].[[id]]`).Bind(dbx.Params{"kind": workspaceImportJobKind, "completed": durableJobStatusCompleted}).All(&jobs)
	return jobs, err
}

func nameMovedWorkspacePeople(ctx context.Context, app core.App, ygo *pocketBaseYgoPersistence, jobID, workspaceID string) (int, error) {
	people, err := movedPeopleNamedHere(app, jobID, workspaceID)
	if err != nil {
		return 0, err
	}
	pages := []peopleNamedPage{}
	if len(people) > 0 {
		workspace, err := app.FindRecordById(workspacesCollection, workspaceID)
		if err != nil {
			return 0, err
		}
		system := systemJobSubjectFor(workspace)
		if pages, err = pagesNamingPeople(ctx, app, workspaceID, people); err != nil {
			return 0, err
		}
		for _, page := range pages {
			if err := ygo.namePeopleOnPage(ctx, system, "moved-people:"+jobID+":"+page.id, page.id, page.people); err != nil && !isPermissionDenied(err) && !isRecordMissing(err) {
				return 0, err
			}
			if !waitUnlessStopped(ctx, 0) {
				return 0, ctx.Err()
			}
		}
	}
	return len(pages), app.RunInTransaction(func(txApp core.App) error {
		waiting, err := loadPeopleRuleWaiting(txApp, workspaceID)
		if err != nil {
			return err
		}
		if err := nameWorkspacePeopleApart(txApp, workspaceID, people, waiting); err != nil {
			return err
		}
		_, err = txApp.DB().NewQuery(`UPDATE {{leafen_jobs}} SET [[payload_json]] = json_set([[payload_json]], '$.peopleNamed', json('true'))
			WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": jobID}).Execute()
		return err
	})
}

// movedPeopleNamedHere are who the accounts of the server a workspace moved
// from are here, by the import that brought it: the account paired in the
// move or since (imported_people_pairs.go), or the stand-in.
func movedPeopleNamedHere(app core.App, jobID, workspaceID string) (peopleNamedHere, error) {
	raw := ""
	if err := app.DB().NewQuery(`SELECT json_extract([[payload_json]], '$.people') FROM {{leafen_jobs}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": jobID}).Row(&raw); err != nil {
		return nil, err
	}
	moved := []workspaceImportPerson{}
	if err := json.Unmarshal([]byte(raw), &moved); err != nil {
		return nil, err
	}
	paired := []struct {
		Source string `db:"source_id"`
		Target string `db:"target_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[source_id]], [[target_id]] FROM {{leafen_imported_people_pairs}} WHERE [[workspace_id]] = {:workspaceId}`).
		Bind(dbx.Params{"workspaceId": workspaceID}).All(&paired); err != nil {
		return nil, err
	}
	since := map[string]string{}
	for _, pair := range paired {
		since[pair.Source] = pair.Target
	}
	people := peopleNamedHere{}
	for _, person := range moved {
		// One its workspace kept by name is kept by that ID here too.
		if len(person.SourceID) != workspaceMoveAccountIDLength || person.TargetID == person.SourceID {
			continue
		}
		here := person.TargetID
		if here == "" {
			here = workspaceImportStandInID(person.SourceID)
			if member := since[here]; member != "" {
				here = member
			}
		}
		people[person.SourceID] = here
	}
	accounts := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{users}} WHERE [[id]] IN (SELECT json_extract([[person]].[[value]], '$.sourceId') FROM json_each({:people}) AS [[person]])`).
		Bind(dbx.Params{"people": raw}).Column(&accounts); err != nil {
		return nil, err
	}
	for _, account := range accounts {
		delete(people, account)
	}
	return people, nil
}
