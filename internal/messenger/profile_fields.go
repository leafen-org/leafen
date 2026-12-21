package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Fields of the workspace's own in its people's profiles, as Slack's:
// administrators say which there are (team.profile.set, the name Slack's own
// admin page calls), everyone fills in theirs (users.profile.set, fields),
// and an app reads them by Slack's names.

const mostProfileFields = 50

// profileFieldTypes are the kinds a field may be: a person's is the people
// section's alone (Slack's "+ 사용자 추가").
var profileFieldTypes = []string{"text", "long_text", "date", "link", "options_list", "user"}

func profileFieldObject(one store.ProfileField, ordering int) map[string]any {
	name := one.Standard
	if name == "" {
		name = strings.ReplaceAll(strings.ToLower(one.Label), " ", "_")
	}
	object := map[string]any{"id": one.ID, "ordering": ordering, "label": one.Label, "field_name": name, "hint": one.Hint, "type": one.Type,
		"possible_values": nil, "options": map[string]any{"is_hidden": one.Hidden, "is_scim": one.Source == "scim", "is_protected": one.Source != "user"},
		"is_hidden": one.Hidden, "section_id": sectionIDs[one.Section],
		// The messenger's own: who fills it, the directory's attribute, whether
		// search finds people by it, and which standard field it is.
		"source": one.Source, "scim_attribute": one.Attribute, "is_searchable": one.Searchable, "standard": one.Standard}
	if one.Type == "options_list" {
		object["possible_values"] = append([]string{}, one.Options...)
	}
	return object
}

// The sections a profile shows, as Slack's profile configuration has them,
// in their order: its header, how to reach someone, the people they work
// with, where they belong in the company, what they say of themselves, and
// the rest. The first two always show; the others as the workspace's
// administrators say (settings' profile_hidden).
var profileSectionNames = []string{"header", "contact", "people", "org", "about", "other"}

var sectionIDs = map[string]string{"header": "XsHEADER", "contact": "XsCONTACT", "people": "XsPEOPLE", "org": "XsORG", "about": "XsABOUTME", "other": "XsOTHER"}

var sectionWords = map[string][2]string{
	"header": {"Header", "헤더"}, "contact": {"Contact information", "연락처 정보"}, "people": {"People", "사람"},
	"org": {"Affiliation", "소속"}, "about": {"About me", "내 소개"}, "other": {"Other fields", "기타 필드"},
}

// sectionNamed is a section by its ID or its name, the about section for
// none given (as fields were before they had sections); "" for no section.
func sectionNamed(given string) string {
	if given == "" {
		return "about"
	}
	for name, id := range sectionIDs {
		if given == id || given == name {
			return name
		}
	}
	return ""
}

func profileSections(team string, korean bool, hidden []string) []map[string]any {
	sections := []map[string]any{}
	for order, name := range profileSectionNames {
		label := sectionWords[name][0]
		if korean {
			label = sectionWords[name][1]
		}
		sections = append(sections, map[string]any{"id": sectionIDs[name], "team_id": team, "section_type": name, "label": label, "order": order + 1,
			"is_hidden": slices.Contains(hidden, name)})
	}
	return sections
}

// teamProfile says which fields of their own a workspace's profiles have.
func (w *web) teamProfile(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	fields, err := me.data.ProfileFields(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	objects := []map[string]any{}
	for at, one := range fields {
		if one.Hidden && arg(call, "visibility") == "visible" || !one.Hidden && arg(call, "visibility") == "hidden" {
			continue
		}
		objects = append(objects, profileFieldObject(one, at))
	}
	korean := strings.HasPrefix(w.service.workspaceLocale(ctx, me.data, me.workspace), "ko")
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"profile": map[string]any{"fields": objects, "sections": profileSections(me.workspace.ID, korean, set.ProfileHidden)}}, nil
}

// teamProfileSet changes the fields as changeProfileFields says, reading
// them within the write that changes them.
func (w *web) teamProfileSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := w.fieldsAddedBy(ctx, me); err != nil {
		return nil, err
	}
	var change profileFieldsChange
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		have, err := writer.ProfileFields(me.workspace.Org)
		if err != nil {
			return err
		}
		if change, err = changeProfileFields(call, have); err != nil {
			return err
		}
		if err := writer.SetProfileFields(me.workspace.Org, change.fields, w.now()); err != nil {
			return err
		}
		details := map[string]any{"count": len(change.fields)}
		if len(change.deleted) > 0 {
			details["deleted"] = profileFieldLabels(change.deleted)
		}
		return w.audit(writer, me, "profile_fields_changed", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}}, details)
	}); err != nil {
		return nil, err
	}
	w.sendToWholeOrg(ctx, me, realtime.Event{"type": "team_profile_change", "profile": map[string]any{"fields": []any{}}})
	answer, err := w.teamProfile(ctx, call)
	if err == nil && call.Args["seen"] != nil {
		// Whether what it read had changed, someone else's change kept.
		answer["changed_by_others"] = change.others
	}
	return answer, err
}

// profileFieldLabels are the names of fields, as their administrators
// gave them or as the screens name the standard ones.
func profileFieldLabels(fields []store.ProfileField) []string {
	labels := []string{}
	for _, one := range fields {
		label := one.Label
		if label == "" {
			label = one.Standard
		}
		labels = append(labels, label)
	}
	return labels
}

// profileValues reads what a call writes in the workspace's own fields.
func (w *web) profileValues(ctx context.Context, me caller, given any) (map[string]store.ProfileValue, error) {
	raw, _ := json.Marshal(given)
	asked := map[string]store.ProfileValue{}
	if json.Unmarshal(raw, &asked) != nil {
		return nil, slackapi.Refuse("invalid_profile")
	}
	fields, err := me.data.ProfileFields(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	// One's own words go in the fields people fill in; the API's, by an app
	// or an administrator; the directory's, by the directory alone.
	writesAPI := me.app != "" || me.bot != "" || w.isAdminCaller(ctx, me)
	for id, one := range asked {
		at := slices.IndexFunc(fields, func(field store.ProfileField) bool { return field.ID == id })
		if at < 0 || fields[at].Source == "scim" || fields[at].Source == "api" && !writesAPI {
			return nil, slackapi.Refuse("invalid_profile")
		}
		one.Value, one.Alt = strings.TrimSpace(one.Value), strings.TrimSpace(one.Alt)
		asked[id] = one
		if one.Value == "" {
			continue
		}
		most := 255
		if fields[at].Type == "long_text" {
			most = 2000
		}
		fits := utf8.RuneCountInString(one.Value) <= most && utf8.RuneCountInString(one.Alt) <= 255
		switch fields[at].Type {
		case "date":
			_, err := time.Parse("2006-01-02", one.Value)
			fits = fits && err == nil
		case "link":
			fits = fits && richtext.Opens(one.Value)
		case "options_list":
			fits = fits && slices.Contains(fields[at].Options, one.Value)
		}
		if !fits {
			return nil, slackapi.Refuse("invalid_profile")
		}
	}
	return asked, nil
}

// profileHideable says a profile's parts turned off are each one that may
// be, once.
func profileHideable(parts []string) bool {
	may := []string{"people", "org", "about", "other", "name_recording", "name_pronunciation", "email", "start_date"}
	seen := map[string]bool{}
	for _, one := range parts {
		if !slices.Contains(may, one) || seen[one] {
			return false
		}
		seen[one] = true
	}
	return true
}
