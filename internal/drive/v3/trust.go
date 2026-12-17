package v3

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/directory"
)

// Trust rules, as Google's for Drive: who shares files with whom. While they
// are on they stand in place of the settings for sharing outside the
// organization. A rule is for the files some own — people of a unit or a
// group, a unit's shared drives — as they share them, or for some people as
// they receive others'; it names whom that is about, and lets it, lets it
// with a warning, or blocks it. Of the rules that are met a block stands
// first, then one that lets it, then a warning; where none is met it isn't
// let. What was shared before is asked the same way each time it is opened.

// trustRule is a rule.
type trustRule struct {
	ID          string           `json:"id"`
	Standard    string           `json:"standard,omitempty"`
	Name        string           `json:"displayName"`
	Description string           `json:"description"`
	State       string           `json:"state"`
	Scope       protectionScope  `json:"scope"`
	Sharing     bool             `json:"sharingFiles"`
	Receiving   bool             `json:"receivingFiles"`
	Conditions  []trustCondition `json:"conditions"`
	Action      string           `json:"action"`
	Created     string           `json:"createTime,omitempty"`
	Updated     string           `json:"updateTime,omitempty"`
}

// trustCondition is whom a rule is about: Value is a person's, a unit's or a
// group's ID, or a mail domain; Visitors takes those with no account here in.
type trustCondition struct {
	Type     string `json:"type"`
	Value    string `json:"value,omitempty"`
	Visitors bool   `json:"includeVisitors,omitempty"`
}

// Whom a condition is about, and what a rule does.
const (
	trustUser         = "USER"
	trustUnit         = "ORG_UNIT"
	trustGroup        = "GROUP"
	trustOrganization = "ORGANIZATION"
	trustDomain       = "DOMAIN"
	trustAllowlist    = "ALLOWLIST"
	trustAccounts     = "ANYONE_WITH_ACCOUNT"

	trustAllows = "ALLOW"
	trustWarns  = "WARN"
	trustBlocks = "BLOCK"
)

// trusting holds the rules as they are, read once and again after a change,
// and for a moment whose place is whose.
type trusting struct {
	sync.RWMutex
	read   bool
	on     bool
	rules  []*trustRule
	places map[string]trustPlace
}

// trustPlace is what someone was found to be, and until when that is taken to
// be so: many files are one person's.
type trustPlace struct {
	side  trusted
	until time.Time
}

// trustKept is how long a person's place is taken to be as it was.
const trustKept = 15 * time.Second

// trustRules are the rules, and whether they are on.
func (api *API) trustRules(ctx context.Context) ([]*trustRule, bool, error) {
	api.trust.RLock()
	rules, on, read := api.trust.rules, api.trust.on, api.trust.read
	api.trust.RUnlock()
	if read {
		return rules, on, nil
	}
	api.trust.Lock()
	defer api.trust.Unlock()
	if api.trust.read {
		return api.trust.rules, api.trust.on, nil
	}
	db := api.store.DB()
	if err := db.QueryRowContext(ctx, `SELECT on_since <> '' FROM trust_state WHERE id = 1`).Scan(&on); err != nil {
		return nil, false, err
	}
	rules, err := readTrustRules(ctx, db)
	if err != nil {
		return nil, false, err
	}
	api.trust.rules, api.trust.on, api.trust.read, api.trust.places = rules, on, true, map[string]trustPlace{}
	return rules, on, nil
}

func (api *API) trustChanged() {
	api.trust.Lock()
	api.trust.read = false
	api.trust.Unlock()
}

func readTrustRules(ctx context.Context, q querier) ([]*trustRule, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, standard, name, description, state, scope, sharing, receiving, conditions, action, created_time, updated_time
		FROM trust_rules ORDER BY standard DESC, name COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := []*trustRule{}
	for rows.Next() {
		one, scope, conditions := &trustRule{}, "", ""
		if err := rows.Scan(&one.ID, &one.Standard, &one.Name, &one.Description, &one.State, &scope, &one.Sharing, &one.Receiving, &conditions, &one.Action,
			&one.Created, &one.Updated); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(scope), &one.Scope); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(conditions), &one.Conditions); err != nil {
			return nil, err
		}
		rules = append(rules, one)
	}
	return rules, rows.Err()
}

// trusted is one side of a share: whose files they are, or who has them.
type trusted struct {
	userID, address string
	place           protectedPlace
	outside         bool
}

