package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"leafen.org/leafen/internal/directory"
	"leafen.org/leafen/internal/drive/dlp"
)

// Data protection, as Google's rules for Drive: what a file holds — a
// resident's number, a word of a list, an expression — decides who it may be
// shared with and who may take it. A rule holds where its scope says: for a
// file in My Drive by its owner's unit and groups, for a shared drive's by
// the drive's unit. The files are looked at beside the requests that change
// them (protection_scan.go); here are the rules and what they ask of a file.

// protectionRule is a rule, its condition read.
type protectionRule struct {
	ID          string           `json:"id"`
	Name        string           `json:"displayName"`
	Description string           `json:"description"`
	State       string           `json:"state"`
	Scope       protectionScope  `json:"scope"`
	Condition   string           `json:"contentCondition"`
	Action      protectionDoes   `json:"action"`
	Severity    string           `json:"severity"`
	Alerts      protectionAlerts `json:"alerts"`
	Created     string           `json:"createTime"`
	Updated     string           `json:"updateTime"`

	// Tree is the condition as its parts, which a screen puts together; sent
	// with a rule, the condition is written from it.
	Tree *dlp.Expression `json:"conditionTree,omitempty"`

	condition dlp.Expression
}

// A rule's states. One taken away is DELETED until what it found is gone.
const (
	ruleActive   = "ACTIVE"
	ruleInactive = "INACTIVE"
	ruleDeleted  = "DELETED"
)

// protectionScope is where a rule holds: for the whole organization, or for
// some units — those below them too — and company groups, but for others.
type protectionScope struct {
	Everyone     bool     `json:"everyone"`
	Units        []string `json:"orgUnitIds"`
	Groups       []string `json:"groupIds"`
	ExceptUnits  []string `json:"exceptOrgUnitIds"`
	ExceptGroups []string `json:"exceptGroupIds"`
}

// protectionAlerts is who hears of what a rule finds: the alert center's
// list, and by mail and notice every administrator or some.
type protectionAlerts struct {
	Center         bool     `json:"alertCenter"`
	Administrators bool     `json:"everyAdministrator"`
	People         []string `json:"userIds"`
}

// The actions of a rule, by the words of Google's Policy API.
const (
	// actionBlock lets no one outside the organization have the file, or
	// with a sharing condition, no one the condition keeps out.
	actionBlock = "blockAccess"
	// actionWarn asks before it is shared outside.
	actionWarn = "warnUser"
	// actionNoCopy keeps people from downloading, copying and printing it.
	actionNoCopy = "restrictCopyPrintDownload"
	// actionLabel puts labels on it.
	actionLabel = "applyLabels"
	// actionAudit only tells the log.
	actionAudit = "auditOnly"
)

// Whom actionNoCopy keeps from it.
const (
	copyViewers  = "VIEWERS_AND_COMMENTERS"
	copyEveryone = "ALL_COLLABORATORS"
)

// protectionDoes is a rule's action: whom it keeps from copying, the labels
// it puts on and whether people may change them after, and who the file may
// be shared with.
type protectionDoes struct {
	Type    string             `json:"type"`
	Scope   string             `json:"scope,omitempty"`
	Labels  []protectionLabel  `json:"labels,omitempty"`
	Free    bool               `json:"allowUserOverride,omitempty"`
	Sharing *protectionSharing `json:"sharing,omitempty"`
}

// protectionLabel is a label a rule puts on, by an option of one of its lists.
type protectionLabel struct {
	Label  string `json:"labelId"`
	Field  string `json:"fieldId,omitempty"`
	Choice string `json:"choiceId,omitempty"`
}

// protectionSharing is a sharing condition: ALLOW, shared with no one but
// these units, groups and domains, or DENY, not with these.
type protectionSharing struct {
	Mode    string   `json:"mode"`
	Units   []string `json:"orgUnitIds"`
	Groups  []string `json:"groupIds"`
	Domains []string `json:"domains"`
}

// protectionDetector is the administrators' own detector.
type protectionDetector struct {
	ID          string   `json:"id"`
	Name        string   `json:"displayName"`
	Description string   `json:"description"`
	Expression  string   `json:"regularExpression,omitempty"`
	Words       []string `json:"words,omitempty"`
	Created     string   `json:"createTime"`
	Updated     string   `json:"updateTime"`
}

