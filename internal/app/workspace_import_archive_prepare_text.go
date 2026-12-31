package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/reearth/ygo/crdt"
)

// workspaceImportArchiveTextTurnBlocks is how many of a page's blocks have
// their texts taken out in a turn. Each turn makes the page's text document
// again from its state, so a turn takes many: fifty a turn made a page of
// 10,000 blocks, its state 12 MB, two hundred times over, tens of GB
// allocated in two minutes, and ended a 512 MiB container.
const workspaceImportArchiveTextTurnBlocks = 5000

func (r *durableJobRunner) materializeWorkspaceArchiveTextsTurn(
	job storedJob,
	payload workspaceImportJobPayload,
	db *sql.DB,
	state workspaceImportArchivePreparationState,
	source storedWorkspaceImportSource,
) error {
	tx, err := db.Begin()
	if err != nil {
		return workspaceImportStorageErrorAt(err, "archive-text-map-begin")
	}
	defer tx.Rollback()
	var ygoSequence int
	var encoded string
	err = tx.QueryRow(`
		SELECT sequence, value_json FROM entities
		WHERE kind = ? AND sequence > ? ORDER BY sequence LIMIT 1
	`, workspaceExportItemYgo, state.TextYgoSequence).Scan(&ygoSequence, &encoded)
	if errors.Is(err, sql.ErrNoRows) {
		// The templates' bodies get lines of their own
		// (workspace_import_archive_template_hosts.go).
		hosted, err := hostWorkspaceImportArchiveTemplates(tx, workspaceImportArchiveIDSalt(job.ID, payload), &state.LeftOut)
		if err != nil {
			return err
		}
		state.EntityCounts[workspaceExportItemRowPageBlock] += hosted
		if err := nameWorkspaceImportArchiveDeletedDatabases(tx, workspaceImportArchiveIDSalt(job.ID, payload)); err != nil {
			return err
		}
		if err := orderWorkspaceImportArchiveViews(tx); err != nil {
			return err
		}
		if err := validateWorkspaceImportArchiveReferences(tx); err != nil {
			return err
		}
		// Lines a shared part doesn't bring aren't written, and what the door took
		// out of the others comes after them (pages_bring_in_held.go).
		if err := countBroughtLines(tx, state.EntityCounts); err != nil {
			return err
		}
		if state.EntityCounts[broughtHeldKind], err = lineBroughtHeld(tx); err != nil {
			return err
		}
		state.Phase = workspaceImportArchivePreparePhaseTransform
		state.TotalItems = workspaceImportArchiveOperationCountFromCounts(state.EntityCounts) +
			state.EntityCounts[workspaceExportItemPage]
		// A moved workspace may have no pages; one put in by Settings ›
		// Import brings some.
		if state.TotalItems < 1 && !payload.KeepIDs {
			return workspaceImportInvalid(workspaceExportEntitiesPath + " holds no page to import")
		}
		if err := saveWorkspaceImportArchivePreparationState(tx, state); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return workspaceImportStorageErrorAt(err, "archive-text-map-commit")
		}
		return r.advanceWorkspaceArchivePreparationJob(job, payload)
	}
	if err != nil {
		return workspaceImportStorageErrorAt(err, "archive-text-ygo-read")
	}
	place := fmt.Sprintf("%s line %d (%s)", workspaceExportEntitiesPath, ygoSequence+1, workspaceExportItemYgo)
	value := archiveYgoValue{}
	if json.Unmarshal([]byte(encoded), &value) != nil || value.FormatVersion != ygoDocumentFormatVersion {
		return workspaceImportAt(workspaceImportInvalid("formatVersion isn't the text document format this Leafen reads"), place)
	}
	if _, err := workspaceImportArchiveReference(tx, value.PageID, workspaceExportItemPage); err != nil {
		if workspaceImportRefusal(err) == nil {
			return err
		}
		return workspaceImportAt(workspaceImportInvalid("pageId names no page of the bundle"), place)
	}
	// The structure first, let go before the text document is made: a long
	// page's state is read from the bundle where its line left it
	// (workspace_import_archive_entity_lines.go).
	archivePath := filepath.Join(r.app.DataDir(), workspaceImportDirectory, source.ArchiveStorageKey)
	if structural, found, err := workspaceImportArchiveYgoState(
		archivePath, value.StructuralStateHex, value.StructuralStateAt,
	); err != nil {
		return workspaceImportAt(err, place)
	} else if found && crdt.ApplyUpdateV1(crdt.New(), structural, nil) != nil {
		return workspaceImportAt(workspaceImportInvalid("structuralStateHex isn't a text document update in hexadecimal"), place)
	}
	document := crdt.New()
	if stateBytes, found, err := workspaceImportArchiveYgoState(archivePath, value.StateHex, value.StateAt); err != nil {
		return workspaceImportAt(err, place)
	} else if found && crdt.ApplyUpdateV1(document, stateBytes, nil) != nil {
		return workspaceImportAt(workspaceImportInvalid("stateHex isn't a text document update in hexadecimal"), place)
	}
	rows, err := tx.Query(`
		SELECT sequence, source_id FROM entities
		WHERE kind = ? AND page_id = ? AND sequence > ?
		ORDER BY sequence LIMIT ?
	`, workspaceExportItemBlock, value.PageID, state.TextBlockSequence, workspaceImportArchiveTextTurnBlocks)
	if err != nil {
		return workspaceImportStorageErrorAt(err, "archive-text-block-read")
	}
	// Its words may name another site's pictures (pages_bring_in_gate.go).
	gate := broughtTextGate(tx, ygoSequence, value.PageID)
	count := 0
	lastSequence := state.TextBlockSequence
	for rows.Next() {
		var sequence int
		var blockID string
		if rows.Scan(&sequence, &blockID) != nil {
			rows.Close()
			return workspaceImportInputError()
		}
		if err := stageWorkspaceImportArchiveBlockText(tx, document, blockID, gate); err != nil {
			rows.Close()
			return workspaceImportStorageErrorAt(err, "archive-text-insert")
		}
		lastSequence = sequence
		count++
	}
	if err := rows.Close(); err != nil {
		return workspaceImportStorageErrorAt(err, "archive-text-block-close")
	}
	state.TextBlockSequence = lastSequence
	if count < workspaceImportArchiveTextTurnBlocks {
		state.TextYgoSequence = ygoSequence
		state.TextBlockSequence = -1
	}
	if err := saveWorkspaceImportArchivePreparationState(tx, state); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return workspaceImportStorageErrorAt(err, "archive-text-map-commit")
	}
	return r.advanceWorkspaceArchivePreparationJob(job, payload)
}
