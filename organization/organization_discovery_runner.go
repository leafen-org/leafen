package organization

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func applyOrganizationDiscoveryExport(r *leafen.DurableJobRunner, ctx context.Context, job leafen.StoredJob) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	payload, err := validOrganizationDiscoveryExportJob(job, "")
	if err != nil {
		return failOrganizationDiscoveryExportJob(r.App(), job, leafen.ErrorCodeOrganizationDiscoveryUnavailable, err)
	}
	moment, err := organizationDiscoveryMomentAt(r.App(), job.ID)
	// As many exports reading as may, or the server stopping.
	if errors.Is(err, leafen.ErrExportMomentsTaken) || errors.Is(err, context.Canceled) {
		return r.WaitForExportMoment(job)
	}
	if err == nil && !moment.began {
		payload, err = payload.fromTheStart(moment)
	}
	if err == nil {
		switch payload.Phase {
		case leafen.OrganizationDiscoveryExportPhaseCapture:
			err = captureOrganizationDiscoveryExport(r, job, payload, moment)
		case leafen.OrganizationDiscoveryExportPhasePublish:
			err = publishOrganizationDiscoveryExport(r, job)
		default:
			err = errOrganizationDiscoveryUnavailable
		}
	}
	if err == nil {
		return nil
	}
	// The moment went as it was read, the server stopping: the export starts
	// over at another.
	if moment != nil && moment.Over() {
		return r.WaitForExportMoment(job)
	}
	// A store busy or unavailable is the job runner's to try again from where the export was, never counted
	// (jobs_settle.go): one such turn failed the export.
	if leafen.StorePassing(err) {
		return err
	}
	code := leafen.ErrorCodeOrganizationDiscoveryUnavailable
	if errors.Is(err, errOrganizationDiscoveryTooLarge) {
		code = leafen.ErrorCodeOrganizationDiscoveryTooLarge
	} else if errors.Is(err, errOrganizationDiscoverySourceChanged) {
		code = leafen.ErrorCodeOrganizationDiscoverySourceChanged
	} else if leafen.IsPermissionDenied(err) {
		code = leafen.ErrorCodePermissionDenied
	}
	if err := failOrganizationDiscoveryExportJob(r.App(), job, code, err); err != nil {
		return err
	}
	leafen.LetExportMomentGo(r.App(), job.ID)
	return nil
}

// captureOrganizationDiscoveryExport reads the export's next window at its
// moment, holding no write, and then keeps it in a short one.
func captureOrganizationDiscoveryExport(
	r *leafen.DurableJobRunner, job leafen.StoredJob, payload organizationDiscoveryExportJobPayload, moment *organizationDiscoveryMoment,
) error {
	kept := organizationDiscoveryKept{items: job.Processed, chunks: job.ChunkCount, bytes: job.CapturedBytes}
	if !moment.began {
		kept = organizationDiscoveryKept{}
	}
	doing := organizationDiscoveryDoing(moment, payload)
	items, next, done, err := nextOrganizationDiscoveryWindow(moment.App(), payload, doing)
	if err != nil {
		return err
	}
	if doing.finding {
		if err := moment.found.note(items); err != nil {
			return err
		}
		if items = nil; done {
			next, done = next.wholePages(), false
		}
	}
	if len(items) > leafen.OrganizationDiscoveryItemsPerTurn {
		return errOrganizationDiscoveryUnavailable
	}
	rows := []any{}
	if len(items) > 0 {
		rows = payload.searchNote(kept.items)
	}
	for _, item := range items {
		rows = append(rows, item)
	}
	fragment, err := serializeOrganizationDiscoveryFragment(rows, payload.Format, kept.items)
	if err != nil {
		return err
	}
	hasher, err := leafen.RestoreExportContentHasher(payload.ContentHashState, errOrganizationDiscoveryUnavailable)
	if err != nil {
		return err
	}
	_, _ = hasher.Write([]byte(fragment))
	if next.ContentHashState, err = leafen.EncodeExportContentHasher(hasher, errOrganizationDiscoveryUnavailable); err != nil {
		return err
	}
	if next.Revision++; done {
		next.Phase = leafen.OrganizationDiscoveryExportPhasePublish
	}
	kept.items += len(rows)
	kept.bytes += int64(len(fragment))
	ending, err := organizationDiscoveryEnding(payload.Format, kept.items)
	if err != nil {
		return err
	}
	if kept.items > leafen.OrganizationDiscoveryMaximumItems || kept.bytes+int64(len(ending)) > leafen.OrganizationDiscoveryMaximumBytes {
		return errOrganizationDiscoveryTooLarge
	}
	err = r.App().RunInTransaction(func(txApp core.App) error {
		current, err := leafen.LoadStoredJob(txApp, job.ID, "")
		if errors.Is(err, sql.ErrNoRows) || (err == nil && current.Status != leafen.DurableJobStatusQueued) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := recheckOrganizationDiscoveryAuthority(txApp, current.Owner, payload.OrganizationID); err != nil {
			return err
		}
		if !moment.began {
			if err := dropOrganizationDiscoveryChunks(txApp, current.ID); err != nil {
				return err
			}
		}
		now := time.Now().UTC()
		added, err := insertOrganizationDiscoveryChunks(txApp, current.ID, kept.chunks, fragment, len(rows), now.UnixMilli())
		if err != nil {
			return err
		}
		return updateOrganizationDiscoveryProgress(txApp, job, next, kept.items, kept.chunks+added, kept.bytes, now)
	})
	if err == nil {
		moment.began = true
	}
	return err
}

