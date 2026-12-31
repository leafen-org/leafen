package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// peopleRuleOpening is what naming people as who they are here would open to
// one of them by a database's page rules.
type peopleRuleOpening struct {
	DataSourceID, AccountID string
	// Pages is how many rows' pages would open to them, or open wider.
	Pages int
	// Writers are the buttons, automations and templates that would write
	// them, from then on, into a property a rule shares by.
	Writers int
	// Everywhere says an automation of its own accord writes people there
	// from what other properties say (peopleRuleWait).
	Everywhere bool
	// PutBack is how many of Pages a rule put back on its database would open
	// to them as they are named there already (page_rules_put_back.go), and
	// Trashed whether one more waits in the trash.
	PutBack int
	Trashed bool
}

func (opening peopleRuleOpening) any() bool {
	return opening.asks() || opening.Trashed
}

// asks says there is something to ask the owner about now.
func (opening peopleRuleOpening) asks() bool {
	return opening.Pages > 0 || opening.Writers > 0 || opening.Everywhere
}

// peopleRuleOpenings answers, for every place that asks, whether naming
// people as who they are here opens pages to them by a rule: the rules'
// shares as they would be (databasePageRuleGrantsWanted) beside what each
// can do on those pages now. A page someone opens already, by whatever way,
// isn't opened.
func peopleRuleOpenings(app core.App, workspaceID string, turned peopleTurnedHere) ([]peopleRuleOpening, error) {
	openings := []peopleRuleOpening{}
	databases, err := ruledDatabases(app, workspaceID)
	if err != nil || len(databases) == 0 {
		return openings, err
	}
	accounts, err := ruleReachedAccounts(app, workspaceID, accountsNamed(turned.people), slices.Sorted(maps.Values(turned.makers)), turned.waiting)
	if err != nil || len(accounts) == 0 {
		return openings, err
	}
	for _, database := range databases {
		found := map[string]*peopleRuleOpening{}
		of := func(account string) *peopleRuleOpening {
			if found[account] == nil {
				found[account] = &peopleRuleOpening{DataSourceID: database.id, AccountID: account}
			}
			return found[account]
		}
		wanted, _, err := databasePageRuleGrantsWanted(app, database.id, databasePageRuleScope{}, &turned)
		if err != nil {
			return nil, err
		}
		shares := map[string]map[string]pageAccessRole{}
		for key, share := range wanted {
			if !accounts[key.PrincipalID] {
				continue
			}
			if shares[key.PrincipalID] == nil {
				shares[key.PrincipalID] = map[string]pageAccessRole{}
			}
			shares[key.PrincipalID][key.PageID] = pageAccessRoleFromTeamspaceRole(share.role)
		}
		for account, pages := range shares {
			opened, err := pagesOpened(app, account, pages, turned.asked)
			if err != nil {
				return nil, err
			}
			of(account).Pages = len(opened)
		}
		if err := countRulesPutBackOpen(app, workspaceID, database.id, turned, accounts, of); err != nil {
			return nil, err
		}
		if len(database.people) > 0 {
			if err := countRuleWriters(app, workspaceID, database, turned.people, accounts, of); err != nil {
				return nil, err
			}
			copies, err := automationsCopyPeopleInto(app, workspaceID, database.people)
			if err != nil {
				return nil, err
			}
			for account := range accounts {
				if !copies {
					break
				}
				named, err := peopleValuesName(app, workspaceID, turned, account)
				if err != nil {
					return nil, err
				}
				if named {
					of(account).Everywhere = true
				}
			}
		}
		for _, account := range slices.Sorted(maps.Keys(found)) {
			if found[account].any() {
				openings = append(openings, *found[account])
			}
		}
	}
	return openings, nil
}

