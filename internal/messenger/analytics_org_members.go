package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/store"
)

// What the organization's members' table says of each beside their use
// (analytics_org.go): the days they talked with other organizations, and
// what their profile says, as it is seen in the workspaces they are in.

// daysOutside is, for each person, on how many of the days they read or wrote
// in a conversation shared with another organization, of those that count.
func (w *web) daysOutside(ctx context.Context, me caller, from, to int64, counts func(conversation int64) bool) (map[int64]int, error) {
	used, err := me.data.OutsideUse(ctx, me.workspace.Org, from, to)
	if err != nil {
		return nil, err
	}
	seen, days := map[[2]int64]bool{}, map[int64]int{}
	for _, one := range used {
		if at := [2]int64{one.User, one.Day}; !seen[at] && counts(one.Conversation) {
			seen[at] = true
			days[one.User]++
		}
	}
	return days, nil
}

// profileOnLine writes what a person's profile says on their line, as it is
// seen in the workspaces they are in.
type profileOnLine func(row map[string]any, person *store.OrgPerson, in []string)

// profilesShown reads what people's profiles say in the organization's own
// fields: a column for each field that is on, and into, which writes a person's
// on their line — only what a profile of theirs shows in one of the workspaces
// they are in (in): a field turned off, or of a section every one of those has
// turned off, is on no line. A field naming someone says their name.
func (w *web) profilesShown(ctx context.Context, me caller, people map[int64]*store.OrgPerson, workspaces []store.Workspace) (columns []map[string]any, into profileOnLine, err error) {
	all, err := me.data.ProfileFields(ctx, me.workspace.Org)
	if err != nil {
		return nil, nil, err
	}
	hidden := map[string][]string{}
	for _, one := range workspaces {
		set, err := settingsOf(ctx, me.data, one.ID)
		if err != nil {
			return nil, nil, err
		}
		hidden[one.ID] = set.ProfileHidden
	}
	fields, filled := []store.ProfileField{}, false
	for _, one := range all {
		if one.Hidden || !slices.ContainsFunc(workspaces, func(place store.Workspace) bool { return !slices.Contains(hidden[place.ID], one.Section) }) {
			continue
		}
		fields, filled = append(fields, one), filled || one.Source == "scim"
		columns = append(columns, map[string]any{"id": "field:" + one.ID, "label": one.Label, "standard": one.Standard, "type": one.Type})
	}
	values, err := me.data.ShownValues(ctx, me.workspace.Org)
	if err != nil {
		return nil, nil, err
	}
	names, asked := map[string]string{}, []string{}
	for _, one := range people {
		names[one.ID] = store.Person{RealName: one.RealName, DisplayName: one.DisplayName}.Name()
		if one.AccountID != "" {
			asked = append(asked, one.AccountID)
		}
	}
	// What the company's directory says of them, asked for all at once.
	sent := map[string]map[string]string{}
	if filled && w.checks.Accounts != nil {
		for some := range slices.Chunk(asked, account.MostAccounts) {
			accounts, err := w.checks.Accounts(ctx, account.AccountsWanted{IDs: some, Most: len(some)})
			if err != nil {
				return nil, nil, err
			}
			for _, one := range accounts {
				sent[one.UserID] = directorySays(one.Place)
			}
		}
	}
	return columns, func(row map[string]any, person *store.OrgPerson, in []string) {
		for _, one := range fields {
			if !slices.ContainsFunc(in, func(place string) bool { return !slices.Contains(hidden[place], one.Section) }) {
				continue
			}
			said := values[person.PK][one.ID].Value
			if one.Source == "scim" {
				if from := sent[person.AccountID][one.Attribute]; from != "" {
					said = from
				}
			}
			if one.Type == "user" {
				said = names[said]
			}
			if said != "" {
				row["field:"+one.ID] = said
			}
		}
	}, nil
}
