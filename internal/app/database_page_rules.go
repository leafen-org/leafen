package app

import (
	"cmp"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Page-level rules (schema_baseline.json): people with full access
// on a database's page add, change and delete them (a wiki's source takes
// no new one, database_page_rules_wiki.go); a rule names a person,
// created-by or last-edited-by property and a role (view, comment or
// edit). A rule's grants are its row pages' shares marked
// with it, kept in step whenever its rows' values or the rules change. A
// share someone gave by hand wins over a rule's and keeps the person's
// share as given; a rule's share comes back when that one is taken away,
// and only the rule changes or takes it. A rule gives a share only to
// someone in the workspace now — its owner, a member, or a guest with a share
// there already — so a guest taken out of the workspace doesn't come back by
// a rule naming them: as their removal says, they need a request or a new
// invitation (databasePageRuleReachesSQL). Every data source
// also offers "생성자" — who made each row page — with no property for it.
// Adding, changing and taking away a rule is a permission change in the
// organization's audit log, with the role before and after.

// databasePageRuleCreator is the property ID of the built-in "생성자".
const databasePageRuleCreator = "created_by"

var databasePageRuleTypes = map[string]bool{"person": true, "created_by": true, "last_edited_by": true}

var databasePageRuleRoles = map[string]bool{"view": true, "comment": true, "edit": true}

type storedDatabasePageRule struct {
	ID           string `db:"id"`
	DataSourceID string `db:"data_source_id"`
	PropertyID   string `db:"property_id"`
	Role         string `db:"role"`
	CreatedBy    string `db:"created_by"`
}

func registerDatabasePageRuleRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+publicMutationPageRulesPath, readDatabasePageRules)
	event.Router.POST(apiRoot+publicMutationPageRuleChangePath, changeDatabasePageRule).
		Bind(requestBodyLimit(publicMutationMaxBodyBytes))
}

