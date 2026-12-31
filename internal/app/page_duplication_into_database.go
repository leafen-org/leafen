package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's copy may go into a database as its row (destinationDataSourceId),
// as a sub-page or another database's item copied and pasted in a table does.
// It is made as any copy is, by its job, out of sight under the page holding
// the database, with no line in that page's body; whole, it goes in as a page
// moved into a database does (convertPageToDatabaseRow), at the place among
// the rows it names (destinationPosition) or after the last one, and only then
// is the job answered done. A copy of an item takes its values along
// (page_duplication_item_values.go).

// pageDuplicationDatabase is the database a copy goes into, as its job keeps
// it, and the properties whose values stayed with the item copied.
type pageDuplicationDatabase struct {
	DataSourceID string                        `json:"destinationDataSourceId"`
	Position     string                        `json:"destinationPosition"`
	Left         []pageDuplicationLeftProperty `json:"leftProperties"`
}

func pageDuplicationIntoDatabase(app core.App, jobID string) (pageDuplicationDatabase, error) {
	into, raw := pageDuplicationDatabase{}, ""
	if err := app.DB().NewQuery(`SELECT [[payload_json]] FROM {{leafen_jobs}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": jobID}).Row(&raw); err != nil {
		return into, ignoreNoRows(err)
	}
	return into, json.Unmarshal([]byte(raw), &into)
}

// pageDuplicationDatabaseInputProblems are what a copy into a database gets
// wrong: the database's page is the copy's parent and its place the rows', so
// neither goes with another place.
func pageDuplicationDatabaseInputProblems(input pageDuplicationInput) []apiErrorField {
	fields := []apiErrorField{}
	add := func(name, problem string) { fields = append(fields, apiErrorField{Name: name, Problem: problem}) }
	if input.DestinationDataSourceID == "" {
		if input.DestinationPosition != "" {
			add("destinationPosition", "goes with destinationDataSourceId, the database's data source")
		}
		return fields
	}
	if len(input.DestinationDataSourceID) > maxWorkspacePermissionIdentifierLength {
		add("destinationDataSourceId", "longer than any ID")
	}
	if len(input.DestinationPosition) > maxGraphPositionLength {
		add("destinationPosition", "longer than any place among a database's rows")
	}
	if input.DestinationParentID != "" || input.DestinationTeamspaceID != "" || input.ToPrivatePages || input.Carried {
		add("destinationDataSourceId", "not with another place (destinationParentId, destinationTeamspaceId, toPrivatePages or carried): the copy goes into that database")
	}
	return fields
}

// pageDuplicationPlacedInDatabase puts a copy in the database it names: one of
// the workspace it goes to that takes added rows, for someone who may add them
// there, outside the page copied and out of the Trash, as is the page. A lock
// keeps none out: a locked database takes rows (database_move_lock.go).
func pageDuplicationPlacedInDatabase(
	app core.App, actorID, workspaceID string, source *core.Record, input pageDuplicationInput,
) (pageDuplicationInput, error) {
	if trashed, err := pageInTrashPath(app, source.Id); err != nil || trashed {
		return input, pageDuplicationInTrashOr(trashed, err)
	}
	var containerID string
	err := app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": input.DestinationDataSourceID}).Row(&containerID)
	if errors.Is(err, sql.ErrNoRows) {
		return input, pageDuplicationDatabaseUnseen(input.DestinationDataSourceID)
	}
	if err != nil {
		return input, err
	}
	container, err := authorizeCopyIntoDatabase(app, actorID, containerID, input.DestinationDataSourceID)
	if isPermissionDenied(err) {
		return input, destinationViewOnlyOr(app, actorID, containerID, "destinationDataSourceId", "that database",
			pageDuplicationDatabaseUnseen(input.DestinationDataSourceID))
	}
	if err != nil {
		return input, err
	}
	if container.Workspace.WorkspaceID != workspaceID {
		return input, refusedFor(http.StatusBadRequest, errorCodePageDuplicationInvalid, "Check destinationDataSourceId: that database is in "+
			"another workspace than the one the copy goes to; name its workspace as destinationWorkspaceId.",
			apiErrorField{Name: "destinationDataSourceId", Problem: "in another workspace"})
	}
	if err := pageIntoDatabaseSourceRefused(app, input.DestinationDataSourceID, containerID); err != nil {
		return input, err
	}
	if within, err := pageAncestryIncludes(app, containerID, source.Id); err != nil || within {
		return input, errors.Join(err, pageIntoOwnDatabaseRefused(within))
	}
	input.DestinationParentID = containerID
	return input, nil
}

// authorizeCopyIntoDatabase admits a copy's maker to the page holding the
// database it goes into, as an import that adds rows there is.
func authorizeCopyIntoDatabase(app core.App, actorID, containerID, dataSourceID string) (pageAuthorization, error) {
	container, err := authorizePageBody(app, actorID, containerID, permissionWorkspaceWrite)
	return authorizeImportedDatabaseAlone(app, actorID, containerID, dataSourceID, container, err)
}

func pageDuplicationDatabaseUnseen(dataSourceID string) error {
	return refusedForMissing(http.StatusNotFound, errorCodePageDuplicationInvalid,
		"Check destinationDataSourceId: no database you can open has the data source "+dataSourceID+".",
		apiErrorTarget{Kind: "data source", ID: dataSourceID}, apiErrorField{Name: "destinationDataSourceId", Problem: "not found"})
}

// pageDuplicationWaitsForDatabase says whether a copy made whole still has to
// go into its database, which its job does outside the turn that found it so
// (landPageDuplicationInDatabase).
func pageDuplicationWaitsForDatabase(app core.App, job storedPageDuplicationJob) (bool, error) {
	into, err := pageDuplicationIntoDatabase(app, job.ID)
	if err != nil || into.DataSourceID == "" {
		return false, err
	}
	target, err := app.FindRecordById(pagesCollection, job.TargetRootPageID)
	return err == nil && target.GetString("data_source_id") == "", err
}

// advancePageDuplicationJob takes a copy's next turn, and once the copy is
// whole puts it in the database it goes into and ends it.
func (r *durableJobRunner) advancePageDuplicationJob(ctx context.Context, jobID string) error {
	app := r.app
	if err := advancePageDuplication(ctx, app, jobID); err != nil || r.ygo == nil {
		return err
	}
	job, err := loadPageDuplicationJobByID(app, jobID, "")
	if err != nil || job.Status != durableJobStatusQueued || job.Phase != pageDuplicationPhasePublishing {
		return ignoreNoRows(err)
	}
	if waits, err := pageDuplicationWholeForDatabase(app, job); err != nil || !waits {
		return err
	}
	if err := r.landPageDuplicationInDatabase(ctx, app, job); err != nil {
		if !refusedWithReason(err) && !isPermissionDenied(err) {
			return err
		}
		// The database refuses it now: what was made is taken away, and the copy says it failed.
		return turnPageDuplicationToCleanup(app, job, errorCodePageDuplicationConflict, newDiagnosticReference())
	}
	return advancePageDuplication(ctx, app, jobID)
}

// pageDuplicationWholeForDatabase says whether every page of a copy into a
// database is made, and the copy not in it yet.
func pageDuplicationWholeForDatabase(app core.App, job storedPageDuplicationJob) (bool, error) {
	var left int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_page_duplication_items}}
		WHERE [[job_id]]={:jobId} AND ([[copied]]=0 OR [[published]]=0)
	`).Bind(dbx.Params{"jobId": job.ID}).Row(&left); err != nil || left > 0 {
		return false, err
	}
	return pageDuplicationWaitsForDatabase(app, job)
}

