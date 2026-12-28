package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// validateWorkspaceExportLinksInside refuses an archive whose linked
// databases or relations reach a database outside it. `linkedScope` and
// `sourceScope` test whether the linking and the linked database are inside.
func validateWorkspaceExportLinksInside(
	app core.App,
	authorization workspaceAuthorization,
	job storedJob,
	targetID, linkedScope, sourceScope string,
) error {
	outside, err := workspaceExportLinksOutside(app, authorization, job, targetID, linkedScope, sourceScope)
	if err == nil && len(outside) > 0 {
		err = newWorkspaceExportFailure(errorCodeWorkspaceExportLinkOutside)
	}
	return err
}

// workspaceExportLinksOutside are the databases outside an archive that its
// linked databases show and its relations target. A database out of everyone's
// sight, in its 30 days or being deleted, is none: the archive leaves out what
// names it, as once it is gone (workspace_export_gone_links.go). Nor is one a
// relation closed to the exporter targets, which their archive goes without.
func workspaceExportLinksOutside(
	app core.App,
	authorization workspaceAuthorization,
	job storedJob,
	targetID, linkedScope, sourceScope string,
) ([]workspaceExportOutsideDatabase, error) {
	outside := []workspaceExportOutsideDatabase{}
	closed, err := closedRelationProperties(app, authorization.PrincipalID, authorization.WorkspaceID)
	if err != nil {
		return nil, err
	}
	reach := ` AND ` + linkedScope + ` AND NOT ` + sourceScope + `
			AND ` + pageOutsideDeletionFenceSQL("[[source]].[[page_id]]", "{:workspaceId}") + `
		ORDER BY 1, 2 LIMIT {:most}`
	for _, query := range []string{
		// Every linked member, including a linked database's own member, needs its
		// source database in the same export.
		`SELECT DISTINCT [[membership]].[[data_source_id]] AS [[source_id]], [[source]].[[page_id]]
		FROM {{leafen_database_containers}} AS [[linked]]
		JOIN {{leafen_database_container_sources}} AS [[membership]]
			ON [[membership]].[[container_id]]=[[linked]].[[id]]
		JOIN {{leafen_database_containers}} AS [[source]]
			ON [[source]].[[id]]=[[membership]].[[source_container_id]]
			AND [[source]].[[owner]]=[[linked]].[[owner]]
			AND [[source]].[[workspace_id]]=[[linked]].[[workspace_id]]
			AND [[source]].[[kind]]='source'
		WHERE [[linked]].[[owner]]={:owner} AND [[linked]].[[workspace_id]]={:workspaceId}
			AND [[membership]].[[source_container_id]]!=''`,
		// So does every relation's target.
		`SELECT DISTINCT [[relation]].[[target_source_id]] AS [[source_id]], [[source]].[[page_id]]
		FROM {{leafen_database_relation_property_targets}} AS [[relation]]
		JOIN {{leafen_database_container_sources}} AS [[own]]
			ON [[own]].[[data_source_id]]=[[relation]].[[source_id]] AND [[own]].[[source_container_id]]=''
		JOIN {{leafen_database_containers}} AS [[linked]]
			ON [[linked]].[[id]]=[[own]].[[container_id]] AND [[linked]].[[owner]]=[[relation]].[[owner]]
		JOIN {{leafen_database_container_sources}} AS [[target]]
			ON [[target]].[[data_source_id]]=[[relation]].[[target_source_id]] AND [[target]].[[source_container_id]]=''
		JOIN {{leafen_database_containers}} AS [[source]]
			ON [[source]].[[id]]=[[target]].[[container_id]] AND [[source]].[[owner]]=[[relation]].[[owner]]
		WHERE [[relation]].[[owner]]={:owner} AND [[relation]].[[workspace_id]]={:workspaceId}
			AND [[relation]].[[property_id]] NOT IN (SELECT [[value]] FROM json_each({:closed}))`,
	} {
		rows := []workspaceExportOutsideDatabase{}
		if err := app.DB().NewQuery(query + reach).Bind(dbx.Params{
			"jobId": job.ID, "owner": authorization.OwnerID, "workspaceId": authorization.WorkspaceID,
			"actorId": authorization.PrincipalID, "targetId": targetID, "most": workspaceExportOutsideMost, "closed": closed,
		}).All(&rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			if !slices.Contains(outside, row) {
				outside = append(outside, row)
			}
		}
	}
	return outside, nil
}

// workspaceExportLinkScopes test whether a page's or a database's archive
// holds the database a link leads from and the one it leads to.
func workspaceExportLinkScopes(payload workspaceExportJobPayload) (linkedScope, sourceScope string) {
	if workspaceExportDatabaseArchive(payload) {
		return workspaceExportDatabaseArchiveContainerScopeSQL("[[linked]]"), workspaceExportDatabaseArchiveContainerScopeSQL("[[source]]")
	}
	holds := func(database string) string {
		return `EXISTS (
			SELECT 1 FROM {{leafen_workspace_export_scope_pages}} AS [[scope]]
			WHERE [[scope]].[[job_id]]={:jobId} AND [[scope]].[[page_id]]=` + database + `.[[page_id]]
		)`
	}
	return holds("[[linked]]"), holds("[[source]]")
}

// workspaceExportScopeTopSQL holds for a page at the top of its export: the
// one exported, and those taken for a database it leads to
// (workspace_export_outside.go), unless the page above comes too.
func workspaceExportScopeTopSQL(payload workspaceExportJobPayload) string {
	if workspaceExportDatabaseArchive(payload) {
		// The page a database comes back on stands for the page holding it.
		return `([[scope]].[[is_root]] OR [[scope]].[[parent_id]] = '')`
	}
	return `(([[scope]].[[is_root]] OR [[scope]].[[parent_id]] = '') AND NOT EXISTS (
		SELECT 1 FROM {{leafen_workspace_export_scope_pages}} AS [[above]]
		WHERE [[above]].[[job_id]] = {:jobId} AND [[above]].[[page_id]] = [[pages]].[[parent_id]]))`
}

// closedRelationProperties are a workspace's relations that show someone
// nothing, as a JSON list.
func closedRelationProperties(app core.App, readerID, workspaceID string) (string, error) {
	closed, sight := []string{}, newDatabaseValueSight(app, readerID)
	ruled := []string{}
	if err := app.DB().NewQuery(`SELECT [[access]].[[property_id]] FROM {{leafen_database_property_access}} AS [[access]]
		JOIN {{leafen_database_relation_property_targets}} AS [[relation]] ON [[relation]].[[property_id]] = [[access]].[[property_id]]
		WHERE [[relation]].[[workspace_id]] = {:workspaceId}`).Bind(dbx.Params{"workspaceId": workspaceID}).Column(&ruled); err != nil {
		return "", err
	}
	for _, propertyID := range ruled {
		if shown, err := sight.property(propertyID); err != nil {
			return "", err
		} else if !shown.Named {
			closed = append(closed, propertyID)
		}
	}
	encoded, err := json.Marshal(closed)
	return string(encoded), err
}