// organizationDiscoveryKept is what an export has of its file so far.
type organizationDiscoveryKept struct {
	items, chunks int
	bytes         int64
}

func dropOrganizationDiscoveryChunks(app core.App, exportID string) error {
	_, err := app.DB().NewQuery(`DELETE FROM {{leafen_organization_discovery_export_chunks}} WHERE [[export_id]]={:exportId}`).
		Bind(dbx.Params{"exportId": exportID}).Execute()
	return err
}

func updateOrganizationDiscoveryProgress(
	app core.App,
	current leafen.StoredJob,
	payload organizationDiscoveryExportJobPayload,
	processed, chunkCount int,
	capturedBytes int64,
	now time.Time,
) error {
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	cursor, err := json.Marshal(struct {
		WorkspaceIndex int    `json:"workspaceIndex"`
		WorkspaceID    string `json:"workspaceId,omitempty"`
		Entity         string `json:"entity"`
		After          string `json:"after,omitempty"`
	}{payload.WorkspaceIndex, payload.WorkspaceID, payload.Entity, payload.EntityCursor})
	if err != nil {
		return err
	}
	result, err := app.DB().NewQuery(`
		UPDATE {{leafen_jobs}} SET [[payload_json]]={:payload},[[cursor]]={:cursor},
			[[processed_items]]={:processed},[[chunk_count]]={:chunkCount},
			[[captured_bytes]]={:capturedBytes},[[not_before]]={:notBefore},[[updated]]={:updated}
		WHERE [[id]]={:id} AND [[status]]='queued' AND [[payload_json]]={:previousPayload}
	`).Bind(dbx.Params{
		"id": current.ID, "payload": string(payloadJSON), "previousPayload": current.PayloadJSON,
		"cursor": string(cursor), "processed": processed, "chunkCount": chunkCount,
		"capturedBytes": capturedBytes,
		"notBefore":     now.Add(leafen.DurableJobReadyDelay).UnixMilli(), "updated": now.UnixMilli(),
	}).Execute()
	if err != nil {
		return err
	}
	updated, err := result.RowsAffected()
	if err != nil || updated != 1 {
		return errOrganizationDiscoveryUnavailable
	}
	return nil
}

// recheckOrganizationDiscoveryAuthority reads whether the export's maker still
// may make it, as things are now.
func recheckOrganizationDiscoveryAuthority(app core.App, owner, organizationID string) error {
	_, err := leafen.AuthorizeOrganization(app, owner, organizationID, leafen.PermissionOrganizationContentSearch)
	return err
}

