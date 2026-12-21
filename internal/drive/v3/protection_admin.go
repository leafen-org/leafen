package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/drive/dlp"
)

// Where the administrators keep the data protection rules (protection.go),
// their own detectors and the alerts the rules raised. The words of a rule —
// its condition, its action, its trigger — are those of Google's Policy API
// (settings/rule.dlp, settings/detector.…); the routes and what they carry
// are contracts/drive-protection-wire.json's.
const (
	ProtectionRoot = "/drive/admin/leafen/v1/protection/"
	// ProtectionTestPath tries a regular expression on a text. It only
	// reads, by POST: the text isn't to stand in an address.
	ProtectionTestPath = protectionDetectorsTestPath
)

func (api *API) protectionRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle(protectionRulesListHTTPMethod+" "+protectionRulesListPath, api.admin(api.listProtectionRules))
	handle(protectionRulesCreateHTTPMethod+" "+protectionRulesCreatePath, api.admin(api.saveProtectionRule))
	handle(protectionRulesGetHTTPMethod+" "+protectionRulesGetPath, api.admin(api.getProtectionRule))
	handle(protectionRulesUpdateHTTPMethod+" "+protectionRulesUpdatePath, api.admin(api.saveProtectionRule))
	handle(protectionRulesDeleteHTTPMethod+" "+protectionRulesDeletePath, api.admin(api.deleteProtectionRule))
	handle(protectionDetectorsListHTTPMethod+" "+protectionDetectorsListPath, api.admin(api.listProtectionDetectors))
	handle(protectionDetectorsCreateHTTPMethod+" "+protectionDetectorsCreatePath, api.admin(api.saveProtectionDetector))
	handle(protectionDetectorsUpdateHTTPMethod+" "+protectionDetectorsUpdatePath, api.admin(api.saveProtectionDetector))
	handle(protectionDetectorsDeleteHTTPMethod+" "+protectionDetectorsDeletePath, api.admin(api.deleteProtectionDetector))
	handle(protectionDetectorsTestHTTPMethod+" "+ProtectionTestPath, api.admin(api.testProtectionDetector))
	handle(alertsListHTTPMethod+" "+alertsListPath, api.admin(api.listAlerts))
	handle(alertsUpdateHTTPMethod+" "+alertsUpdatePath, api.admin(api.updateAlert))
	handle(alertsDeleteHTTPMethod+" "+alertsDeletePath, api.admin(api.deleteAlert))
	// A custom method's segment is matched whole: …/{id}:undelete is …/{id}.
	handle(alertsUndeleteHTTPMethod+" "+strings.TrimSuffix(alertsUndeletePath, ":undelete"), api.admin(api.undeleteAlert))
	// The files reported to the server's administrators (report_admins.go).
	handle(reportsListHTTPMethod+" "+reportsListPath, api.admin(api.listReports))
	handle(reportsDeleteHTTPMethod+" "+reportsDeletePath, api.admin(api.deleteReport))
}

// rulesOut are the rules as their administrators read them: with how many
// files each finds something in now, and whether it still looks at the files
// there are.
func (api *API) rulesOut(ctx context.Context, only string) ([]protectionRuleWire, error) {
	rules, _, err := api.protections(ctx)
	if err != nil {
		return nil, err
	}
	db, counts, looking := api.store.DB(), map[string]int64{}, false
	if err := db.QueryRowContext(ctx, `SELECT cursor IS NOT NULL FROM protection_state WHERE id = 1`).Scan(&looking); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT rule_id, COUNT(*) FROM protection_findings GROUP BY rule_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var count int64
		if err := rows.Scan(&id, &count); err != nil {
			return nil, err
		}
		counts[id] = count
	}
	out := []protectionRuleWire{}
	for _, rule := range rules {
		if only == "" || rule.ID == only {
			one := rule.protectionRuleWire
			if rule.State == ruleActive {
				one.Files, one.Looking = counts[rule.ID], looking
			}
			out = append(out, one)
		}
	}
	return out, rows.Err()
}

func (api *API) listProtectionRules(response http.ResponseWriter, request *http.Request, _ member) {
	rules, err := api.rulesOut(request.Context(), "")
	if err != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, protectionRuleListWire{DataTypes: dlp.DataTypes(), Rules: rules})
}

func (api *API) getProtectionRule(response http.ResponseWriter, request *http.Request, _ member) {
	api.answerRule(response, request, request.PathValue("id"))
}

