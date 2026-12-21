package messenger

import (
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What team.profile.set changes of a workspace's own profile fields. The
// list it is given is all the fields there are — one left out is deleted,
// with what everyone wrote in it. A caller that also says which fields it
// read (seen, as team.profile.get answered them; the admin page always
// does) changes only what it changed of those: a field added since it read
// them stays, one it left as it read keeps what someone else changed in it
// since, and one someone else deleted stays deleted. A late write then
// never undoes another administrator's, nor deletes what its writer never
// saw.

// askedProfileField is a field as a call names it.
type askedProfileField struct {
	ID, Label, Hint, Type string
	Options               []string `json:"possible_values"`
	Hidden                bool     `json:"is_hidden"`
	Section               string   `json:"section_id"`
	Source                string   `json:"source"`
	Searchable            bool     `json:"is_searchable"`
}

// field is it as the file keeps it: its words trimmed, each choice once.
func (one askedProfileField) field() store.ProfileField {
	field := store.ProfileField{ID: one.ID, Label: strings.TrimSpace(one.Label), Hint: strings.TrimSpace(one.Hint), Type: one.Type, Hidden: one.Hidden,
		Section: sectionNamed(one.Section), Source: one.Source, Searchable: one.Searchable}
	had := map[string]bool{}
	for _, option := range one.Options {
		if option = strings.TrimSpace(option); option != "" && !had[option] {
			had[option] = true
			field.Options = append(field.Options, option)
		}
	}
	return field
}

// profileFieldsChange is what a call makes of the fields: all there will
// be, in their order; those it deletes; and whether someone else changed
// them after the caller read them.
type profileFieldsChange struct {
	fields, deleted []store.ProfileField
	others          bool
}

// changeProfileFields reads a call's fields against those there are.
func changeProfileFields(call *slackapi.Call, have []store.ProfileField) (profileFieldsChange, error) {
	var asked, read []askedProfileField
	if given, err := structured(call, "fields", &asked); err != nil || !given || len(asked) > mostProfileFields {
		return profileFieldsChange{}, slackapi.Refuse("invalid_fields")
	}
	seenGiven, err := structured(call, "seen", &read)
	if err != nil {
		return profileFieldsChange{}, err
	}
	seen := map[string]store.ProfileField{}
	for _, one := range read {
		if one.ID != "" {
			seen[one.ID] = one.field()
		}
	}
	change, listed := profileFieldsChange{}, map[string]bool{}
	for _, one := range asked {
		field := one.field()
		at := slices.IndexFunc(have, func(old store.ProfileField) bool { return old.ID == one.ID })
		before, saw := seen[one.ID]
		switch {
		case one.ID == "":
			if field.ID, err = ids.Named("Xf", 11); err != nil {
				return profileFieldsChange{}, err
			}
		case at < 0 && seenGiven && saw:
			// Deleted by someone else since the caller read it: it stays so.
			change.others = true
			continue
		case at < 0:
			return profileFieldsChange{}, slackapi.Refuse("invalid_fields")
		default:
			now := have[at]
			if seenGiven && saw {
				change.others = change.others || !sameProfileField(now, before)
				field = changedOf(now, before, field)
			}
			// What kind a field is, who fills it and, for a standard one,
			// where it shows stay as people filled it in.
			field.Type, field.Source, field.Standard = now.Type, now.Source, now.Standard
			if field.Standard != "" {
				field.Section = now.Section
			}
		}
		if field.Source == "" {
			field.Source = "user"
		}
		if !fieldMayBe(field) {
			return profileFieldsChange{}, slackapi.Refuse("invalid_fields")
		}
		listed[field.ID] = true
		change.fields = append(change.fields, field)
	}
	for _, now := range have {
		if _, saw := seen[now.ID]; listed[now.ID] || seenGiven && !saw {
			if !listed[now.ID] {
				// Added after the caller read the fields: it stays as it is.
				change.others = true
				change.fields = append(change.fields, now)
			}
			continue
		}
		// The standard ones stay, as every organization starts with them.
		if now.Standard == "" {
			change.deleted = append(change.deleted, now)
		}
	}
	if len(change.fields) > mostProfileFields {
		return profileFieldsChange{}, slackapi.Refuse("invalid_fields")
	}
	return change, nil
}

// fieldMayBe says a field is one there may be: a standard field may go by
// the name the screens give it (""); a person's is the people section's,
// and that section's are people.
func fieldMayBe(field store.ProfileField) bool {
	return (field.Label != "" || field.Standard != "") && utf8.RuneCountInString(field.Label) <= 50 && utf8.RuneCountInString(field.Hint) <= 150 &&
		slices.Contains(profileFieldTypes, field.Type) && field.Section != "" && (field.Type == "user") == (field.Section == "people") &&
		(field.Standard != "" || field.Source == "user" || field.Source == "api") &&
		(field.Type != "options_list" || len(field.Options) > 0 && len(field.Options) <= 250)
}

// changedOf is a field as it is now with what the caller changed of it as
// it read it.
func changedOf(now, before, asked store.ProfileField) store.ProfileField {
	field := now
	if asked.Label != before.Label {
		field.Label = asked.Label
	}
	if asked.Hint != before.Hint {
		field.Hint = asked.Hint
	}
	if !slices.Equal(asked.Options, before.Options) {
		field.Options = asked.Options
	}
	if asked.Hidden != before.Hidden {
		field.Hidden = asked.Hidden
	}
	if asked.Section != before.Section {
		field.Section = asked.Section
	}
	if asked.Searchable != before.Searchable {
		field.Searchable = asked.Searchable
	}
	return field
}

// sameProfileField says a field is still as it was read.
func sameProfileField(now, before store.ProfileField) bool {
	return now.Label == before.Label && now.Hint == before.Hint && slices.Equal(now.Options, before.Options) && now.Hidden == before.Hidden &&
		now.Section == before.Section && now.Searchable == before.Searchable
}

// profileFields says which fields go as an agent changes them, with all
// anyone wrote in them: that is past undoing.
func (asked *question) profileFields() error {
	if err := asked.administers(); err != nil {
		return err
	}
	have, err := asked.me.data.ProfileFields(asked.ctx, asked.me.workspace.Org)
	if err != nil {
		return err
	}
	// What can't be is refused by the method itself.
	if change, err := changeProfileFields(asked.call, have); err == nil && len(change.deleted) > 0 {
		asked.final = true
		asked.add("이 칸과 모두가 그 칸에 적은 내용이 지워집니다: %s", "These fields go, with what everyone wrote in them: %s", short(strings.Join(profileFieldLabels(change.deleted), ", "), 200))
	}
	return nil
}
