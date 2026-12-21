package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/directory"
)

// Where the administrators keep the trust rules (trust.go) and turn them on:
// the settings for sharing outside are made into rules then, and stand again
// as they were when the rules are turned off, which deletes them.
// The routes and what they carry are contracts/drive-trust-wire.json's.
const TrustRoot = "/drive/admin/leafen/v1/trust/"

func (api *API) trustRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle(trustRulesListHTTPMethod+" "+trustRulesListPath, api.admin(api.listTrust))
	handle(trustRulesCreateHTTPMethod+" "+trustRulesCreatePath, api.admin(api.saveTrust))
	handle(trustRulesUpdateHTTPMethod+" "+trustRulesUpdatePath, api.admin(api.saveTrust))
	handle(trustRulesDeleteHTTPMethod+" "+trustRulesDeletePath, api.admin(api.deleteTrust))
	handle(trustStateUpdateHTTPMethod+" "+trustStateUpdatePath, api.admin(api.turnTrust))
}

func (api *API) listTrust(response http.ResponseWriter, request *http.Request, _ member) {
	rules, on, err := api.trustRules(request.Context())
	if err != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, trustRulesWire{Enabled: on, Rules: rules})
}

// writeTrust changes the rules in one write and has them read again.
func (api *API) writeTrust(ctx context.Context, change func(*sql.Tx) error) error {
	err := api.labelWrite(ctx, func(_ context.Context, tx *sql.Tx) error { return change(tx) })
	api.trustChanged()
	return err
}

func putTrust(ctx context.Context, tx *sql.Tx, rule *trustRule) error {
	scope, _ := json.Marshal(rule.Scope)
	conditions, _ := json.Marshal(rule.Conditions)
	now := Now()
	_, err := tx.ExecContext(ctx, `INSERT INTO trust_rules (id, standard, name, description, state, scope, sharing, receiving, conditions, action, created_time, updated_time)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (id) DO UPDATE SET name = excluded.name, description = excluded.description, state = excluded.state, scope = excluded.scope,
		sharing = excluded.sharing, receiving = excluded.receiving, conditions = excluded.conditions, action = excluded.action, updated_time = excluded.updated_time`,
		rule.ID, rule.Standard, rule.Name, rule.Description, rule.State, string(scope), rule.Sharing, rule.Receiving, string(conditions), rule.Action, now, now)
	return err
}

func (api *API) saveTrust(response http.ResponseWriter, request *http.Request, _ member) {
	wanted := &trustRule{}
	if err := readJSON(request.Body, wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx := request.Context()
	rules, on, err := api.trustRules(ctx)
	if err != nil {
		writeBackendError(response)
		return
	}
	if !on {
		writeFailure(response, &apiError{status: http.StatusBadRequest, reason: "trustRulesOff", message: "Turn the trust rules on first."})
		return
	}
	act := "CREATE_TRUST_RULE"
	if wanted.ID = request.PathValue("id"); wanted.ID != "" {
		act = "CHANGE_TRUST_RULE"
		at := slices.IndexFunc(rules, func(rule *trustRule) bool { return rule.ID == wanted.ID })
		if at < 0 {
			writeFailure(response, noTrust(wanted.ID))
			return
		}
		// A standard rule is only turned on and off.
		if rules[at].Standard != "" {
			kept := *rules[at]
			kept.State = wanted.State
			wanted = &kept
		}
	} else {
		wanted.ID = NewID()
	}
	if err = api.checkTrust(ctx, wanted); err == nil {
		err = api.writeTrust(ctx, func(tx *sql.Tx) error { return putTrust(ctx, tx, wanted) })
	}
	if err != nil {
		writeFailure(response, err)
		return
	}
	api.tellLog(ctx, act, "RULE_NAME", wanted.Name, "NEW_VALUE", wanted.State)
	writeJSON(response, http.StatusOK, wanted)
}

func noTrust(id string) error {
	return &apiError{status: http.StatusNotFound, reason: "notFound", message: "There is no trust rule " + id + "."}
}

func (api *API) deleteTrust(response http.ResponseWriter, request *http.Request, _ member) {
	ctx, id, name, standard := request.Context(), request.PathValue("id"), "", ""
	if err := api.writeTrust(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT name, standard FROM trust_rules WHERE id = ?`, id).Scan(&name, &standard); err != nil {
			return noTrust(id)
		}
		if standard != "" {
			return invalid("A standard rule isn't deleted; turn it off.")
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM trust_rules WHERE id = ?`, id)
		return err
	}); err != nil {
		writeFailure(response, err)
		return
	}
	api.tellLog(ctx, "DELETE_TRUST_RULE", "RULE_NAME", name)
	response.WriteHeader(http.StatusNoContent)
}

