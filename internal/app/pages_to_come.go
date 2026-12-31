package app

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Pages a person's change puts in a body before they are there: the copies
// of sub-pages pasted, and the sub-pages cut, which come back from the trash.
// Each stands in the body from that change on as a link to the page it is
// made of, marked pageToCome, and the change leaves with this job what makes
// them, one after another (pages_to_come_job.go), so all of them come whether
// or not the page that pasted them stays open. A copy takes its link's own
// ID, a cut page the link's place.
//
// Before, the page that pasted them asked for each once the one before it was
// made: of 60 pasted, 9 came for a person who opened another page three
// seconds later, and nothing said the rest hadn't; of 40 cut, 29 stayed in
// the trash alone once the tab was closed.

const (
	pagesToComeJobKind = "pages-to-come"

	maxPagesToComeNamedIn = 1_000

	// What became of the pages that couldn't come, the job's error code once
	// it is done: links to the pages still, back where they were cut from, or
	// in the trash.
	errorCodePagesToComeLinked  = "LEAFEN_PAGES_TO_COME_LINKED"
	errorCodePagesToComePutBack = "LEAFEN_PAGES_TO_COME_PUT_BACK"
	errorCodePagesToComeInTrash = "LEAFEN_PAGES_TO_COME_IN_TRASH"
)

// pageToComeItem is one page of the job: the block holding its place, the
// page it is made of, and what was asked of it.
type pageToComeItem struct {
	BlockID      string          `json:"blockId"`
	SourcePageID string          `json:"sourcePageId"`
	Asked        graphPageToCome `json:"asked"`
	// Row is where a database's item cut was in it, which taking its paste back needs.
	Row *jobCutRow `json:"row,omitempty"`
}

// pagesToComePayload is what the job was asked for; changes of the same
// paste add to it, and nothing takes from it.
type pagesToComePayload struct {
	jobConnection
	Items []pageToComeItem `json:"items"`
}

// pagesToComeProgress is where the job is, apart from what it was asked for,
// which a long paste makes long.
type pagesToComeProgress struct {
	// Next is the first item not begun; Begun are those whose copies are made
	// now, by their places among the items.
	Next  int                 `json:"next"`
	Begun []pageToComeCopying `json:"begun,omitempty"`
	// Tries counts the looks at the next item that found it held or failed.
	Tries int `json:"tries,omitzero"`
	// Named is the first item the blocks beside it are still to name the copy of.
	Named int `json:"named,omitzero"`
	// Left are the pages that couldn't come, by what became of them.
	Left pagesToComeLeft `json:"left,omitzero"`
}

type pageToComeCopying struct {
	Item  int    `json:"item"`
	JobID string `json:"jobId"`
}

type pagesToComeLeft struct {
	Linked  int `json:"linked,omitzero"`
	PutBack int `json:"putBack,omitzero"`
	InTrash int `json:"inTrash,omitzero"`
}

func (left pagesToComeLeft) count() int { return left.Linked + left.PutBack + left.InTrash }

// code says what became of the pages that couldn't come, the one to look
// after first: in the trash, back where they were cut from, or links still.
func (left pagesToComeLeft) code() string {
	switch {
	case left.InTrash > 0:
		return errorCodePagesToComeInTrash
	case left.PutBack > 0:
		return errorCodePagesToComePutBack
	case left.Linked > 0:
		return errorCodePagesToComeLinked
	}
	return ""
}

// pagesToComeJobID names the job of one paste into a page, which the page
// that pasted knows without being told (web lib/pagesToCome.ts).
func pagesToComeJobID(actorID, pageID, batchID string) string {
	return derivedPageID(pagesToComeJobKind, actorID, pageID, batchID)
}

// normalizeGraphPageToCome checks what a new block asks to come in its place.
func normalizeGraphPageToCome(block *graphBlock) error {
	asked := block.PageToCome
	if asked == nil {
		return nil
	}
	target := struct {
		ChildPageID string `json:"childPageId"`
	}{}
	if block.Type != graphBlockTypeLinkToPage || json.Unmarshal(block.Content, &target) != nil ||
		!validPageRecordID(target.ChildPageID) || !validPageRecordID(block.ID) {
		return graphRefused(errorCodeGraphInvalid, "Check the page to come.",
			"pageToCome goes with a new link_to_page block naming in childPageId the page it is made of")
	}
	if problem := newIDProblem("pageToCome.batchId", asked.BatchID, maxGraphIdentifierLength); problem != "" {
		return graphRefused(errorCodeGraphInvalid, "Check the page to come.", "%s", problem)
	}
	for _, list := range []struct {
		field string
		ids   []string
		most  int
	}{{"besideRequestIds", asked.BesideRequestIDs, maxPageDuplicationBesideCopies}, {"namedIn", asked.NamedIn, maxPagesToComeNamedIn}} {
		if len(list.ids) > list.most {
			return graphRefused(errorCodeGraphInvalid, "Check the page to come.", "pageToCome.%s names %d, over %d", list.field, len(list.ids), list.most)
		}
		for index, id := range list.ids {
			if problem := identifierFieldProblem("pageToCome."+list.field+"["+strconv.Itoa(index)+"]", id, maxGraphBlockIdentifierLength, true); problem != "" {
				return graphRefused(errorCodeGraphInvalid, "Check the page to come.", "%s", problem)
			}
		}
	}
	return nil
}

