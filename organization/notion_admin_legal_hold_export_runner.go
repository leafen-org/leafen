package organization

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type notionAdminLegalHoldExportItem struct {
	Kind         string          `json:"kind"`
	ID           string          `json:"id"`
	PageID       string          `json:"page_id"`
	CreatedBy    string          `json:"created_by"`
	LastEditedBy string          `json:"last_edited_by"`
	Payload      json.RawMessage `json:"payload"`
}

// A hold's export reads the workspace at one moment, as an evidence export
// does (organization_discovery_moment.go): it used to stop at the first letter
// anyone wrote in the workspace as it was made. Its turns read without the
// write connection, and one taken up again after the server started starts
// over at a new moment.

func applyNotionAdminLegalHoldExportChunk(r *leafen.DurableJobRunner,
	ctx context.Context,
	job leafen.StoredJob,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	payload, err := validNotionAdminLegalHoldExportJob(job)
	if err != nil {
		return failNotionAdminLegalHoldExportJob(
			r.App(), job, leafen.ErrorCodeLegalHoldUnavailable, err,
		)
	}
	if payload.Phase != notionAdminLegalHoldExportPhaseCapture {
		return nil
	}
	if payload.FormatVersion != notionAdminLegalHoldExportPayloadFormat {
		return failNotionAdminLegalHoldExportJob(
			r.App(), job, leafen.ErrorCodeWorkspaceExportSourceChanged, errNotionAdminLegalHoldExportEarlierForm,
		)
	}
	moment, err := leafen.ExportMomentAt(r.App(), job.ID)
	// As many exports reading as may, or the server stopping.
	if errors.Is(err, leafen.ErrExportMomentsTaken) || errors.Is(err, context.Canceled) {
		return r.WaitForExportMoment(job)
	}
	done := false
	// Read as it went on, an export would be of no one time.
	if err == nil && moment == nil {
		err = leafen.ErrLegalHoldUnavailable
	}
	if err == nil {
		done, err = captureNotionAdminLegalHoldExportChunk(r, job, payload, moment)
	}
	if err == nil {
		if done {
			leafen.LetExportMomentGo(r.App(), job.ID)
		}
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
	if err := failNotionAdminLegalHoldExportJob(r.App(), job, leafen.ErrorCodeLegalHoldUnavailable, err); err != nil {
		return err
	}
	leafen.LetExportMomentGo(r.App(), job.ID)
	return nil
}

var errNotionAdminLegalHoldExportEarlierForm = errors.New(
	"Notion Admin legal-hold export was begun in an earlier form",
)

// notionAdminLegalHoldExportBegan marks a moment the parts an export has were
// read at (leafen.ExportMoment.Kept).
type notionAdminLegalHoldExportBegan struct{}

// captureNotionAdminLegalHoldExportChunk reads the export's next window at its
// moment, holding no write, and then keeps it in a short one: whether it was
// the last.
func captureNotionAdminLegalHoldExportChunk(
	r *leafen.DurableJobRunner, job leafen.StoredJob, payload notionAdminLegalHoldExportJobPayload, moment *leafen.ExportMoment,
) (bool, error) {
	_, began := moment.Kept.(notionAdminLegalHoldExportBegan)
	processed, chunkCount, capturedBytes, cursor := job.Processed, job.ChunkCount, job.CapturedBytes, job.Cursor
	if !began {
		processed, chunkCount, capturedBytes, cursor = 0, 0, 0, ""
		payload.AfterKind, payload.AfterID, payload.AfterPageID = "", "", ""
	}
	items, hasMore, err := notionAdminLegalHoldExportWindow(moment.App(), payload)
	if err != nil {
		return false, err
	}
	if len(items) > leafen.ContentCustodianWindowLimit {
		return false, leafen.ErrLegalHoldUnavailable
	}
	wireItems, err := notionAdminLegalHoldExportItems(moment.App(), items)
	if err != nil {
		return false, err
	}
	encoded, err := json.Marshal(wireItems)
	if err != nil {
		return false, errors.Join(leafen.ErrLegalHoldUnavailable, err)
	}
	if len(items) > 0 {
		last := items[len(items)-1]
		// A page's own item names it as its page.
		payload.AfterKind, payload.AfterID, payload.AfterPageID = last.Kind, last.ID, last.PageID
		cursor = last.Kind + ":" + last.ID
		chunkCount++
		capturedBytes += int64(len(encoded))
	}
	processed += len(items)
	now := leafen.DurableJobClockNow(r.Clock()).UTC()
	status, notBefore := leafen.DurableJobStatusQueued, now.Add(leafen.DurableJobReadyDelay).UnixMilli()
	if !hasMore {
		payload.Phase = notionAdminLegalHoldExportPhaseComplete
		status, notBefore = leafen.DurableJobStatusCompleted, now.UnixMilli()
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return false, errors.Join(leafen.ErrLegalHoldUnavailable, err)
	}
	kept := false
	err = r.App().RunInTransaction(func(txApp core.App) error {
		current, err := leafen.LoadStoredJob(txApp, job.ID, "")
		if errors.Is(err, sql.ErrNoRows) ||
			(err == nil && current.Status != leafen.DurableJobStatusQueued) {
			return nil
		}
		if err != nil {
			return err
		}
		if current.PayloadJSON != job.PayloadJSON {
			return leafen.ErrLegalHoldUnavailable
		}
		if !began {
			if _, err := txApp.DB().NewQuery(`DELETE FROM {{leafen_job_chunks}} WHERE [[job_id]] = {:jobId}`).
				Bind(dbx.Params{"jobId": current.ID}).Execute(); err != nil {
				return err
			}
		}
		if len(items) > 0 {
			digest := sha256.Sum256(encoded)
			result, err := txApp.DB().NewQuery(`
				INSERT INTO {{leafen_job_chunks}}
					([[job_id]], [[chunk_index]], [[item_count]], [[cursor]], [[sha256]], [[created]], [[data_json]])
				VALUES
					({:jobId}, {:chunkIndex}, {:itemCount}, {:cursor}, {:sha256}, {:created}, {:data})
				ON CONFLICT ([[job_id]], [[chunk_index]]) DO NOTHING
			`).Bind(dbx.Params{
				"jobId": current.ID, "chunkIndex": chunkCount,
				"itemCount": len(items), "cursor": cursor,
				"sha256": hex.EncodeToString(digest[:]), "created": now.UnixMilli(),
				"data": string(encoded),
			}).Execute()
			if err != nil {
				return err
			}
			if inserted, err := result.RowsAffected(); err != nil || inserted != 1 {
				return errors.Join(leafen.ErrLegalHoldUnavailable, err)
			}
		}
		result, err := txApp.DB().NewQuery(`
			UPDATE {{leafen_jobs}}
			SET [[status]] = {:status}, [[payload_json]] = {:payload},
				[[cursor]] = {:cursor}, [[processed_items]] = {:processed},
				[[total_items]] = CASE WHEN {:done} = 1 THEN {:processed} ELSE [[total_items]] END,
				[[chunk_count]] = {:chunkCount}, [[captured_bytes]] = {:capturedBytes},
				[[not_before]] = {:notBefore}, [[updated]] = {:updated}
			WHERE [[id]] = {:id} AND [[status]] = 'queued'
		`).Bind(dbx.Params{
			"id": current.ID, "status": status, "payload": string(payloadJSON),
			"cursor": cursor, "processed": processed, "done": leafen.BoolInt(!hasMore),
			"chunkCount": chunkCount, "capturedBytes": capturedBytes,
			"notBefore": notBefore, "updated": now.UnixMilli(),
		}).Execute()
		if err != nil {
			return err
		}
		updated, err := result.RowsAffected()
		if err != nil || updated != 1 {
			return errors.Join(leafen.ErrLegalHoldUnavailable, err)
		}
		kept = true
		return nil
	})
	if err != nil {
		return false, err
	}
	if kept {
		moment.Kept = notionAdminLegalHoldExportBegan{}
	}
	// One ended another way meanwhile reads no more either.
	return !kept || !hasMore, nil
}

// notionAdminLegalHoldExportWindow is the next items of what the hold keeps
// after the payload's cursor, and whether there are more.
func notionAdminLegalHoldExportWindow(app core.App, payload notionAdminLegalHoldExportJobPayload) ([]leafen.ContentCustodianItem, bool, error) {
	var pages legalHoldPageIDsAfter
	switch {
	case payload.Whole:
		pages = legalHoldWholeWorkspacePageIDs(app, payload.WorkspaceID)
	case len(payload.CustodianIDs)+len(payload.PageIDs) > 0 || payload.Moved:
		var err error
		if pages, err = legalHoldKeptPageIDs(
			app, payload.OrganizationID, payload.LegalHoldID, payload.WorkspaceID,
			payload.CustodianIDs, payload.PageIDs, payload.Moved,
		); err != nil {
			return nil, false, err
		}
	}
	if pages == nil {
		return []leafen.ContentCustodianItem{}, false, nil
	}
	return listLegalHoldHeldPagesWindow(
		app, payload.WorkspaceID, pages, payload.AfterKind, payload.AfterID, payload.AfterPageID,
	)
}

func notionAdminLegalHoldExportItems(
	app core.App, items []leafen.ContentCustodianItem,
) ([]notionAdminLegalHoldExportItem, error) {
	pageIDs := []string{}
	for _, item := range items {
		if item.Kind == "page" {
			pageIDs = append(pageIDs, item.ID)
		}
	}
	// A database's row carries the values it keeps with its page.
	rowValues, err := leafen.LegalHoldRowPageProperties(app, pageIDs)
	if err != nil {
		return nil, errors.Join(leafen.ErrLegalHoldUnavailable, err)
	}
	words, err := notionAdminLegalHoldExportWords(app, items)
	if err != nil {
		return nil, errors.Join(leafen.ErrLegalHoldUnavailable, err)
	}
	result := make([]notionAdminLegalHoldExportItem, 0, len(items))
	for _, item := range items {
		payload := json.RawMessage(item.Payload)
		// Who made or last edited an item is as kept: a page the server made
		// for a workspace names nobody, and a hold on the workspace keeps it.
		if item.Kind == "" || item.ID == "" || item.PageID == "" || !json.Valid(payload) {
			return nil, leafen.ErrLegalHoldUnavailable
		}
		more := map[string]any{}
		if values, row := rowValues[item.ID]; row && item.Kind == "page" {
			more["properties"] = values
		} else if item.Kind == "block" {
			more = words[item.ID]
		}
		if len(more) > 0 {
			fields := map[string]json.RawMessage{}
			if err := json.Unmarshal(payload, &fields); err != nil {
				return nil, errors.Join(leafen.ErrLegalHoldUnavailable, err)
			}
			for field, value := range more {
				if fields[field], err = json.Marshal(value); err != nil {
					return nil, errors.Join(leafen.ErrLegalHoldUnavailable, err)
				}
			}
			if payload, err = json.Marshal(fields); err != nil {
				return nil, errors.Join(leafen.ErrLegalHoldUnavailable, err)
			}
		}
		result = append(result, notionAdminLegalHoldExportItem{
			Kind: item.Kind, ID: item.ID, PageID: item.PageID,
			CreatedBy: item.CreatedBy, LastEditedBy: item.LastEditedBy,
			Payload: payload,
		})
	}
	return result, nil
}

// notionAdminLegalHoldExportWords is what each block among the items says and
// where its links go, by its ID, as an evidence export has them: a line's text
// is in its page's document, and its content alone says nothing of it.
func notionAdminLegalHoldExportWords(app core.App, items []leafen.ContentCustodianItem) (map[string]map[string]any, error) {
	onPage := map[string][]leafen.WordedBlock{}
	for _, item := range items {
		if item.Kind != "block" {
			continue
		}
		block := struct {
			Type    string          `json:"type"`
			Content json.RawMessage `json:"content"`
		}{}
		if err := json.Unmarshal([]byte(item.Payload), &block); err != nil {
			return nil, err
		}
		onPage[item.PageID] = append(onPage[item.PageID], leafen.WordedBlock{ID: item.ID, Type: block.Type, Content: string(block.Content)})
	}
	words := map[string]map[string]any{}
	for pageID, blocks := range onPage {
		said, missed, err := leafen.BlocksWords(app, pageID, blocks, organizationDiscoveryDocumentMostBytes)
		if err != nil {
			return nil, err
		}
		for id, block := range said {
			words[id] = map[string]any{"plainText": block.Words}
			if len(block.Links) > 0 {
				words[id][discoveryLinksKey] = block.Links
			}
		}
		for _, id := range missed {
			words[id]["textUnread"] = true
		}
	}
	return words, nil
}

func failNotionAdminLegalHoldExportJob(
	app core.App,
	job leafen.StoredJob,
	errorCode string,
	cause error,
) error {
	reference := leafen.NewDiagnosticReference()
	result, err := app.DB().NewQuery(`
		UPDATE {{leafen_jobs}}
		SET [[status]] = 'failed', [[error_code]] = {:errorCode},
			[[diagnostic_reference]] = {:reference}, [[attempt]] = [[attempt]] + 1,
			[[updated]] = {:updated}
		WHERE [[id]] = {:id} AND [[status]] = 'queued'
	`).Bind(dbx.Params{
		"id": job.ID, "errorCode": errorCode, "reference": reference,
		"updated": time.Now().UTC().UnixMilli(),
	}).Execute()
	if err != nil {
		return errors.Join(leafen.ErrLegalHoldUnavailable, err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return errors.Join(leafen.ErrLegalHoldUnavailable, err)
	}
	if updated == 1 {
		leafen.LogDurableJobDiagnostic(
			app, errorCode, reference, job.ID,
			"notion-admin-legal-hold-export.run", "terminal", cause,
		)
	}
	return nil
}