// turnTrust turns the rules on, made of the settings for sharing outside as
// they are, or off, which deletes them.
func (api *API) turnTrust(response http.ResponseWriter, request *http.Request, person member) {
	// Names are what the rules made of the settings are called (trustNames).
	var wanted trustTurnWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx := request.Context()
	_, on, err := api.trustRules(ctx)
	if err == nil && on != wanted.Enabled {
		var made []*trustRule
		if wanted.Enabled {
			made, err = api.trustOfSettings(ctx, wanted.Names)
		}
		if err == nil {
			err = api.writeTrust(ctx, func(tx *sql.Tx) error {
				if _, err := tx.ExecContext(ctx, `DELETE FROM trust_rules`); err != nil {
					return err
				}
				for _, rule := range made {
					if err := putTrust(ctx, tx, rule); err != nil {
						return err
					}
				}
				since := ""
				if wanted.Enabled {
					since = Now()
				}
				_, err := tx.ExecContext(ctx, `UPDATE trust_state SET on_since = ? WHERE id = 1`, since)
				return err
			})
		}
		if err == nil {
			api.tellLog(ctx, map[bool]string{true: "TURN_TRUST_RULES_ON", false: "TURN_TRUST_RULES_OFF"}[wanted.Enabled])
		}
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	api.listTrust(response, request, person)
}

// trustOfSettings are the rules that let what the settings for sharing
// outside let now: the two standard ones, and one for each unit and group
// that has settings of its own.
func (api *API) trustOfSettings(ctx context.Context, names map[string]string) ([]*trustRule, error) {
	everyone := protectionScope{Everyone: true}
	top, err := api.directory.Setting(ctx, "", externalSharing)
	if err != nil {
		return nil, err
	}
	units, err := api.directory.Units(ctx)
	if err != nil {
		return nil, err
	}
	// The rules of a place leave out those below it with settings of their own.
	type placeSet struct {
		unit, group string
		values      directory.Values
	}
	var own []placeSet
	set, err := api.directory.Settings(ctx)
	if err != nil {
		return nil, err
	}
	for _, each := range set {
		if each.Type != externalSharing || each.Unit == units.Top().ID {
			continue
		}
		values, err := api.directory.Setting(ctx, each.Unit, externalSharing)
		if err != nil {
			return nil, err
		}
		own = append(own, placeSet{unit: each.Unit, values: values})
	}
	grouped, err := api.directory.GroupSettings(ctx)
	if err != nil {
		return nil, err
	}
	for _, each := range grouped {
		if each.Type == externalSharing {
			values := maps.Clone(api.directory.Defaults()[externalSharing])
			maps.Copy(values, each.Value)
			own = append(own, placeSet{group: each.Group, values: values})
		}
	}
	for _, each := range own {
		if each.group != "" {
			everyone.ExceptGroups = append(everyone.ExceptGroups, each.group)
		} else {
			everyone.ExceptUnits = append(everyone.ExceptUnits, each.unit)
		}
	}
	rules := []*trustRule{
		{Standard: "INSIDE", Name: "[Default] Users in my organization can share and receive within the organization", State: ruleActive, Scope: protectionScope{Everyone: true},
			Sharing: true, Receiving: true, Conditions: []trustCondition{{Type: trustOrganization}}, Action: trustAllows},
		{Standard: "ACCOUNTS", Name: "[Default] Users in my organization can share with anyone who has an account", State: ruleInactive, Scope: protectionScope{Everyone: true},
			Sharing: true, Receiving: true, Conditions: []trustCondition{{Type: trustAccounts, Visitors: true}}, Action: trustAllows},
	}
	rules = append(rules, trustOfValues(names, "", everyone, top)...)
	for _, each := range own {
		scope, name := protectionScope{Units: []string{each.unit}}, api.unitPath(ctx, each.unit)
		if each.group != "" {
			scope, name = protectionScope{Groups: []string{each.group}}, api.companyGroupName(ctx, each.group)
		}
		for _, other := range own {
			if each.group == "" && other.group != "" {
				scope.ExceptGroups = append(scope.ExceptGroups, other.group)
			}
			if each.group == "" && other.group == "" && other.unit != each.unit && units.Under(other.unit, each.unit) {
				scope.ExceptUnits = append(scope.ExceptUnits, other.unit)
			}
		}
		rules = append(rules, trustOfValues(names, name, scope, each.values)...)
	}
	for _, rule := range rules {
		rule.ID = NewID()
	}
	return rules, nil
}

// trustNames are what the rules made of the settings are called, where the
// asker names them nothing else.
var trustNames = map[string]string{
	"shareOutside": "Share outside the organization", "shareListed": "Share with allowlisted domains",
	"receiveOutside": "Receive from outside the organization", "receiveListed": "Receive from allowlisted domains",
}

// trustOfValues are the rules of one place's settings: none for one that
// shares nothing outside and receives nothing from there.
func trustOfValues(names map[string]string, place string, scope protectionScope, values directory.Values) []*trustRule {
	if place != "" {
		place = " (" + place + ")"
	}
	var rules []*trustRule
	add := func(kind string, sharing bool, action string, condition trustCondition) {
		name := strings.TrimSpace(names[kind])
		if name == "" || utf8.RuneCountInString(name) > ruleNameMost {
			name = trustNames[kind]
		}
		rules = append(rules, &trustRule{Name: name + place, State: ruleActive, Scope: scope, Sharing: sharing, Receiving: !sharing, Conditions: []trustCondition{condition}, Action: action})
	}
	warned := func(flag string) string {
		if values.Flag(flag) {
			return trustWarns
		}
		return trustAllows
	}
	accounts, listed := trustCondition{Type: trustAccounts, Visitors: true}, trustCondition{Type: trustAllowlist, Visitors: true}
	switch values.Word("externalSharingMode") {
	case "ALLOWED":
		accounts.Visitors = values.Flag("allowNonGoogleInvites")
		add("shareOutside", true, warned("warnForExternalSharing"), accounts)
		add("receiveOutside", false, trustAllows, trustCondition{Type: trustAccounts, Visitors: true})
	case "ALLOWLISTED_DOMAINS":
		listed.Visitors = values.Flag("allowNonGoogleInvitesInAllowlistedDomains")
		add("shareListed", true, warned("warnForSharingOutsideAllowlistedDomains"), listed)
		if values.Flag("allowReceivingFilesOutsideAllowlistedDomains") {
			add("receiveOutside", false, trustAllows, trustCondition{Type: trustAccounts, Visitors: true})
		} else {
			add("receiveListed", false, trustAllows, trustCondition{Type: trustAllowlist, Visitors: true})
		}
	default:
		if values.Flag("allowReceivingExternalFiles") {
			add("receiveOutside", false, trustAllows, trustCondition{Type: trustAccounts, Visitors: true})
		}
	}
	return rules
}

// trustConditionsMost is how many conditions a rule has, as Google's.
const trustConditionsMost = 150

// checkTrust says what is wrong with a rule as it is sent.
func (api *API) checkTrust(ctx context.Context, wanted *trustRule) error {
	wanted.Name, wanted.Description = strings.TrimSpace(wanted.Name), strings.TrimSpace(wanted.Description)
	if wanted.Name == "" || utf8.RuneCountInString(wanted.Name) > ruleNameMost+100 || utf8.RuneCountInString(wanted.Description) > ruleDescriptionMost {
		return invalid("A rule needs a name of up to 200 characters, and a description of up to 1,000.")
	}
	if wanted.State == "" {
		wanted.State = ruleActive
	}
	if wanted.State != ruleActive && wanted.State != ruleInactive {
		return invalid("state is one of ACTIVE, INACTIVE.")
	}
	if !slices.Contains([]string{trustAllows, trustWarns, trustBlocks}, wanted.Action) {
		return invalid("action is one of ALLOW, WARN, BLOCK.")
	}
	if !wanted.Sharing && !wanted.Receiving {
		return invalid("A rule is for sharing files, for receiving them, or for both.")
	}
	scope := wanted.Scope
	if !scope.Everyone && len(scope.Units)+len(scope.Groups) == 0 {
		return invalid("A rule holds for everyone, or for an org unit or a group it names.")
	}
	if len(wanted.Conditions) == 0 || len(wanted.Conditions) > trustConditionsMost {
		return invalid("A rule has from 1 to 150 conditions.")
	}
	units, groups := append(slices.Clone(scope.Units), scope.ExceptUnits...), append(slices.Clone(scope.Groups), scope.ExceptGroups...)
	for at, condition := range wanted.Conditions {
		switch condition.Type {
		case trustUser:
			id, err := api.userKey(ctx, condition.Value)
			if err != nil {
				return err
			}
			if id == "" || api.addressOf(ctx, id) == "" {
				return invalid("There is no person " + condition.Value + " in the drive.")
			}
			wanted.Conditions[at].Value = id
		case trustUnit:
			units = append(units, condition.Value)
		case trustGroup:
			groups = append(groups, condition.Value)
		case trustDomain:
			domain := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(condition.Value), "@"))
			if !strings.Contains(domain, ".") || strings.ContainsAny(domain, " @/") {
				return invalid("A domain is written like example.com, not " + condition.Value + ".")
			}
			wanted.Conditions[at].Value = domain
		case trustOrganization, trustAllowlist, trustAccounts:
			wanted.Conditions[at].Value = ""
		default:
			return invalid("A condition's type is one of USER, ORG_UNIT, GROUP, ORGANIZATION, DOMAIN, ALLOWLIST, ANYONE_WITH_ACCOUNT.")
		}
	}
	return api.checkPlaces(ctx, units, groups)
}