// loadDatabasePageRules lists a database page's rules and the properties a
// rule may name, those of its own data sources: a deleted one only while a
// rule from before names it, for that rule still gives what it gave.
func loadDatabasePageRules(app core.App, workspaceID, pageID string) (publicMutationPageRules, error) {
	response := publicMutationPageRules{Rules: []publicMutationPageRule{}, Properties: []publicMutationRuleProperty{}}
	properties := []struct {
		DataSourceID string `db:"data_source_id"`
		ID           string `db:"id"`
		Name         string `db:"name"`
		Type         string `db:"type"`
		Trashed      bool   `db:"trashed"`
	}{}
	params := dbx.Params{"workspaceId": workspaceID, "pageId": pageID}
	pages, err := databasePartPagesSQL(app, params, "pageId")
	if err != nil {
		return response, err
	}
	// The page's sources are found by the page; the workspace is read after
	// (+), or SQLite, which keeps no statistics, reads the workspace's every
	// source.
	if err := app.DB().NewQuery(`
		SELECT [[property]].[[data_source_id]],[[property]].[[id]],[[property]].[[name]],[[property]].[[type]],
			NOT ` + databasePropertyNotTrashedSQL("[[property]].[[id]]") + ` AS [[trashed]]
		FROM {{leafen_database_properties}} [[property]]
		JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]]=[[property]].[[data_source_id]]
			AND [[source]].[[page_id]] IN (` + pages + `) AND +[[source]].[[workspace_id]]={:workspaceId}
		WHERE [[property]].[[workspace_id]]={:workspaceId} AND [[property]].[[page_id]] IN (` + pages + `)
			AND [[property]].[[type]] IN ('person','created_by','last_edited_by')
		ORDER BY [[property]].[[data_source_id]],[[property]].[[position]],[[property]].[[id]]
	`).Bind(params).All(&properties); err != nil {
		return response, err
	}
	sources := []struct {
		ID   string `db:"id"`
		Wiki bool   `db:"wiki"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[wiki]] FROM {{leafen_data_sources}} [[source]] WHERE [[page_id]] IN (` + pages + `)
			AND ` + databaseReadPageSQL("[[source]].[[id]]", "[[source]].[[page_id]]") + `={:pageId} AND [[workspace_id]]={:workspaceId} ORDER BY [[id]]
	`).Bind(params).All(&sources); err != nil {
		return response, err
	}
	rules := []storedDatabasePageRule{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[data_source_id]],[[property_id]],[[role]],[[created_by]]
		FROM {{leafen_database_page_rules}} WHERE [[workspace_id]]={:workspaceId} AND [[page_id]] IN (` + pages + `)
			AND ` + databaseReadPageSQL("[[data_source_id]]", "[[page_id]]") + `={:pageId}
		ORDER BY [[created_at]],[[id]]
	`).Bind(params).All(&rules); err != nil {
		return response, err
	}
	// A wiki's source, and a deleted property, are offered for no new rule, only
	// where a rule from before names them (database_page_rules_wiki.go).
	named := map[string]bool{}
	for _, rule := range rules {
		named[rule.DataSourceID+"\x00"+rule.PropertyID] = true
	}
	known := map[string]bool{}
	offer := func(property publicMutationRuleProperty, namedOnly bool) {
		if key := property.DataSourceID + "\x00" + property.PropertyID; !namedOnly || named[key] {
			known[key] = true
			response.Properties = append(response.Properties, property)
		}
	}
	for _, source := range sources {
		for _, property := range properties {
			if property.DataSourceID == source.ID {
				offer(publicMutationRuleProperty{
					DataSourceID: property.DataSourceID, PropertyID: property.ID, Name: property.Name, Type: property.Type,
				}, source.Wiki || property.Trashed)
			}
		}
		offer(publicMutationRuleProperty{DataSourceID: source.ID, PropertyID: databasePageRuleCreator, Type: "created_by"}, source.Wiki)
	}
	for _, rule := range rules {
		if known[rule.DataSourceID+"\x00"+rule.PropertyID] {
			response.Rules = append(response.Rules, publicMutationPageRule{
				ID: rule.ID, DataSourceID: rule.DataSourceID, PropertyID: rule.PropertyID, Role: rule.Role,
			})
		}
	}
	return response, nil
}

func readDatabasePageRules(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	authorization, err := authorizePublicMutationManager(event.App, user.Id, pageID)
	if authorization, err = sharingToRead(event.App, user.Id, pageID, pageAccessRoleFullAccess, authorization, err); err != nil {
		return publicMutationRouteError(event, err, "page-rules-authorization")
	}
	response, err := loadDatabasePageRules(event.App, authorization.Workspace.WorkspaceID, authorization.Page.Id)
	if err == nil {
		response, err = withPeoplePageRule(event.App, authorization.Page, response)
	}
	if err == nil {
		// One of the page's databases opened on its own reads its own (database_page_rules_scope.go).
		response, err = pageRulesOfDatabase(event.App, authorization.Page.Id, pageRulesDatabaseOf(event), response)
	}
	if err != nil {
		return publicMutationRouteError(event, err, "page-rules-read")
	}
	return event.JSON(http.StatusOK, response)
}

func changeDatabasePageRule(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	input := publicMutationPageRuleInput{}
	if err := event.BindBody(&input); err != nil {
		return publicMutationRouteError(event, bodyRefusal(errPublicMutationInvalid, "page rule change", err), "page-rule-input")
	}
	if strings.TrimSpace(input.Action) == "" {
		return refuseMissingInput(event, errorCodePublicMutationInvalid, "action", "create, update or delete.")
	}
	authorization, err := authorizePublicMutationManager(event.App, user.Id, pageID)
	if err != nil {
		return publicMutationRouteError(event, err, "page-rule-authorization")
	}
	release := acquireProductOperationLock(publicMutationLockNamespace, authorization.Workspace.WorkspaceID+"\x00"+pageID)
	defer release()
	response := publicMutationPageRules{}
	change := func(txApp core.App) error {
		current, err := authorizePublicMutationManager(txApp, user.Id, pageID)
		if err != nil {
			return err
		}
		workspaceID := current.Workspace.WorkspaceID
		rules, err := loadDatabasePageRules(txApp, workspaceID, pageID)
		if err != nil {
			return err
		}
		sourceID, err := applyDatabasePageRuleChange(txApp, current, rules, input, user.Id)
		if err != nil {
			return err
		}
		if err := auditDatabasePageRuleChange(txApp, current, rules, input, user.Id); err != nil {
			return err
		}
		if err := reconcileDatabasePageRuleGrants(txApp, sourceID, ""); err != nil {
			return err
		}
		if err := notePeopleRuleWaitsMayEnd(txApp, workspaceID); err != nil {
			return err
		}
		if err := recordDatabasePageRulesChange(txApp, sourceID); err != nil {
			return err
		}
		notePageSharingChangedAfterCommit(txApp, workspaceID)
		if response, err = loadDatabasePageRules(txApp, workspaceID, pageID); err != nil {
			return err
		}
		response, err = withPeoplePageRule(txApp, current.Page, response)
		return err
	}
	// A key's call asks its person only for a change that would be made
	// (user_key_acting_ask.go).
	if err := rehearseBeforeAsking(event, change); err != nil {
		return publicMutationRouteError(event, err, "page-rule-change")
	}
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	err = event.App.RunInTransaction(change)
	if err == nil {
		response, err = pageRulesOfDatabase(event.App, pageID, pageRulesDatabaseOf(event), response)
	}
	if err != nil {
		return publicMutationRouteError(event, err, "page-rule-change")
	}
	return event.JSON(http.StatusOK, response)
}

// applyDatabasePageRuleChange makes one change to a page's rules and names
// the data source whose rows it touches.
func applyDatabasePageRuleChange(
	app core.App, authorization pageAuthorization, current publicMutationPageRules, input publicMutationPageRuleInput, actorID string,
) (string, error) {
	now := time.Now().UTC().UnixMilli()
	switch input.Action {
	case "create":
		if wiki, err := pageWikiSource(app, authorization.Workspace.WorkspaceID, authorization.Page.Id, input.DataSourceID); err != nil || wiki {
			return "", cmp.Or(err, errDatabasePageRuleOnWiki)
		}
		var property *publicMutationRuleProperty
		for index := range current.Properties {
			candidate := current.Properties[index]
			if candidate.PropertyID == input.PropertyID && candidate.DataSourceID == input.DataSourceID {
				property = &candidate
			}
		}
		if property == nil {
			return "", publicMutationRefused("propertyId and dataSourceId name no person property of this page's databases; the page rules list them")
		}
		// A rule is one database's own: each of a page's offers "생성자" by the same ID.
		for _, rule := range current.Rules {
			if rule.PropertyID == property.PropertyID && rule.DataSourceID == property.DataSourceID {
				return "", publicMutationRefused("propertyId %s of this database has a rule already, giving %s: change it with update and ruleId %s",
					rule.PropertyID, rule.Role, rule.ID)
			}
		}
		if !databasePageRuleRoles[input.Role] {
			return "", publicMutationRefused("role is view, comment or edit, not %q", input.Role)
		}
		_, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_database_page_rules}}
				([[id]],[[owner]],[[workspace_id]],[[page_id]],[[data_source_id]],[[property_id]],[[role]],
				 [[created_by]],[[created_at]],[[updated_at]])
			VALUES ({:id},{:owner},{:workspaceId},{:pageId},{:sourceId},{:propertyId},{:role},{:actorId},{:now},{:now})
		`).Bind(dbx.Params{
			"id": securityRandomID(), "owner": authorization.Page.GetString("owner"),
			"workspaceId": authorization.Workspace.WorkspaceID, "pageId": authorization.Page.Id,
			"sourceId": property.DataSourceID, "propertyId": property.PropertyID, "role": input.Role,
			"actorId": actorID, "now": now,
		}).Execute()
		return property.DataSourceID, err
	case "update", "delete":
		for _, rule := range current.Rules {
			if rule.ID != input.RuleID {
				continue
			}
			if input.Action == "delete" {
				return rule.DataSourceID, deleteDatabasePageRule(app, rule.ID)
			}
			if !databasePageRuleRoles[input.Role] {
				return "", publicMutationRefused("role is view, comment or edit, not %q", input.Role)
			}
			_, err := app.DB().NewQuery(`
				UPDATE {{leafen_database_page_rules}} SET [[role]]={:role},[[updated_at]]={:now} WHERE [[id]]={:id}
			`).Bind(dbx.Params{"role": input.Role, "now": now, "id": rule.ID}).Execute()
			return rule.DataSourceID, err
		}
		return "", publicMutationRefused("ruleId names no rule of this page; the page rules list them")
	}
	return "", publicMutationRefused("action is create, update or delete, not %q", input.Action)
}