// protecting holds the rules as they are, read once and again after a change.
type protecting struct {
	sync.RWMutex
	read bool
	// round is protection_state's, as the rules were read.
	round     int64
	rules     []*protectionRule
	detectors []protectionDetector
	ready     map[string]dlp.Detector
	// raised says that an alert has its people told yet.
	raised atomic.Bool
}

// protectionRound is the round of the rules as they were read last.
func (api *API) protectionRound() int64 {
	api.protection.RLock()
	defer api.protection.RUnlock()
	return api.protection.round
}

// protections are the rules and the detectors now.
func (api *API) protections(ctx context.Context) ([]*protectionRule, map[string]dlp.Detector, error) {
	api.protection.RLock()
	rules, ready, read := api.protection.rules, api.protection.ready, api.protection.read
	api.protection.RUnlock()
	if read {
		return rules, ready, nil
	}
	api.protection.Lock()
	defer api.protection.Unlock()
	if api.protection.read {
		return api.protection.rules, api.protection.ready, nil
	}
	// The round first: a change that comes between has the files looked at again.
	var round int64
	if err := api.store.DB().QueryRowContext(ctx, `SELECT round FROM protection_state WHERE id = 1`).Scan(&round); err != nil {
		return nil, nil, err
	}
	rules, detectors, err := readProtections(ctx, api.store.DB())
	if err != nil {
		return nil, nil, err
	}
	ready = map[string]dlp.Detector{}
	for _, one := range detectors {
		detector := dlp.Detector{Words: one.Words}
		if one.Expression != "" {
			if detector.Expression, err = dlp.NewExpression(one.Expression); err != nil {
				log.Printf("drive: the detector %s can't be read: %v", one.ID, err)
				continue
			}
		}
		ready[one.ID] = detector
	}
	api.protection.round = round
	api.protection.rules, api.protection.detectors, api.protection.ready, api.protection.read = rules, detectors, ready, true
	return rules, ready, nil
}

// protectionsChanged has the rules read again.
func (api *API) protectionsChanged() {
	api.protection.Lock()
	api.protection.read = false
	api.protection.Unlock()
}

func readProtections(ctx context.Context, q querier) ([]*protectionRule, []protectionDetector, error) {
	rules, detectors := []*protectionRule{}, []protectionDetector{}
	rows, err := q.QueryContext(ctx, `SELECT id, name, description, state, scope, condition, action, severity, alerts, created_time, updated_time
		FROM protection_rules WHERE state <> 'DELETED' ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		one := &protectionRule{}
		var scope, action, alerts string
		if err := rows.Scan(&one.ID, &one.Name, &one.Description, &one.State, &scope, &one.Condition, &action, &one.Severity, &alerts, &one.Created, &one.Updated); err != nil {
			return nil, nil, err
		}
		if err := errors.Join(json.Unmarshal([]byte(scope), &one.Scope), json.Unmarshal([]byte(action), &one.Action),
			json.Unmarshal([]byte(alerts), &one.Alerts)); err != nil {
			return nil, nil, err
		}
		if one.condition, err = dlp.Parse(one.Condition); err != nil {
			return nil, nil, err
		}
		one.Tree = &one.condition
		rules = append(rules, one)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	rows.Close()
	own, err := q.QueryContext(ctx, `SELECT id, name, description, COALESCE(expression, ''), COALESCE(words, 'null'), created_time, updated_time
		FROM protection_detectors ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, nil, err
	}
	defer own.Close()
	for own.Next() {
		one, words := protectionDetector{}, ""
		if err := own.Scan(&one.ID, &one.Name, &one.Description, &one.Expression, &words, &one.Created, &one.Updated); err != nil {
			return nil, nil, err
		}
		if err := json.Unmarshal([]byte(words), &one.Words); err != nil {
			return nil, nil, err
		}
		detectors = append(detectors, one)
	}
	return rules, detectors, own.Err()
}

// protectedPlace is where a file stands for the rules' scopes: its owner's
// unit and groups, or its shared drive's unit.
type protectedPlace struct {
	unit   string
	groups []string
}