// pageToComeOf is the item a new block of a change leaves with the job, if
// it is one.
func pageToComeOf(block *graphBlock, exists bool) (pageToComeItem, bool) {
	if block.PageToCome == nil || exists || block.Type != graphBlockTypeLinkToPage {
		return pageToComeItem{}, false
	}
	target := struct {
		ChildPageID string `json:"childPageId"`
	}{}
	if json.Unmarshal(block.Content, &target) != nil || target.ChildPageID == "" {
		return pageToComeItem{}, false
	}
	return pageToComeItem{BlockID: block.ID, SourcePageID: target.ChildPageID, Asked: *block.PageToCome}, true
}

// leavePagesToCome leaves the items with their paste's job, made with the
// change they came in; one its paste left already takes them after its
// others and goes on, as a paste sent in several changes does, and one taken
// back and made again.
func leavePagesToCome(app core.App, actorID, workspaceID, pageID string, items []pageToComeItem) error {
	for len(items) > 0 {
		batchID := items[0].Asked.BatchID
		var batch, others []pageToComeItem
		for _, item := range items {
			if item.Asked.BatchID == batchID {
				batch = append(batch, item)
			} else {
				others = append(others, item)
			}
		}
		if err := leavePagesToComeBatch(app, actorID, workspaceID, pageID, batchID, batch); err != nil {
			return err
		}
		items = others
	}
	return nil
}

