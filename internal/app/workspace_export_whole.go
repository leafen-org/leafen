package app

import (
	"errors"
	"fmt"
	"strconv"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An export ends as complete only when it took everything people wrote that
// it was to take: when a window's cursor lost its place, lines of a long
// body stayed out of the file and the export said nothing. Each page's blocks
// are held against the page as they come (workspace_export_page_whole.go).
// Whole pages and items are counted too as they are read and, once the last
// window is in, held against a count of the same stages that reads no
// windows, at the same moment (workspace_export_moment.go): people's edits
// never come between the two.

// workspaceExportTaken is what an export has taken so far.
type workspaceExportTaken struct {
	// Read are the items its windows read, by kind, those its file then
	// leaves out as naming a database out of sight among them.
	Read map[string]int `json:"read,omitempty"`
	// Bodies are the bodies in its file, which a move compares with those
	// that arrived.
	Bodies workspaceMoveBodies `json:"bodies,omitzero"`
	// TextRow is the last database page counted among the bodies' pages with
	// words: its blocks come over several windows.
	TextRow string `json:"textRow,omitempty"`
	// Page is the page whose blocks are being read (workspace_export_page_whole.go).
	Page *workspaceExportOpenPage `json:"page,omitempty"`
}

// workspaceExportWholeStage asks a stage for how many items it takes in all,
// by kind, in place of a window of them.
const workspaceExportWholeStage = -1

// workspaceExportStageCountSQL is a stage's query as its counts by kind,
// each in its item's key.
func workspaceExportStageCountSQL(query string) string {
	return `SELECT [[kind]], CAST(COUNT(*) AS TEXT) AS [[sort_key]], '' AS [[page_id]], '' AS [[payload]]
		FROM (` + query + `) GROUP BY [[kind]]`
}

// take counts a window the export read.
func (taken *workspaceExportTaken) take(app core.App, payload workspaceExportJobPayload, chunk workspaceExportInventoryChunk) error {
	if taken.Read == nil {
		taken.Read = map[string]int{}
	}
	for kind, count := range chunk.Read {
		taken.Read[kind] += count
	}
	if len(payload.CarriedPrivateOf) == 0 {
		return nil
	}
	return taken.takeBodies(app, chunk.Items)
}

// checkWorkspaceExportWhole refuses to end an export that read fewer pages,
// database items or blocks than it was to take.
func checkWorkspaceExportWhole(
	app core.App, authorization workspaceAuthorization, job storedJob, payload workspaceExportJobPayload,
) error {
	held, err := countWorkspaceExportBodies(app, authorization, job, payload)
	if err != nil {
		return err
	}
	for kind, count := range held {
		if read := payload.Taken.Read[kind]; read < count {
			return newWorkspaceExportFailureWithCause(errorCodeWorkspaceExportArtifactInvalid,
				fmt.Errorf("the export read %d of %d items of kind %s", read, count, kind))
		}
	}
	return nil
}

// countWorkspaceExportBodies is how many pages, database items and blocks
// the export's stages take, by kind.
func countWorkspaceExportBodies(
	app core.App, authorization workspaceAuthorization, job storedJob, payload workspaceExportJobPayload,
) (map[string]int, error) {
	held := map[string]int{}
	add := func(rows []storedWorkspaceExportInventoryItem, err error) error {
		for _, row := range rows {
			count, readErr := strconv.Atoi(row.SortKey)
			if readErr != nil {
				return errors.Join(err, readErr)
			}
			held[row.Kind] += count
		}
		return err
	}
	if payload.Scope.Kind == workspaceExportScopeWorkspace {
		filter := newWorkspaceExportPageFilter(job, payload)
		for _, stage := range workspaceExportInventoryStages {
			if !stage.bodies {
				continue
			}
			if err := add(stage.load(app, authorization, filter, "", workspaceExportWholeStage)); err != nil {
				return nil, err
			}
		}
		return held, nil
	}
	for _, stage := range workspaceExportScopedInventoryStages {
		if !stage.bodies {
			continue
		}
		if err := add(stage.load(app, authorization, job, payload, "", workspaceExportWholeStage)); err != nil {
			return nil, err
		}
	}
	return held, nil
}