// anyone says whether it is whoever has a link, none by name.
func (one trusted) anyone() bool { return one.outside && one.userID == "" && one.address == "" }

// side is a person, or an address with no account here, as the rules look
// at them.
func (api *API) side(ctx context.Context, userID, address string) (trusted, error) {
	if userID == "" || userID == AnonymousID {
		return trusted{address: address, outside: true}, nil
	}
	api.trust.RLock()
	kept, known := api.trust.places[userID]
	api.trust.RUnlock()
	if known && time.Now().Before(kept.until) {
		return kept.side, nil
	}
	one := trusted{userID: userID, address: api.addressOf(ctx, userID)}
	if one.address == "" {
		one.address = address
	}
	var err error
	if one.outside, err = api.isOutside(ctx, userID); err != nil {
		return one, err
	}
	if one.place.unit, err = api.directory.UnitOf(ctx, userID); err != nil {
		return one, err
	}
	if api.checks.InCompanyGroups != nil {
		if one.place.groups, err = api.checks.InCompanyGroups(ctx, userID); err != nil {
			return one, err
		}
	}
	api.trust.Lock()
	if api.trust.places == nil || len(api.trust.places) > 10_000 {
		api.trust.places = map[string]trustPlace{}
	}
	api.trust.places[userID] = trustPlace{one, time.Now().Add(trustKept)}
	api.trust.Unlock()
	return one, nil
}

// trusts is what the rules make of an owner's files reaching someone: as the
// owner shares them, where the owner is of the organization, and as the other
// receives them, where they are. Both must let it, and the stricter says
// whether with a warning. rule is the one that decided, nil for none met.
func (api *API) trusts(ctx context.Context, rules []*trustRule, owner, other trusted) (action string, rule *trustRule, err error) {
	units, err := api.directory.Units(ctx)
	if err != nil {
		return trustBlocks, nil, err
	}
	action = trustAllows
	for _, way := range []struct {
		whose, about trusted
		takes        func(*trustRule) bool
	}{{owner, other, func(rule *trustRule) bool { return rule.Sharing }}, {other, owner, func(rule *trustRule) bool { return rule.Receiving }}} {
		if way.whose.outside {
			continue
		}
		said, by, err := api.weigh(ctx, rules, units, way.whose, way.about, way.takes)
		if err != nil || said == trustBlocks {
			return trustBlocks, by, err
		}
		if said == trustWarns {
			action, rule = said, by
		}
	}
	return action, rule, nil
}

// weigh is what the rules for someone say of another, of the rules of one way.
func (api *API) weigh(ctx context.Context, rules []*trustRule, units directory.Units, whose, about trusted, takes func(*trustRule) bool) (string, *trustRule, error) {
	met := map[string]*trustRule{}
	for _, rule := range rules {
		if rule.State != ruleActive || !takes(rule) || !rule.Scope.covers(units, whose.place) || met[rule.Action] != nil {
			continue
		}
		for _, condition := range rule.Conditions {
			is, err := api.meets(ctx, condition, units, about, rule.Action == trustBlocks)
			if err != nil {
				return trustBlocks, nil, err
			}
			if is {
				met[rule.Action] = rule
				break
			}
		}
	}
	for _, action := range []string{trustBlocks, trustAllows, trustWarns} {
		if rule := met[action]; rule != nil {
			return action, rule, nil
		}
	}
	return trustBlocks, nil, nil
}

// meets says whether a condition is about someone. One with no account here
// is let in only by a condition that takes visitors in; a block is of them
// too.
func (api *API) meets(ctx context.Context, condition trustCondition, units directory.Units, about trusted, blocks bool) (bool, error) {
	// Whoever has the link is anyone at all, whom only a rule for anyone, those
	// with no account here too, is about.
	if about.anyone() {
		return condition.Type == trustAccounts && (condition.Visitors || blocks), nil
	}
	if about.userID == "" && about.outside && !condition.Visitors && !blocks {
		return false, nil
	}
	switch condition.Type {
	case trustUser:
		return condition.Value == about.userID, nil
	case trustUnit:
		return !about.outside && units.Under(about.place.unit, condition.Value), nil
	case trustGroup:
		return slices.Contains(about.place.groups, condition.Value), nil
	case trustOrganization:
		return !about.outside, nil
	case trustDomain:
		_, domain, _ := strings.Cut(about.address, "@")
		return domain != "" && strings.EqualFold(domain, condition.Value), nil
	case trustAllowlist:
		return api.directory.Allowlists(ctx, about.address)
	case trustAccounts:
		return true, nil
	}
	return false, nil
}