// auditDatabasePageRuleChange keeps a change to a page's rules in the
// organization's audit log: the database, the property, the role before and
// after.
func auditDatabasePageRuleChange(
	app core.App, authorization pageAuthorization, before publicMutationPageRules, input publicMutationPageRuleInput, actorID string,
) error {
	organizationID := authorization.Workspace.Organization.OrganizationID
	if organizationID == "" {
		return nil
	}
	action, propertyID, from, to := "", input.PropertyID, "", input.Role
	switch input.Action {
	case "create":
		action = "database.page_rule.created"
	case "update", "delete":
		action = "database.page_rule.changed"
		if input.Action == "delete" {
			action, to = "database.page_rule.removed", ""
		}
		for _, rule := range before.Rules {
			if rule.ID == input.RuleID {
				propertyID, from = rule.PropertyID, rule.Role
			}
		}
	}
	property := ""
	for _, candidate := range before.Properties {
		if candidate.PropertyID == propertyID {
			property = candidate.Name
		}
	}
	metadata := map[string]any{"name": authorization.Page.GetString("title"), "propertyId": propertyID, "property": property, "from": from, "to": to}
	if propertyID == databasePageRuleCreator {
		// The built-in "생성자", named in the reader's language.
		metadata["creator"] = true
	}
	return insertOrganizationAuditEvent(app, organizationAuditEvent{OrganizationID: organizationID, WorkspaceID: authorization.Workspace.WorkspaceID,
		ActorID: actorID, Action: action, TargetType: "page", TargetID: authorization.Page.Id, Metadata: metadata})
}