// landPageDuplicationInDatabase puts a copy in the database it goes into as
// its row, once: asked again after a stop, it is the same change.
func (r *durableJobRunner) landPageDuplicationInDatabase(ctx context.Context, app core.App, job storedPageDuplicationJob) error {
	into, err := pageDuplicationIntoDatabase(app, job.ID)
	if err != nil {
		return err
	}
	_, err = r.ygo.convertPageToDatabaseRow(ctx, pageToDatabaseRowRequest{
		PrincipalID: job.ActorID, PageID: job.TargetRootPageID, DataSourceID: into.DataSourceID, ContainerPageID: job.DestinationParentID,
		MutationID: "page-duplication-row:" + job.ID, RequestHash: job.RequestHash, Position: into.Position,
		Imported: true, CopiedBy: job.ID,
	})
	return err
}

// pageDuplicationAnswer is a copy as its maker is answered, what stayed with
// the item copied named.
func pageDuplicationAnswer(app core.App, job storedPageDuplicationJob, duplicate bool) (pageDuplicationResponse, error) {
	response, err := pageDuplicationResponseForJob(job, duplicate)
	if err != nil || job.Status != durableJobStatusCompleted {
		return response, err
	}
	into, err := pageDuplicationIntoDatabase(app, job.ID)
	response.LeftProperties = into.Left
	return response, err
}

// keepPageDuplicationLeftProperties keeps with the job the properties whose
// values stayed with the item copied.
func keepPageDuplicationLeftProperties(app core.App, jobID string, left []pageDuplicationLeftProperty) error {
	if len(left) == 0 {
		return nil
	}
	encoded, err := json.Marshal(left)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_jobs}} SET [[payload_json]]=json_set([[payload_json]],'$.leftProperties',json({:left})) WHERE [[id]]={:id}
	`).Bind(dbx.Params{"id": jobID, "left": string(encoded)}).Execute()
	return err
}

// readPageDuplicationDatabase takes the database a copy goes into by any name
// an agent's tools give it: its data source's ID, its public one or the
// collection:// address (databaseRowPageMoveSource).
func readPageDuplicationDatabase(app core.App, input *pageDuplicationInput) {
	input.DestinationDataSourceID = strings.TrimSpace(input.DestinationDataSourceID)
	if named := input.DestinationDataSourceID; named != "" && len(named) <= maxWorkspacePermissionIdentifierLength {
		input.DestinationDataSourceID = nativeIDWithDashes(databaseRowPageMoveSource(app, named))
	}
}