// pagesOpened are those of the pages someone can't use yet as widely as a
// rule's share would let them, those left out that someone shared with them
// by hand, which the rule doesn't widen (databasePageSharedByHandSQL). It is
// one moment's read, so what decides each page is read once for all; with
// asked, it is one of them at most.
func pagesOpened(app core.App, account string, pages map[string]pageAccessRole, asked bool) ([]string, error) {
	ids := slices.Sorted(maps.Keys(pages))
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	byHand := []string{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[page_id]] FROM {{leafen_page_permissions}}
		WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:pages})) AND [[rule_id]]='' AND ` + pageShareNamesAccountSQL("principalId")).
		Bind(dbx.Params{"pages": string(encoded), "principalId": account}).Column(&byHand); err != nil {
		return nil, err
	}
	seen, opened := withAccessMemo(app), []string{}
	for part := range slices.Chunk(ids, peopleRulePagesAtOnce) {
		if err := primeRecordsRemembered(seen, pagesCollection, part); err != nil {
			return nil, err
		}
		if err := primePageShareRoles(seen, account, part); err != nil {
			return nil, err
		}
		for _, id := range part {
			if slices.Contains(byHand, id) {
				continue
			}
			uses, err := usesPageAs(seen, account, id, pages[id])
			if err != nil {
				return nil, err
			}
			if !uses {
				opened = append(opened, id)
			}
			if len(opened) > 0 && asked {
				return opened, nil
			}
		}
	}
	return opened, nil
}

// peopleRulePagesAtOnce is how many pages' records and shares are read
// together.
const peopleRulePagesAtOnce = 200

// usesPageAs says whether someone has the role on a database's page now, by
// whatever way, an operation holding it aside.
func usesPageAs(app core.App, account, pageID string, role pageAccessRole) (bool, error) {
	page, err := findRecordRemembered(app, pagesCollection, pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = pageAccessDespiteHold(authorizeRowPageRecord(app, account, page, role))
	if isPermissionDenied(err) {
		return false, nil
	}
	return err == nil, err
}

// everyPeopleRuleOpening is every database with rules for everyone, whatever
// they would open.
func everyPeopleRuleOpening(app core.App, workspaceID string, turned peopleTurnedHere) ([]peopleRuleOpening, error) {
	openings := []peopleRuleOpening{}
	databases, err := ruledDatabases(app, workspaceID)
	if err != nil {
		return nil, err
	}
	accounts, err := ruleReachedAccounts(app, workspaceID, accountsNamed(turned.people), slices.Sorted(maps.Values(turned.makers)))
	if err != nil {
		return nil, err
	}
	for _, database := range databases {
		for _, account := range slices.Sorted(maps.Keys(accounts)) {
			openings = append(openings, peopleRuleOpening{DataSourceID: database.id, AccountID: account, Everywhere: true})
		}
	}
	return openings, nil
}

// ruledDatabase is a database with page rules, and the person properties
// they share by.
type ruledDatabase struct {
	id     string
	people []string
}

func ruledDatabases(app core.App, workspaceID string) ([]ruledDatabase, error) {
	rules := []struct {
		DataSourceID string `db:"data_source_id"`
		PropertyID   string `db:"property_id"`
		Type         string `db:"type"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[rule]].[[data_source_id]], [[rule]].[[property_id]], COALESCE([[property]].[[type]], '') AS [[type]]
		FROM {{leafen_database_page_rules}} [[rule]]
		LEFT JOIN {{leafen_database_properties}} [[property]] ON [[property]].[[id]] = [[rule]].[[property_id]]
		WHERE [[rule]].[[workspace_id]] = {:workspaceId} ORDER BY [[rule]].[[data_source_id]], [[rule]].[[property_id]]
	`).Bind(dbx.Params{"workspaceId": workspaceID}).All(&rules); err != nil {
		return nil, err
	}
	databases := []ruledDatabase{}
	for _, rule := range rules {
		if len(databases) == 0 || databases[len(databases)-1].id != rule.DataSourceID {
			databases = append(databases, ruledDatabase{id: rule.DataSourceID})
		}
		if rule.Type == graphValueTypePerson {
			last := &databases[len(databases)-1]
			last.people = append(last.people, rule.PropertyID)
		}
	}
	return databases, nil
}

// ruleReachedAccounts are the accounts a rule of the workspace may share
// with (databasePageRuleReachesSQL).
func ruleReachedAccounts(app core.App, workspaceID string, lists ...[]string) (map[string]bool, error) {
	reached := map[string]bool{}
	for _, list := range lists {
		for _, id := range list {
			if _, asked := reached[id]; asked {
				continue
			}
			reaches := false
			if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{users}} WHERE [[id]] = {:principalId}) AND ` + databasePageRuleReachesSQL).
				Bind(dbx.Params{"workspaceId": workspaceID, "principalId": id}).Row(&reaches); err != nil {
				return nil, err
			}
			reached[id] = reaches
		}
	}
	maps.DeleteFunc(reached, func(_ string, reaches bool) bool { return !reaches })
	return reached, nil
}

// ruleWriterTexts are where a workspace keeps what writes into properties of
// its own accord or at a press: blocks, button properties, automations and
// templates.
var ruleWriterTexts = []string{
	`SELECT [[content]] FROM {{leafen_blocks}} WHERE [[workspace_id]] = {:workspaceId} AND [[type]] = '` + graphBlockTypeButton + `' AND %s`,
	`SELECT [[config]] FROM {{leafen_database_properties}} WHERE [[workspace_id]] = {:workspaceId} AND [[type]] = 'button' AND %s`,
	`SELECT [[action_json]] FROM {{leafen_database_automation_definitions}} WHERE [[workspace_id]] = {:workspaceId} AND [[status]] <> 'deleted' AND %s`,
	`SELECT [[properties_json]] FROM {{leafen_database_templates}} WHERE [[workspace_id]] = {:workspaceId} AND %s`,
	`SELECT [[blocks_json]] FROM {{leafen_database_templates}} WHERE [[workspace_id]] = {:workspaceId} AND %s`,
}