func (api *API) placeOf(ctx context.Context, q querier, item *file) (protectedPlace, error) {
	if item.Drive.Valid {
		unit, err := driveUnit(ctx, q, item.Drive.String)
		return protectedPlace{unit: unit}, err
	}
	unit, err := api.directory.UnitOf(ctx, item.Owner.String)
	if err != nil || api.checks.InCompanyGroups == nil {
		return protectedPlace{unit: unit}, err
	}
	groups, err := api.checks.InCompanyGroups(ctx, item.Owner.String)
	return protectedPlace{unit, groups}, err
}

// holds says whether a rule, being on, holds at a place.
func (rule *protectionRule) holds(units directory.Units, place protectedPlace) bool {
	return rule.State == ruleActive && rule.Scope.covers(units, place)
}

// covers says whether a place is in a scope. Where its units and its groups
// say otherwise, the groups do; among units, the nearest one named does.
func (scope protectionScope) covers(units directory.Units, place protectedPlace) bool {
	among := func(groups []string) bool {
		return slices.ContainsFunc(groups, func(group string) bool { return slices.Contains(place.groups, group) })
	}
	if among(scope.ExceptGroups) {
		return false
	}
	if among(scope.Groups) {
		return true
	}
	above := func(unit string) bool { return units.Under(place.unit, unit) }
	left := slices.DeleteFunc(slices.Clone(scope.ExceptUnits), func(unit string) bool { return !above(unit) })
	if scope.Everyone && len(left) == 0 {
		return true
	}
	return slices.ContainsFunc(scope.Units, func(unit string) bool {
		return above(unit) && !slices.ContainsFunc(left, func(out string) bool { return units.Under(out, unit) })
	})
}

// does is a rule's action as a bit of the rules a file is read with
// (rulesOfDrive); 0 for one that keeps no one from anything.
func (rule *protectionRule) does() driveRules {
	switch {
	case rule.Action.Type == actionBlock && rule.Action.Sharing != nil:
		return ruleProtectedBySharing
	case rule.Action.Type == actionBlock:
		return ruleProtectedInside
	case rule.Action.Type == actionWarn:
		return ruleProtectedWarns
	case rule.Action.Type == actionNoCopy && rule.Action.Scope == copyEveryone:
		return ruleProtectedFromWriters
	case rule.Action.Type == actionNoCopy:
		return ruleProtectedFromReaders
	}
	return 0
}

// rulesFinding are the rules that found something in a file and hold for it,
// of those whose action is one of some.
func (api *API) rulesFinding(ctx context.Context, q querier, item *file, does driveRules) ([]*protectionRule, error) {
	if !item.Rules.has(does) {
		return nil, nil
	}
	found, err := idsOf(ctx, q, `SELECT rule_id FROM protection_findings WHERE file_id = ? AND holds = 1`, item.ID)
	if err != nil {
		return nil, err
	}
	rules, _, err := api.protections(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(rules), func(rule *protectionRule) bool {
		return rule.State != ruleActive || !does.has(rule.does()) || !slices.Contains(found, rule.ID)
	}), nil
}

// protectedFrom says whether a rule keeps a person from a file for what it
// holds, whatever was shared with them: from someone outside the organization,
// or whom its sharing condition keeps out. What they were given stays, and
// opens the file to them again once the rule finds nothing in it.
func (api *API) protectedFrom(ctx context.Context, q querier, person member, item *file) (bool, error) {
	if !item.Rules.has(ruleProtectedInside|ruleProtectedBySharing) || person.domainAdmin {
		return false, nil
	}
	// Anyone with the link is let by no rule that keeps an item from someone (allows).
	if person.anonymous() {
		return true, nil
	}
	outside, err := api.isOutside(ctx, person.UserID)
	if err != nil || outside && item.Rules.has(ruleProtectedInside) {
		return outside, err
	}
	if !item.Rules.has(ruleProtectedBySharing) {
		return false, nil
	}
	rule, err := api.keepingFrom(ctx, q, item, recipient{userID: person.UserID, outside: outside})
	return rule != nil, err
}