// trustOwner is whose files an item is, as the rules look at them: its owner,
// or its shared drive, by the unit that is in.
func (api *API) trustOwner(ctx context.Context, q querier, item *file) (trusted, error) {
	if !item.Drive.Valid {
		return api.side(ctx, item.Owner.String, "")
	}
	return api.trustDrive(ctx, q, item.Drive.String)
}

func (api *API) trustDrive(ctx context.Context, q querier, driveID string) (trusted, error) {
	unit, err := driveUnit(ctx, q, driveID)
	if err != nil {
		return trusted{}, err
	}
	if unit == "" {
		units, err := api.directory.Units(ctx)
		if err != nil {
			return trusted{}, err
		}
		unit = units.Top().ID
	}
	return trusted{place: protectedPlace{unit: unit}}, nil
}

// distrusted says whether the rules, while they are on, keep an owner's files
// from someone; on is false while they are off, and the settings say.
func (api *API) distrusted(ctx context.Context, owner func() (trusted, error), person string) (shut, on bool, err error) {
	rules, on, err := api.trustRules(ctx)
	if err != nil || !on {
		return false, on, err
	}
	whose, err := owner()
	if err != nil {
		return true, on, err
	}
	other, err := api.side(ctx, person, "")
	if err != nil {
		return true, on, err
	}
	action, _, err := api.trusts(ctx, rules, whose, other)
	return action == trustBlocks, on, err
}

// publishes says whether an item may be opened to anyone with the link: as
// the settings for sharing outside let, or, while the trust rules are on, as
// they let its owner share with anyone, where the settings let files be
// published at all.
func (api *API) publishes(ctx context.Context, q querier, item *file, values directory.Values) (bool, error) {
	return api.publishesOf(ctx, func() (trusted, error) { return api.trustOwner(ctx, q, item) }, values)
}

// publishesOf is publishes for what an owner, or a shared drive, has.
func (api *API) publishesOf(ctx context.Context, whose func() (trusted, error), values directory.Values) (bool, error) {
	rules, on, err := api.trustRules(ctx)
	if err != nil || !on {
		return err == nil && mayPublish(values), err
	}
	if !values.Flag("allowPublishingFiles") {
		return false, nil
	}
	owner, err := whose()
	if err != nil {
		return false, err
	}
	action, _, err := api.trusts(ctx, rules, owner, trusted{outside: true})
	return action != trustBlocks, err
}

// trustAllowsShare is sharingAllows by the rules, while they are on, for a
// share with a person or an address.
func (api *API) trustAllowsShare(ctx context.Context, q querier, person member, item *file, wanted permissionInput, to recipient, rules []*trustRule) error {
	owner, err := api.trustOwner(ctx, q, item)
	if err != nil {
		return err
	}
	other, err := api.side(ctx, to.userID, to.address)
	if err != nil {
		return err
	}
	action, rule, err := api.trusts(ctx, rules, owner, other)
	if err != nil {
		return err
	}
	switch {
	case action == trustBlocks:
		api.trustActed(person, rule, item, to, "BLOCKED")
		return about(forbidden("shareOutNotPermitted", "The organization's trust rules don't let this item be shared with "+to.shown+"."), to.shown)
	case action == trustWarns && wanted.warn:
		api.trustActed(person, rule, item, to, "WARNED")
		return about(forbidden("shareOutWarning", "The organization asks for care in sharing with "+to.shown+"."), to.shown)
	case action == trustWarns:
		api.trustActed(person, rule, item, to, "SHARED")
	}
	return nil
}

// trustActed tells the rules' log what a trust rule did as someone shared.
func (api *API) trustActed(person member, rule *trustRule, item *file, to recipient, outcome string) {
	detail := map[string]any{"rule_type": "TRUST", "triggered_action": "trustRule", "outcome": outcome, "recipients": to.shown}
	if rule != nil {
		detail["rule_id"], detail["rule_name"] = rule.ID, rule.Name
	}
	one := happened(person, item, eventActed, detail)
	one.log, one.owner = logOfRules, ""
	api.keep(one)
}