func countRuleWriters(
	app core.App, workspaceID string, database ruledDatabase, people peopleNamedHere, accounts map[string]bool, of func(string) *peopleRuleOpening,
) error {
	if len(people) == 0 {
		return nil
	}
	for _, query := range ruleWriterTexts {
		texts := []string{}
		column := query[strings.Index(query, "[[") : strings.Index(query, "]]")+2]
		if err := app.DB().NewQuery(strings.Replace(query, "%s", people.markedSQL(column), 1)).
			Bind(dbx.Params{"workspaceId": workspaceID}).Column(&texts); err != nil {
			return err
		}
		for _, text := range texts {
			if !slices.ContainsFunc(database.people, func(id string) bool { return strings.Contains(text, id) }) {
				continue
			}
			counted := map[string]bool{}
			for id, here := range people {
				if accounts[here] && !counted[here] && strings.Contains(text, id) {
					counted[here] = true
					of(here).Writers++
				}
			}
		}
	}
	return nil
}

// automationsCopyPeopleInto says whether an automation of the workspace, off
// for now or not, writes people into one of the properties from what a page
// says rather than from its own words: another property, a formula, a
// variable, whoever made the page. What a person's press copies is theirs.
func automationsCopyPeopleInto(app core.App, workspaceID string, properties []string) (bool, error) {
	texts := []string{}
	if err := app.DB().NewQuery(`SELECT [[action_json]] FROM {{leafen_database_automation_definitions}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[status]] <> 'deleted'`).Bind(dbx.Params{"workspaceId": workspaceID}).Column(&texts); err != nil {
		return false, err
	}
	for _, text := range texts {
		if !slices.ContainsFunc(properties, func(id string) bool { return strings.Contains(text, id) }) {
			continue
		}
		var document any
		if err := json.Unmarshal([]byte(text), &document); err != nil {
			return false, err
		}
		if copiesPeopleInto(document, properties) {
			return true, nil
		}
	}
	return false, nil
}

func copiesPeopleInto(value any, properties []string) bool {
	switch typed := value.(type) {
	case []any:
		return slices.ContainsFunc(typed, func(item any) bool { return copiesPeopleInto(item, properties) })
	case map[string]any:
		property, _ := typed["propertyId"].(string)
		if written, sets := typed["value"].(map[string]any); sets && slices.Contains(properties, property) && !writtenOutPeople(written) {
			return true
		}
		for _, item := range typed {
			if copiesPeopleInto(item, properties) {
				return true
			}
		}
	}
	return false
}

// writtenOutPeople says whether a value is people the step names itself, by
// ID, or no one.
func writtenOutPeople(value map[string]any) bool {
	if value["kind"] != "literal" {
		return false
	}
	items, list := value["value"].([]any)
	if !list {
		return value["value"] == nil || value["value"] == ""
	}
	return !slices.ContainsFunc(items, func(item any) bool {
		object, given := item.(map[string]any)
		return given && object["source"] != nil
	})
}

// peopleValuesName says whether a person value of the workspace, or what an
// import kept of who made a page, names the account by another ID yet.
func peopleValuesName(app core.App, workspaceID string, turned peopleTurnedHere, account string) (bool, error) {
	named, makers := peopleNamedHere{}, []string{}
	for id, here := range turned.people {
		if here == account {
			named[id] = here
		}
	}
	for source, here := range turned.makers {
		if here == account {
			makers = append(makers, source)
		}
	}
	found := false
	if len(named) > 0 {
		if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_database_row_values}}
			WHERE [[workspace_id]] = {:workspaceId} AND [[type]] = '` + graphValueTypePerson + `' AND ` + named.markedSQL("[[value]]") + `)`).
			Bind(dbx.Params{"workspaceId": workspaceID}).Row(&found); err != nil || found {
			return found, err
		}
	}
	if len(makers) == 0 {
		return false, nil
	}
	encoded, err := json.Marshal(makers)
	if err != nil {
		return false, err
	}
	err = app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_notion_imported_authors}} WHERE [[workspace_id]] = {:workspaceId}
		AND ([[created_source]] IN (SELECT [[value]] FROM json_each({:makers})) OR [[edited_source]] IN (SELECT [[value]] FROM json_each({:makers}))))`).
		Bind(dbx.Params{"workspaceId": workspaceID, "makers": string(encoded)}).Row(&found)
	return found, err
}