// protectionAllows says whether the data protection rules let an item be
// shared so. A rule that warns of sharing outside refuses it as a warning to
// a request that asked to be told, and lets one that didn't go on; each is in
// the rules' log with what came of it.
func (api *API) protectionAllows(ctx context.Context, q querier, person member, item *file, wanted permissionInput, to recipient) error {
	rule, err := api.keepingFrom(ctx, q, item, to)
	if err != nil {
		return err
	}
	if rule != nil {
		api.ruleActed(person, rule, item, to, "BLOCKED")
		return about(forbidden("sensitiveContentBlocked", "What this item holds keeps it from being shared so, by the organization's data protection rules."), to.shown)
	}
	if !to.outside && wanted.Type != "anyone" {
		return nil
	}
	warns, err := api.rulesFinding(ctx, q, item, ruleProtectedWarns)
	if err != nil || len(warns) == 0 {
		return err
	}
	if wanted.warn {
		api.ruleActed(person, warns[0], item, to, "WARNED")
		return about(forbidden("sensitiveContentWarning", "This item may hold sensitive content, which asks for care in sharing it outside the organization."), to.shown)
	}
	api.ruleActed(person, warns[0], item, to, "SHARED")
	return nil
}

// keepingFrom is the first rule that keeps a file from whom it would be
// shared with, nil for none: to is a person, an address with no account
// here, a group, the organization or a target audience; or, empty, anyone
// with the link.
func (api *API) keepingFrom(ctx context.Context, q querier, item *file, to recipient) (*protectionRule, error) {
	rules, err := api.rulesFinding(ctx, q, item, ruleProtectedInside|ruleProtectedBySharing)
	if err != nil || len(rules) == 0 {
		return nil, err
	}
	units, err := api.directory.Units(ctx)
	if err != nil {
		return nil, err
	}
	whom := sharedWith{anyone: to.userID == "" && to.address == "" && to.group == "" && to.organization == "", outside: to.outside}
	switch {
	case to.userID != "":
		if whom.place, err = api.placeOf(ctx, q, &file{Owner: sql.NullString{String: to.userID, Valid: true}}); err != nil {
			return nil, err
		}
		_, whom.domain, _ = strings.Cut(api.addressOf(ctx, to.userID), "@")
	case to.address != "":
		_, whom.domain, _ = strings.Cut(to.address, "@")
	case to.group != "":
		whom.place = protectedPlace{groups: []string{to.group}}
	case to.organization != "":
		whom.place, whom.whole = protectedPlace{unit: units.Top().ID}, true
	}
	for _, rule := range rules {
		if !rule.Action.Sharing.allows(units, whom) {
			return rule, nil
		}
	}
	return nil, nil
}

// sharedWith is whom a file would be shared with, as a sharing condition
// looks at them: the unit and groups of an account, the domain of an address.
type sharedWith struct {
	place  protectedPlace
	domain string
	// outside is someone outside the organization, whole the organization or
	// an audience of it, and anyone whoever has the link.
	outside, whole, anyone bool
}

// allows says whether a rule that blocks sharing lets a file be shared with
// someone: with none of these, the organization's own people, groups and
// audiences; ALLOW, whom it names; DENY, whom it doesn't. Anyone with the
// link is let by none.
func (sharing *protectionSharing) allows(units directory.Units, whom sharedWith) bool {
	if whom.anyone {
		return false
	}
	if sharing == nil {
		return !whom.outside
	}
	named := whom.place.unit != "" && slices.ContainsFunc(sharing.Units, func(unit string) bool { return units.Under(whom.place.unit, unit) }) ||
		slices.ContainsFunc(sharing.Groups, func(group string) bool { return slices.Contains(whom.place.groups, group) }) ||
		slices.ContainsFunc(sharing.Domains, func(each string) bool { return strings.EqualFold(each, whom.domain) })
	if sharing.Mode == sharingDeny {
		// The whole organization, or an audience of it, may hold whom it names.
		return !named && (!whom.whole || len(sharing.Units)+len(sharing.Groups) == 0)
	}
	return named
}

// The modes of a sharing condition.
const (
	sharingAllow = "ALLOW"
	sharingDeny  = "DENY"
)
