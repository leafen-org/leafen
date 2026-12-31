package organization

import (
	"encoding/json"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a hold covers, by name: the workspaces, pages and people its scope
// lists by ID, for the hold's own window and for its lines of the audit log.

// legalHoldAuditMaxNamed is how many of each kind an audit line names; it
// says how many there were besides. A line holds 8 KB in all, so one whose
// names are long names fewer.
const (
	legalHoldAuditMaxNamed     = 12
	legalHoldAuditMaxNameRunes = 80
	legalHoldAuditMaxBytes     = 5000
)

type legalHoldTargets struct{ Workspaces, Pages, People []leafen.LegalHoldTarget }

// legalHoldTargetsOf names the first limit of each kind a scope lists.
func legalHoldTargetsOf(app core.App, scope leafen.LegalHoldScopeResponse, limit int) (legalHoldTargets, error) {
	first := func(ids []string) []string { return ids[:min(limit, len(ids))] }
	workspaces, err := namedLegalHoldTargets(app, first(scope.WorkspaceIDs), `
		SELECT [[id]], [[name]], '' AS [[workspace_name]], 0 AS [[in_trash]] FROM {{leafen_workspaces}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`)
	if err != nil {
		return legalHoldTargets{}, err
	}
	pages, err := namedLegalHoldTargets(app, first(scope.PageIDs), `
		SELECT [[page]].[[id]], [[page]].[[title]] AS [[name]], COALESCE([[workspace]].[[name]], '') AS [[workspace_name]],
			`+leafen.PageInTrashPathSQL("[[page]].[[id]]")+` AS [[in_trash]]
		FROM {{leafen_pages}} [[page]] LEFT JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[page]].[[workspace]]
		WHERE [[page]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))`)
	if err != nil {
		return legalHoldTargets{}, err
	}
	ids := first(scope.CustodianUserIDs)
	names, err := leafen.PeopleNames(app, ids)
	if err != nil {
		return legalHoldTargets{}, err
	}
	people := make([]leafen.LegalHoldTarget, 0, len(ids))
	for _, id := range ids {
		people = append(people, leafen.LegalHoldTarget{ID: id, Name: names[id]})
	}
	return legalHoldTargets{Workspaces: workspaces, Pages: pages, People: people}, nil
}

// namedLegalHoldTargets reads the targets of one kind, in the scope's order;
// one that is gone keeps its ID alone.
func namedLegalHoldTargets(app core.App, ids []string, query string) ([]leafen.LegalHoldTarget, error) {
	targets := make([]leafen.LegalHoldTarget, 0, len(ids))
	if len(ids) == 0 {
		return targets, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		ID            string `db:"id"`
		Name          string `db:"name"`
		WorkspaceName string `db:"workspace_name"`
		InTrash       bool   `db:"in_trash"`
	}{}
	if err := app.DB().NewQuery(query).Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	named := make(map[string]leafen.LegalHoldTarget, len(rows))
	for _, row := range rows {
		named[row.ID] = leafen.LegalHoldTarget{ID: row.ID, Name: row.Name, WorkspaceName: row.WorkspaceName, InTrash: row.InTrash}
	}
	for _, id := range ids {
		target := named[id]
		target.ID = id
		targets = append(targets, target)
	}
	return targets, nil
}

// legalHoldAuditScope is what a line of the audit log says a hold covers: all
// of the organization, or the workspaces and pages by the names they had then
// and the people by account alone, a reader being given their names now.
func legalHoldAuditScope(app core.App, scope leafen.LegalHoldScopeResponse) (map[string]any, error) {
	if scope.All {
		return map[string]any{"all": true}, nil
	}
	targets, err := legalHoldTargetsOf(app, scope, legalHoldAuditMaxNamed)
	if err != nil {
		return nil, err
	}
	for named := legalHoldAuditMaxNamed; ; named /= 2 {
		said := legalHoldAuditNamed(scope, targets, named)
		if encoded, err := json.Marshal(said); err != nil || len(encoded) <= legalHoldAuditMaxBytes || named == 0 {
			return said, err
		}
	}
}

func legalHoldAuditNamed(scope leafen.LegalHoldScopeResponse, targets legalHoldTargets, named int) map[string]any {
	said := map[string]any{}
	if len(scope.WorkspaceIDs) > 0 {
		said["workspaces"], said["workspaceCount"] = auditTargetNames(targets.Workspaces, named), len(scope.WorkspaceIDs)
	}
	if len(scope.PageIDs) > 0 {
		said["pages"], said["pageCount"] = auditTargetNames(targets.Pages, named), len(scope.PageIDs)
	}
	if len(scope.CustodianUserIDs) > 0 {
		people := scope.CustodianUserIDs[:min(named, len(scope.CustodianUserIDs))]
		said[leafen.OrganizationAuditPeopleKey], said["peopleCount"] = people, len(scope.CustodianUserIDs)
	}
	return said
}

func auditTargetNames(targets []leafen.LegalHoldTarget, named int) []map[string]any {
	said := make([]map[string]any, 0, len(targets))
	for _, target := range targets[:min(named, len(targets))] {
		one := map[string]any{"id": target.ID, "name": firstRunes(target.Name, legalHoldAuditMaxNameRunes)}
		if target.WorkspaceName != "" {
			one["workspace"] = firstRunes(target.WorkspaceName, legalHoldAuditMaxNameRunes)
		}
		said = append(said, one)
	}
	return said
}

func firstRunes(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return text
}
