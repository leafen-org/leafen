package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Blocks and pages copied together name each other's copies. A database and
// the sub-page beside it, chosen together and pasted or duplicated, are copied
// by a copy each: the database by a copy of blocks, the page by a page
// duplication after it, which names the copies made beside it
// (besideCopyJobIds). A button in the copied page adds its pages to the
// copied database, a linked database shows it, and a mention of it or of one
// of its pages opens the copy's; and the copied database's pages name the
// page's copy where theirs named the page. Before, the copied page's button
// went on adding its pages to the first database. A sub-page the blocks
// themselves carry reads the copy that started it the same way
// (block_copy_page_links.go).

// pageDuplicationBeside is what a page duplication's payload keeps of the
// copies made beside it: their jobs, and the last of the pages they made, of
// their cells that name pages, and of those of their relations, each by its
// property and row, that it went over (nameCopiesBeside).
type pageDuplicationBeside struct {
	Jobs    []string `json:"besideCopyJobIds,omitempty"`
	Named   string   `json:"besideNamed,omitempty"`
	Cells   string   `json:"besideCells,omitempty"`
	Related string   `json:"besideRelated,omitempty"`
}

func pageDuplicationBesideOf(app core.App, jobID string) (pageDuplicationBeside, error) {
	beside, raw := pageDuplicationBeside{}, ""
	if err := app.DB().NewQuery(`SELECT [[payload_json]] FROM {{leafen_jobs}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": jobID}).Row(&raw); err != nil {
		return beside, err
	}
	_ = json.Unmarshal([]byte(raw), &beside)
	return beside, nil
}

// pageDuplicationBesideRefusal refuses copies named beside a page's that
// aren't: each is a finished copy of blocks of the person's own, into the page
// this copy goes in.
func pageDuplicationBesideRefusal(app core.App, actorID string, input pageDuplicationInput) error {
	if len(input.BesideCopyJobIDs) == 0 {
		return nil
	}
	refused := func(problem string) error {
		return errors.Join(errPageDuplicationInvalid, refusedFor(http.StatusBadRequest, errorCodePageDuplicationInvalid,
			"Check besideCopyJobIds: "+problem+".", apiErrorField{Name: "besideCopyJobIds", Problem: problem}))
	}
	if len(input.BesideCopyJobIDs) > maxPageDuplicationBesideCopies {
		return refused(fmt.Sprintf("at most %d copies", maxPageDuplicationBesideCopies))
	}
	for _, jobID := range input.BesideCopyJobIDs {
		var made bool
		if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_block_move_jobs}} WHERE [[job_id]]={:jobId}
			AND [[actor_id]]={:actorId} AND [[operation]]={:copy} AND [[phase]]={:completed} AND [[destination_page_id]]={:parentId})`).
			Bind(dbx.Params{
				"jobId": jobID, "actorId": actorID, "copy": blockMoveOperationCopy, "completed": blockMovePhaseCompleted, "parentId": input.DestinationParentID,
			}).Row(&made); err != nil {
			return err
		}
		if !made {
			return refused("each names a finished copy of blocks of yours into the page this copy goes in (destinationParentId)")
		}
	}
	return nil
}