func leavePagesToComeBatch(app core.App, actorID, workspaceID, pageID, batchID string, items []pageToComeItem) error {
	if err := noteCutRows(app, items); err != nil {
		return err
	}
	jobID, now := pagesToComeJobID(actorID, pageID, batchID), time.Now().UTC().UnixMilli()
	job, err := loadStoredJob(app, jobID, actorID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err != nil {
		payload, err := jobPayload(app, pagesToComePayload{Items: items})
		if err != nil {
			return err
		}
		requestID := pagesToComeJobKind + ":" + jobID
		_, err = app.DB().NewQuery(`
			INSERT INTO {{leafen_jobs}}
				([[id]], [[owner]], [[workspace_id]], [[request_id]], [[request_hash]], [[kind]], [[page_id]],
				 [[status]], [[error_code]], [[not_before]], [[created]], [[updated]], [[payload_json]], [[cursor]],
				 [[processed_items]], [[total_items]], [[attempt]], [[max_attempts]], [[chunk_count]])
			VALUES ({:id}, {:owner}, {:workspaceId}, {:requestId}, {:requestHash}, {:kind}, {:pageId},
				'queued', '', {:now}, {:now}, {:now}, {:payload}, '', 0, {:total}, 0, {:maxAttempts}, 0)
		`).Bind(dbx.Params{
			"id": jobID, "owner": actorID, "workspaceId": workspaceID, "requestId": requestID,
			"requestHash": automationDigest(requestID), "kind": pagesToComeJobKind, "pageId": pageID, "now": now,
			"payload": string(payload), "total": len(items), "maxAttempts": defaultDurableJobMaxAttempts,
		}).Execute()
		return err
	}
	payload, progress, err := decodePagesToCome(job.PayloadJSON, job.Cursor)
	if err != nil {
		return err
	}
	if job.Status != durableJobStatusQueued {
		// Those it left out before were told of.
		progress.Left = pagesToComeLeft{}
	}
	payload.Items = append(payload.Items, items...)
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	cursor, err := json.Marshal(progress)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_jobs}}
		SET [[payload_json]]={:payload}, [[cursor]]={:cursor}, [[total_items]]={:total}, [[status]]='queued', [[error_code]]='',
			[[diagnostic_reference]]='', [[not_before]]={:now}, [[updated]]={:now}
		WHERE [[id]]={:id}
	`).Bind(dbx.Params{
		"payload": string(encoded), "cursor": string(cursor), "total": len(payload.Items), "now": now, "id": jobID,
	}).Execute()
	return err
}

// markPagesToCome tells a page's reader which of its links hold the place of
// a page still to come, as the change that put them there said it.
func markPagesToCome(app core.App, pageID string, items []graphReadItem) error {
	links := map[string]map[string]any{}
	for _, item := range items {
		if item.Kind == graphReadKindBlock && item.Value["type"] == graphBlockTypeLinkToPage {
			if id, ok := item.Value["id"].(string); ok {
				links[id] = item.Value
			}
		}
	}
	if len(links) == 0 {
		return nil
	}
	jobs := []struct {
		Payload string `db:"payload_json"`
		Cursor  string `db:"cursor"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[payload_json]], [[cursor]] FROM {{leafen_jobs}}
		WHERE [[page_id]]={:pageId} AND [[kind]]={:kind} AND [[status]]='queued'
	`).Bind(dbx.Params{"pageId": pageID, "kind": pagesToComeJobKind}).All(&jobs); err != nil {
		return err
	}
	for _, job := range jobs {
		payload, progress, err := decodePagesToCome(job.Payload, job.Cursor)
		if err != nil {
			return err
		}
		for index, item := range payload.Items {
			value, here := links[item.BlockID]
			if here && (index >= progress.Next || slices.ContainsFunc(progress.Begun, func(copying pageToComeCopying) bool { return copying.Item == index })) {
				value["pageToCome"] = item.Asked
			}
		}
	}
	return nil
}

func decodePagesToCome(payloadJSON, cursor string) (pagesToComePayload, pagesToComeProgress, error) {
	payload, progress := pagesToComePayload{}, pagesToComeProgress{}
	err := json.Unmarshal([]byte(payloadJSON), &payload)
	if err == nil && cursor != "" {
		err = json.Unmarshal([]byte(cursor), &progress)
	}
	return payload, progress, err
}

// followCutPages has a change name the pages cut and brought to a page by
// their own blocks where it names the blocks that held their places: taken
// away, moved or put after by someone whose screen hadn't the page yet, as an
// undo of the paste pressed right as it came, the page is what they meant.
// The change's own operations stay as sent.
func followCutPages(app core.App, pageID string, operations []graphOperation) ([]graphOperation, error) {
	named := map[string]struct{}{}
	for _, operation := range operations {
		switch {
		case operation.Deletion != nil:
			named[operation.Deletion.BlockID] = struct{}{}
		case operation.Move != nil:
			named[operation.Move.BlockID] = struct{}{}
			if operation.Move.AfterID != nil {
				named[*operation.Move.AfterID] = struct{}{}
			}
		case operation.Block != nil && operation.Block.AfterID != nil:
			named[*operation.Block.AfterID] = struct{}{}
		}
	}
	if len(named) == 0 {
		return operations, nil
	}
	came, err := cutPagesAtPlaces(app, pageID, referenceIDs(named))
	if err != nil || len(came) == 0 {
		return operations, err
	}
	follow := func(id string) string { return cmp.Or(came[id], id) }
	followAfter := func(id *string) *string {
		if id == nil {
			return nil
		}
		after := follow(*id)
		return &after
	}
	followed := make([]graphOperation, len(operations))
	for index, operation := range operations {
		switch {
		case operation.Deletion != nil:
			deletion := *operation.Deletion
			deletion.BlockID = follow(deletion.BlockID)
			operation.Deletion = &deletion
		case operation.Move != nil:
			move := *operation.Move
			move.BlockID, move.AfterID = follow(move.BlockID), followAfter(move.AfterID)
			operation.Move = &move
		case operation.Block != nil:
			block := *operation.Block
			block.AfterID = followAfter(block.AfterID)
			operation.Block = &block
		}
		followed[index] = operation
	}
	return followed, nil
}

// cutPagesAtPlaces are the pages that took the places these blocks held in
// the page's body, by block: those gone from it whose page cut stands there.
func cutPagesAtPlaces(app core.App, pageID string, blockIDs []string) (map[string]string, error) {
	came := map[string]string{}
	var pasted int
	if err := app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_jobs}} WHERE [[page_id]]={:pageId} AND [[kind]]={:kind})
	`).Bind(dbx.Params{"pageId": pageID, "kind": pagesToComeJobKind}).Row(&pasted); err != nil || pasted == 0 {
		return came, err
	}
	encoded, err := json.Marshal(blockIDs)
	if err != nil {
		return nil, err
	}
	brought := []struct {
		BlockID string `db:"block_id"`
		PageID  string `db:"brought_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT json_extract([[item]].[[value]], '$.blockId') AS [[block_id]], json_extract([[item]].[[value]], '$.sourcePageId') AS [[brought_id]]
		FROM {{leafen_jobs}} AS [[job]], json_each([[job]].[[payload_json]], '$.items') AS [[item]]
		WHERE [[job]].[[page_id]]={:pageId} AND [[job]].[[kind]]={:kind}
			AND json_extract([[item]].[[value]], '$.asked.moves')=1
			AND json_extract([[item]].[[value]], '$.blockId') IN (SELECT [[value]] FROM json_each({:ids}))
			AND NOT EXISTS (SELECT 1 FROM {{leafen_blocks}} AS [[place]] WHERE [[place]].[[id]]=json_extract([[item]].[[value]], '$.blockId'))
			AND EXISTS (SELECT 1 FROM {{leafen_blocks}} AS [[standing]]
				WHERE [[standing]].[[id]]=json_extract([[item]].[[value]], '$.sourcePageId') AND [[standing]].[[page_id]]={:pageId})
	`).Bind(dbx.Params{"pageId": pageID, "kind": pagesToComeJobKind, "ids": string(encoded)}).All(&brought); err != nil {
		return nil, err
	}
	for _, one := range brought {
		came[one.BlockID] = one.PageID
	}
	return came, nil
}