// deleteDatabasePageRule takes a rule away with what it gave.
func deleteDatabasePageRule(app core.App, ruleID string) error {
	workspaceID := ""
	if err := app.DB().NewQuery(`SELECT COALESCE(MAX([[workspace_id]]), '') FROM {{leafen_database_page_rules}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": ruleID}).Row(&workspaceID); err != nil {
		return err
	}
	shares := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_page_permissions}} WHERE ` + partialIndexKey(`[[rule_id]]`, `={:id}`)).
		Bind(dbx.Params{"id": ruleID}).Column(&shares); err != nil {
		return err
	}
	if err := takePageRuleShares(app, shares); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_database_page_rules}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": ruleID}).Execute(); err != nil {
		return err
	}
	forgetDatabasePageRulesOfSources(app)
	return notePeopleRuleWaitsMayEnd(app, workspaceID)
}

// retireDatabasePageRulesOfProperty takes away the rules of a property that
// is gone or no longer names people.
func retireDatabasePageRulesOfProperty(app core.App, propertyID, propertyType string) error {
	if databasePageRuleTypes[propertyType] || propertyID == databasePageRuleCreator {
		return nil
	}
	ids := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_database_page_rules}} WHERE [[property_id]]={:id}`).
		Bind(dbx.Params{"id": propertyID}).Column(&ids); err != nil {
		return err
	}
	for _, id := range ids {
		if err := deleteDatabasePageRule(app, id); err != nil {
			return err
		}
	}
	return nil
}

// databasePageRuleReachesSQL says a rule may share with {:principalId}: the
// workspace's owner, a member, or a guest who holds a share in it already.
var databasePageRuleReachesSQL = `(
	EXISTS (SELECT 1 FROM {{leafen_workspaces}} WHERE [[id]]={:workspaceId} AND [[workspace_owner]]={:principalId})
	OR EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} WHERE [[workspace_id]]={:workspaceId} AND [[user_id]]={:principalId})
	OR EXISTS (SELECT 1 FROM {{leafen_page_permissions}} WHERE +[[workspace_id]]={:workspaceId} AND ` + pageShareNamesAccountSQL("principalId") + `))`