// copyJobsBeside are the copies a page's copy names besides what it makes: the
// block copy that carries it, or those made beside it.
func copyJobsBeside(app core.App, jobID string) ([]string, error) {
	parent, raw, beside := "", "", pageDuplicationBeside{}
	err := app.DB().NewQuery(`SELECT [[copy]].[[parent_block_copy_job_id]], [[job]].[[payload_json]] FROM {{leafen_page_duplication_jobs}} [[copy]]
		JOIN {{leafen_jobs}} [[job]] ON [[job]].[[id]]=[[copy]].[[job_id]] WHERE [[copy]].[[job_id]]={:jobId}`).
		Bind(dbx.Params{"jobId": jobID}).Row(&parent, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil || parent != "" {
		return []string{parent}, err
	}
	_ = json.Unmarshal([]byte(raw), &beside)
	return beside.Jobs, nil
}

// pageDuplicationReferenceMappings maps what a copied body names to its
// copies: those the job made, and, of what it didn't copy itself, those of the
// copies beside it (copyJobsBeside). A file is each copy's own.
func pageDuplicationReferenceMappings(app core.App, jobID, kind string, sourceIDs []string) (map[string]string, error) {
	mappings, err := pageDuplicationOwnMappings(app, jobID, kind, sourceIDs)
	if err != nil || kind == "file" || len(mappings) == len(sourceIDs) {
		return mappings, err
	}
	jobs, err := copyJobsBeside(app, jobID)
	if err != nil {
		return nil, err
	}
	for _, job := range jobs {
		found, err := pageDuplicationOwnMappings(app, job, kind, sourceIDs)
		if err != nil {
			return nil, err
		}
		for sourceID, targetID := range found {
			if _, mapped := mappings[sourceID]; !mapped {
				mappings[sourceID] = targetID
			}
		}
	}
	return mappings, nil
}

// nameCopiesBeside has the copies made beside a page's, and the block copy that
// carries it, name what the page's copy made of what they name, and says
// whether they all do. They were copied before it was; a turn does as much as
// it has time for, and keeps how far it got.
func nameCopiesBeside(app core.App, job storedPageDuplicationJob) (bool, error) {
	beside, err := pageDuplicationBesideOf(app, job.ID)
	if err != nil {
		return false, err
	}
	deadline := time.Now().Add(pageDuplicationTurnBudget)
	done, err := nameTablesCopiedBeside(app, job, &beside, deadline)
	if err == nil && done {
		done, err = namePagesCopiedBeside(app, job, &beside, deadline)
	}
	if err != nil || done {
		return done, err
	}
	reached, err := json.Marshal(beside)
	if err != nil {
		return false, err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_jobs}} SET [[payload_json]]=json_patch([[payload_json]],{:reached}) WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": job.ID, "reached": string(reached)}).Execute()
	return false, err
}

// pagesCopiedBesidePerTurn is how many pages namePagesCopiedBeside takes at
// once.
const pagesCopiedBesidePerTurn = 32

// namePagesCopiedBeside points the database pages the copies beside a page's
// made at that page's copy, and at those under it, where their bodies name the
// pages it copied, and says whether they all do.
func namePagesCopiedBeside(app core.App, job storedPageDuplicationJob, beside *pageDuplicationBeside, deadline time.Time) (bool, error) {
	if len(beside.Jobs) == 0 {
		return true, nil
	}
	encoded, err := json.Marshal(beside.Jobs)
	if err != nil {
		return false, err
	}
	for {
		pages := []string{}
		// CROSS JOIN steps from the pages copied, by who names each.
		if err := app.DB().NewQuery(`
			SELECT DISTINCT [[made]].[[target_id]] FROM {{leafen_page_duplication_identity_map}} [[copied]]
			CROSS JOIN {{leafen_block_page_references}} [[named]]
				ON [[named]].[[workspace_id]]={:workspaceId} AND [[named]].[[target_page_id]]=[[copied]].[[source_id]]
			CROSS JOIN {{leafen_page_duplication_identity_map}} [[made]]
				ON [[made]].[[job_id]] IN (SELECT [[value]] FROM json_each({:jobs})) AND [[made]].[[kind]]='row'
				AND [[made]].[[target_id]]=[[named]].[[source_page_id]]
			WHERE [[copied]].[[job_id]]={:jobId} AND [[copied]].[[kind]] IN ('page','row') AND [[made]].[[target_id]]>{:after}
				AND EXISTS (SELECT 1 FROM {{leafen_blocks}} WHERE [[id]]=[[named]].[[block_id]])
			ORDER BY [[made]].[[target_id]] LIMIT {:limit}
		`).Bind(dbx.Params{
			"workspaceId": job.WorkspaceID, "jobs": string(encoded), "jobId": job.ID, "after": beside.Named, "limit": pagesCopiedBesidePerTurn,
		}).Column(&pages); err != nil {
			return false, err
		}
		for _, pageID := range pages {
			if err := nameRowPageCopiesOf(app, job.ActorID, pageID, []string{job.ID}); err != nil {
				return false, err
			}
			beside.Named = pageID
			if time.Now().After(deadline) {
				return false, nil
			}
		}
		if len(pages) < pagesCopiedBesidePerTurn {
			return true, nil
		}
	}
}
