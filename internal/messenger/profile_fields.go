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

// Fields of the workspace's own in its people's profiles: administrators say
// which there are (team.profile.set, the messenger's own), everyone fills in
// theirs (users.profile.set, fields), and an app reads them by the Web API's
// names.

const mostProfileFields = 50

// profileFieldTypes are the kinds a field may be: a person's is the people
// section's alone.
var profileFieldTypes = []string{"text", "long_text", "date", "link", "options_list", "user"}

func profileFieldObject(one store.ProfileField, ordering int) teamProfileFieldWire {
	name := one.Standard
	if name == "" {
		name = strings.ReplaceAll(strings.ToLower(one.Label), " ", "_")
	}
	object := teamProfileFieldWire{ID: one.ID, Ordering: ordering, Label: one.Label, FieldName: name, Hint: one.Hint, Type: one.Type,
		Options:  profileFieldOptionsWire{IsHidden: one.Hidden, IsScim: one.Source == "scim", IsProtected: one.Source != "user"},
		IsHidden: one.Hidden, SectionID: sectionIDs[one.Section],
		// The messenger's own: who fills it, the directory's attribute, whether
		// search finds people by it, and which standard field it is.
		Source: one.Source, ScimAttribute: one.Attribute, IsSearchable: one.Searchable, Standard: one.Standard}
	if one.Type == "options_list" {
		object.PossibleValues = append([]string{}, one.Options...)
	}
	return object
}

// The sections a profile shows, in their order: its header, how to reach
// someone, the people they work with, where they belong in the company, what
// they say of themselves, and the rest. The first two always show; the others
// as the workspace's administrators say (settings' profile_hidden).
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

func profileSections(team string, korean bool, hidden []string) []teamProfileSectionWire {
	sections := []teamProfileSectionWire{}
	for order, name := range profileSectionNames {
		label := sectionWords[name][0]
		if korean {
			label = sectionWords[name][1]
		}
		sections = append(sections, teamProfileSectionWire{ID: sectionIDs[name], TeamID: team, SectionType: name, Label: label, Order: order + 1,
			IsHidden: slices.Contains(hidden, name)})
	}
	return sections
}

// teamProfile says which fields of their own a workspace's profiles have.
func (w *web) teamProfile(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	profile, err := w.teamProfileOf(ctx, me, arg(call, "visibility"))
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(teamProfileAnswer{Profile: profile}), nil
}

// teamProfileOf are the fields a workspace's profiles have — those shown
// alone, or those hidden alone, as visibility says — and their sections.
func (w *web) teamProfileOf(ctx context.Context, me caller, visibility string) (teamProfileWire, error) {
	fields, err := me.data.ProfileFields(ctx, me.workspace.Org)
	if err != nil {
		return teamProfileWire{}, err
	}
	objects := []teamProfileFieldWire{}
	for at, one := range fields {
		if one.Hidden && visibility == "visible" || !one.Hidden && visibility == "hidden" {
			continue
		}
		objects = append(objects, profileFieldObject(one, at))
	}
	korean := strings.HasPrefix(w.service.workspaceLocale(ctx, me.data, me.workspace), "ko")
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return teamProfileWire{}, err
	}
	return teamProfileWire{Fields: objects, Sections: profileSections(me.workspace.ID, korean, set.ProfileHidden)}, nil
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
	w.sendToWholeOrg(ctx, me, realtime.Event(slackapi.Fields(teamProfileChangeEventWire{Type: teamProfileChangeEvent,
		Profile: teamProfileChangeWire{Fields: []teamProfileFieldWire{}}})))
	profile, err := w.teamProfileOf(ctx, me, arg(call, "visibility"))
	if err != nil {
		return nil, err
	}
	answer := teamProfileSetAnswer{Profile: profile}
	if call.Args["seen"] != nil {
		// Whether what it read had changed, someone else's change kept.
		answer.ChangedByOthers = &change.others
	}
	return slackapi.Answer(answer), nil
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