func (api *API) answerRule(response http.ResponseWriter, request *http.Request, id string) {
	rules, err := api.rulesOut(request.Context(), id)
	if err != nil {
		writeBackendError(response)
		return
	}
	if len(rules) == 0 {
		writeFailure(response, noRule(id))
		return
	}
	writeJSON(response, http.StatusOK, rules[0])
}

func noRule(id string) error {
	return &apiError{status: http.StatusNotFound, reason: "notFound", message: "There is no data protection rule " + id + "."}
}

// saveProtectionRule makes a rule, or puts one as it is sent.
func (api *API) saveProtectionRule(response http.ResponseWriter, request *http.Request, _ member) {
	wanted := &protectionRule{}
	if err := readJSON(request.Body, wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx := request.Context()
	if err := api.checkRule(ctx, wanted); err != nil {
		writeFailure(response, err)
		return
	}
	scope, _ := json.Marshal(wanted.Scope)
	action, _ := json.Marshal(wanted.Action)
	alerts, _ := json.Marshal(wanted.Alerts)
	id, act := request.PathValue("id"), "CHANGE_DATA_PROTECTION_RULE"
	err := api.changeProtections(ctx, true, func(tx *sql.Tx) error {
		now := Now()
		if id == "" {
			id, act = NewID(), "CREATE_DATA_PROTECTION_RULE"
			_, err := tx.ExecContext(ctx, `INSERT INTO protection_rules (id, name, description, state, scope, condition, action, does, severity, alerts, created_time, updated_time)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, wanted.Name, wanted.Description, wanted.State, string(scope), wanted.Condition, string(action), int(wanted.does()),
				wanted.Severity, string(alerts), now, now)
			return err
		}
		put, err := tx.ExecContext(ctx, `UPDATE protection_rules SET name = ?, description = ?, state = ?, scope = ?, condition = ?, action = ?, does = ?, severity = ?, alerts = ?,
			updated_time = ? WHERE id = ? AND state <> 'DELETED'`, wanted.Name, wanted.Description, wanted.State, string(scope), wanted.Condition, string(action), int(wanted.does()),
			wanted.Severity, string(alerts), now, id)
		if err != nil {
			return err
		}
		if count, _ := put.RowsAffected(); count == 0 {
			return noRule(id)
		}
		return nil
	})
	if err != nil {
		writeFailure(response, err)
		return
	}
	api.tellLog(ctx, act, "RULE_NAME", wanted.Name, "NEW_VALUE", wanted.State)
	api.answerRule(response, request, id)
}

func (api *API) deleteProtectionRule(response http.ResponseWriter, request *http.Request, _ member) {
	ctx, id, name := request.Context(), request.PathValue("id"), ""
	if err := api.changeProtections(ctx, false, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT name FROM protection_rules WHERE id = ? AND state <> 'DELETED'`, id).Scan(&name); err != nil {
			return noRule(id)
		}
		_, err := tx.ExecContext(ctx, `UPDATE protection_rules SET state = 'DELETED' WHERE id = ?`, id)
		return err
	}); err != nil {
		writeFailure(response, err)
		return
	}
	api.tellLog(ctx, "DELETE_DATA_PROTECTION_RULE", "RULE_NAME", name)
	response.WriteHeader(http.StatusNoContent)
}

// changeProtections changes the rules or the detectors, and, where it
// matters to the files there are, has them all looked at again.
func (api *API) changeProtections(ctx context.Context, again bool, change func(*sql.Tx) error) error {
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := change(tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE protection_state SET round = round + 1, cursor = CASE WHEN ? THEN '' ELSE cursor END WHERE id = 1`, again); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	api.protectionsChanged()
	api.indexSoon()
	return nil
}

// The longest a rule's name and description are, by Google's.
const (
	ruleNameMost        = 100
	ruleDescriptionMost = 1000
)

// checkRule says what is wrong with a rule as it is sent, filling in what it
// leaves out.
func (api *API) checkRule(ctx context.Context, wanted *protectionRule) error {
	wanted.Name, wanted.Description = strings.TrimSpace(wanted.Name), strings.TrimSpace(wanted.Description)
	if wanted.Name == "" || utf8.RuneCountInString(wanted.Name) > ruleNameMost {
		return invalid("A rule needs a name of up to 100 characters.")
	}
	if utf8.RuneCountInString(wanted.Description) > ruleDescriptionMost {
		return invalid("A rule's description is up to 1,000 characters.")
	}
	for _, each := range []struct {
		value *string
		words []string
		what  string
	}{
		{&wanted.State, []string{ruleActive, ruleInactive}, "state"}, {&wanted.Severity, []string{"LOW", "MEDIUM", "HIGH"}, "severity"},
		{&wanted.Action.Type, []string{actionAudit, actionBlock, actionWarn, actionNoCopy, actionLabel}, "action.type"},
	} {
		if *each.value == "" {
			*each.value = each.words[0]
		}
		if !slices.Contains(each.words, *each.value) {
			return invalid(each.what + " is one of " + strings.Join(each.words, ", ") + ".")
		}
	}
	if wanted.Tree != nil {
		wanted.Condition = wanted.Tree.String()
	}
	condition, err := dlp.Parse(wanted.Condition)
	if dlp.Is(err) {
		return invalid(err.Error())
	}
	if err != nil {
		return err
	}
	wanted.condition = condition
	_, ready, err := api.protections(ctx)
	if err != nil {
		return err
	}
	for _, name := range condition.Detectors() {
		if _, known := ready[name]; !known {
			return invalid("There is no detector " + name + ".")
		}
	}
	if err := api.checkPlaces(ctx, append(slices.Clone(wanted.Scope.Units), wanted.Scope.ExceptUnits...), append(slices.Clone(wanted.Scope.Groups), wanted.Scope.ExceptGroups...)); err != nil {
		return err
	}
	if !wanted.Scope.Everyone && len(wanted.Scope.Units)+len(wanted.Scope.Groups) == 0 {
		return invalid("A rule holds for everyone, or for an org unit or a group it names.")
	}
	return api.checkAction(ctx, wanted)
}

func (api *API) checkAction(ctx context.Context, wanted *protectionRule) error {
	action := &wanted.Action
	if action.Type != actionNoCopy {
		action.Scope = ""
	} else if action.Scope == "" {
		action.Scope = copyViewers
	}
	if action.Type == actionNoCopy && action.Scope != copyViewers && action.Scope != copyEveryone {
		return invalid("action.scope is one of " + copyViewers + ", " + copyEveryone + ".")
	}
	if err := api.checkRuleLabels(ctx, wanted); err != nil {
		return err
	}
	if action.Type != actionLabel {
		action.Labels, action.Free = nil, false
	} else if len(action.Labels) == 0 {
		return invalid("Say which label the rule puts on.")
	}
	if action.Type != actionBlock {
		action.Sharing = nil
	}
	if sharing := action.Sharing; sharing != nil {
		if sharing.Mode != sharingAllow && sharing.Mode != sharingDeny {
			return invalid("action.sharing.mode is one of " + sharingAllow + ", " + sharingDeny + ".")
		}
		if len(sharing.Units)+len(sharing.Groups)+len(sharing.Domains) == 0 {
			return invalid("A sharing condition names an org unit, a group or a domain.")
		}
		for at, domain := range sharing.Domains {
			domain = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(domain), "@"))
			if !strings.Contains(domain, ".") || strings.ContainsAny(domain, " @/") {
				return invalid("A domain is written like example.com, not " + sharing.Domains[at] + ".")
			}
			sharing.Domains[at] = domain
		}
		if err := api.checkPlaces(ctx, sharing.Units, sharing.Groups); err != nil {
			return err
		}
	}
	if !wanted.Alerts.Center {
		wanted.Alerts = protectionAlerts{}
	}
	for _, person := range wanted.Alerts.People {
		if api.addressOf(ctx, person) == "" {
			return invalid("There is no person " + person + " to tell.")
		}
	}
	return nil
}

// checkPlaces says whether units and groups are there.
func (api *API) checkPlaces(ctx context.Context, units, groups []string) error {
	known, err := api.directory.Units(ctx)
	if err != nil {
		return err
	}
	for _, unit := range units {
		if _, found := known.Get(unit); !found {
			return invalid("There is no org unit " + unit + ".")
		}
	}
	if len(groups) == 0 {
		return nil
	}
	if api.checks.CompanyGroups == nil {
		return invalid("This server has no groups.")
	}
	all, err := api.checks.CompanyGroups(ctx)
	if err != nil {
		return err
	}
	for _, id := range groups {
		if !slices.ContainsFunc(all, func(group account.CompanyGroup) bool { return group.ID == id }) {
			return invalid("There is no group " + id + ".")
		}
	}
	return nil
}