func publishOrganizationDiscoveryExport(r *leafen.DurableJobRunner, job leafen.StoredJob) error {
	err := r.App().RunInTransaction(func(txApp core.App) error {
		current, err := leafen.LoadStoredJob(txApp, job.ID, "")
		if errors.Is(err, sql.ErrNoRows) || (err == nil && current.Status != leafen.DurableJobStatusQueued) {
			return nil
		}
		if err != nil {
			return err
		}
		payload, err := validOrganizationDiscoveryExportJob(current, "")
		if err != nil || payload.Phase != leafen.OrganizationDiscoveryExportPhasePublish {
			return errOrganizationDiscoveryUnavailable
		}
		if err := recheckOrganizationDiscoveryAuthority(txApp, current.Owner, payload.OrganizationID); err != nil {
			return err
		}
		suffix, said, err := organizationDiscoverySuffix(payload, current.Processed)
		if err != nil || current.CapturedBytes+int64(len(suffix)) > leafen.OrganizationDiscoveryMaximumBytes ||
			current.Processed+said > leafen.OrganizationDiscoveryMaximumItems {
			return errOrganizationDiscoveryTooLarge
		}
		hasher, err := leafen.RestoreExportContentHasher(payload.ContentHashState, errOrganizationDiscoveryUnavailable)
		if err != nil {
			return err
		}
		if suffix != "" {
			_, _ = hasher.Write([]byte(suffix))
		}
		now := time.Now().UTC().UnixMilli()
		addedChunks, err := insertOrganizationDiscoveryChunks(
			txApp, current.ID, current.ChunkCount, suffix, said, now,
		)
		if err != nil {
			return err
		}
		filterJSON, err := json.Marshal(payload.Filter)
		if err != nil {
			return err
		}
		digest := hex.EncodeToString(hasher.Sum(nil))
		revision := payload.Revision + 1
		_, err = txApp.DB().NewQuery(`
			INSERT INTO {{leafen_organization_discovery_exports}}
				([[id]],[[organization_id]],[[owner_id]],[[mutation_id]],[[request_hash]],[[format]],[[filter_json]],
				 [[status]],[[phase]],[[revision]],[[item_count]],[[byte_count]],[[chunk_count]],[[content_sha256]],
				 [[source_revision]],[[created_at]],[[completed_at]])
			VALUES
				({:id},{:organizationId},{:ownerId},{:mutationId},{:requestHash},{:format},{:filter},
				 'completed','completed',{:revision},{:itemCount},{:byteCount},{:chunkCount},{:sha256},
				 {:sourceRevision},{:createdAt},{:completedAt})
		`).Bind(dbx.Params{
			"id": current.ID, "organizationId": payload.OrganizationID, "ownerId": current.Owner,
			"mutationId": payload.MutationID, "requestHash": payload.RequestHash,
			"format": payload.Format, "filter": string(filterJSON), "revision": revision,
			"itemCount": current.Processed + said, "byteCount": current.CapturedBytes + int64(len(suffix)),
			"chunkCount": current.ChunkCount + addedChunks, "sha256": digest,
			"sourceRevision": payload.SourceRevision, "createdAt": current.Created, "completedAt": now,
		}).Execute()
		if err != nil {
			return err
		}
		// Its audit line is written when the file is served (the download),
		// as the audit log export's: an export no one took exported nothing.
		result, err := txApp.DB().NewQuery(`
			UPDATE {{leafen_jobs}} SET [[status]]='completed',[[updated]]={:updated}
			WHERE [[id]]={:id} AND [[status]]='queued' AND [[payload_json]]={:payload}
		`).Bind(dbx.Params{"id": current.ID, "payload": current.PayloadJSON, "updated": now}).Execute()
		if err != nil {
			return err
		}
		updated, err := result.RowsAffected()
		if err != nil || updated != 1 {
			return errOrganizationDiscoveryUnavailable
		}
		return nil
	})
	if err == nil {
		leafen.LetExportMomentGo(r.App(), job.ID)
	}
	return err
}

func failOrganizationDiscoveryExportJob(app core.App, job leafen.StoredJob, code string, cause error) error {
	reference := leafen.NewDiagnosticReference()
	transitioned := false
	err := app.RunInTransaction(func(txApp core.App) error {
		current, err := leafen.LoadStoredJob(txApp, job.ID, "")
		if errors.Is(err, sql.ErrNoRows) || (err == nil && current.Status != leafen.DurableJobStatusQueued) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := dropOrganizationDiscoveryChunks(txApp, current.ID); err != nil {
			return err
		}
		result, err := txApp.DB().NewQuery(`
			UPDATE {{leafen_jobs}} SET [[status]]='failed',[[error_code]]={:errorCode},
				[[diagnostic_reference]]={:reference},[[attempt]]=[[attempt]]+1,
				[[cursor]]='',[[processed_items]]=0,[[chunk_count]]=0,[[captured_bytes]]=0,[[updated]]={:updated}
			WHERE [[id]]={:id} AND [[status]]='queued'
		`).Bind(dbx.Params{
			"id": current.ID, "errorCode": code, "reference": reference,
			"updated": time.Now().UTC().UnixMilli(),
		}).Execute()
		if err != nil {
			return err
		}
		updated, err := result.RowsAffected()
		if err != nil || updated != 1 {
			return errOrganizationDiscoveryUnavailable
		}
		transitioned = true
		return nil
	})
	if err == nil && transitioned {
		leafen.LogDurableJobDiagnostic(app, code, reference, job.ID, "organization-discovery.export", "terminal", cause)
	}
	return err
}
