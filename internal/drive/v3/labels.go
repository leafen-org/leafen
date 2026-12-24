package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// The organization's labels, as Google's Drive Labels API (v2) has them: an
// administrator makes a label with up to ten fields, publishes it, and
// changes it as a draft until it is published again; people see it on files
// and put it on them as its permissions let them. Everyone reads the
// published labels they may; the administrator, asking with useAdminAccess,
// every label and its draft.

// LabelsRoot is where the Labels API's own paths begin.
const LabelsRoot = "/drive/labels/v2/"

// The Labels API's limits.
const (
	labelsMost  = 150 // labels of an organization
	fieldsMost  = 10  // fields of a label
	choicesMost = 200 // options of a field
	pickedMost  = 10  // options or people picked in one field
	labelText   = 100 // characters of a text field's value
)

// labelBody is what a label says, a revision of it.
type labelBody struct {
	Title       string       `json:"title"`
	Description string       `json:"description,omitempty"`
	LearnMore   string       `json:"learnMoreUri,omitempty"`
	Fields      []labelField `json:"fields"`
}

type labelField struct {
	ID       string        `json:"id"`
	Name     string        `json:"displayName"`
	Required bool          `json:"required,omitempty"`
	Kind     string        `json:"kind"` // text, integer, date, selection or user
	Date     string        `json:"dateFormatType,omitempty"`
	Most     int           `json:"maxEntries,omitempty"` // how many values it takes; 0 is one
	Choices  []labelChoice `json:"choices,omitempty"`
	State    string        `json:"state"` // UNPUBLISHED_DRAFT, PUBLISHED or DISABLED
	labelPolicy
}

type labelChoice struct {
	ID          string `json:"id"`
	Name        string `json:"displayName"`
	Description string `json:"description,omitempty"`
	Badge       *badge `json:"badge,omitempty"`
	State       string `json:"state"`
	labelPolicy
}

// labelPolicy is what still shows of something disabled.
type labelPolicy struct {
	HideInSearch bool `json:"hideInSearch,omitempty"`
	ShowInApply  bool `json:"showInApply,omitempty"`
}

// badge is an option shown as a coloured badge beside the file's name.
type badge struct {
	Red      float64 `json:"red"`
	Green    float64 `json:"green"`
	Blue     float64 `json:"blue"`
	Priority int64   `json:"priority,omitempty"`
}

func (body *labelBody) field(id string) *labelField {
	for at := range body.Fields {
		if body.Fields[at].ID == id {
			return &body.Fields[at]
		}
	}
	return nil
}

func (field *labelField) choice(id string) *labelChoice {
	for at := range field.Choices {
		if field.Choices[at].ID == id {
			return &field.Choices[at]
		}
	}
	return nil
}

// label is a label as it is kept, with the revision asked for.
type label struct {
	ID, State, Draft, CopyMode       string
	Published                        sql.NullString
	Hide, Show, InDrive              bool
	Rank                             int
	Creator, Created                 string
	Publisher, PublishTime           sql.NullString
	Disabler, DisableTime            sql.NullString
	Revision, RevisionBy, RevisionAt string
	body                             labelBody
	role                             string // the person's: READER, APPLIER or EDITOR, "" for none
	locked                           bool   // put on new files by default, so not changed (byDefault)
}

const labelSelect = `SELECT l.id, l.state, l.draft_revision, l.copy_mode, l.published_revision, l.hide_in_search, l.show_in_apply, l.in_drive, l.rank,
	l.creator_id, l.created_time, l.publisher_id, l.publish_time, l.disabler_id, l.disable_time,
	r.id, r.creator_id, r.created_time, r.body,
	COALESCE((SELECT p.role FROM label_permissions p WHERE p.label_id = l.id AND (p.type = 'user' AND p.principal = ?1
		OR p.type <> 'user' AND p.principal IN (SELECT value FROM json_each(?2)))
		ORDER BY CASE p.role WHEN 'READER' THEN 1 ELSE 0 END LIMIT 1), '')
	FROM labels l JOIN label_revisions r ON r.id = `

func scanLabel(row interface{ Scan(...any) error }) (*label, error) {
	one := &label{}
	var text string
	if err := row.Scan(&one.ID, &one.State, &one.Draft, &one.CopyMode, &one.Published, &one.Hide, &one.Show, &one.InDrive, &one.Rank, &one.Creator, &one.Created,
		&one.Publisher, &one.PublishTime, &one.Disabler, &one.DisableTime, &one.Revision, &one.RevisionBy, &one.RevisionAt, &text, &one.role); err != nil {
		return nil, err
	}
	return one, json.Unmarshal([]byte(text), &one.body)
}

// labelRoutes are the Labels API's, whose custom methods come after a colon
// (labels/{id}:publish).
func (api *API) labelRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle(labelsListHTTPMethod+" "+labelsListPath, api.listLabels)
	handle(labelsCreateHTTPMethod+" "+labelsCreatePath, api.admin(api.createLabel))
	handle(labelsGetHTTPMethod+" "+labelsGetPath, api.getLabel)
	handle(labelsDeleteHTTPMethod+" "+labelsDeletePath, api.admin(api.deleteLabel))
	// A custom method's segment is matched whole: …/{label}:delta is …/{label}.
	handle(labelsDeltaHTTPMethod+" "+strings.TrimSuffix(labelsDeltaPath, ":delta"), api.admin(api.changeLabel))
	handle(labelsPermissionsListHTTPMethod+" "+labelsPermissionsListPath, api.admin(api.labelPermissions))
	handle(labelsPermissionsCreateHTTPMethod+" "+labelsPermissionsCreatePath, api.admin(api.setLabelPermission))
	handle(labelsPermissionsDeleteHTTPMethod+" "+labelsPermissionsDeletePath, api.admin(api.dropLabelPermission))
	handle(filesListLabelsHTTPMethod+" "+filesListLabelsPath, api.fileLabels)
	handle(filesModifyLabelsHTTPMethod+" "+filesModifyLabelsPath, api.modifyLabels)
}

// everyoneLabelled is what a label's permission for the whole organization
// names.
const everyoneLabelled = "default"

// labelWho is a person as labels' permissions name them: their ID, and what
// they are in as JSON — the organization, which a guest is not, so labels
// its people see are none of theirs, and its groups, which the server isn't
// asked while no label is given to one.
func (api *API) labelWho(ctx context.Context, person member) ([]any, error) {
	outside, err := api.isOutside(ctx, person.UserID)
	if err != nil {
		return nil, err
	}
	in := []string{}
	if !outside {
		in = append(in, everyoneLabelled)
	}
	who := []any{person.UserID, listed(in)}
	if api.checks.InCompanyGroups == nil {
		return who, nil
	}
	var used bool
	if err := api.store.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM label_permissions WHERE type = 'group')`).Scan(&used); err != nil || !used {
		return who, err
	}
	groups, err := api.checks.InCompanyGroups(ctx, person.UserID)
	who[1] = listed(append(in, groups...))
	return who, err
}

// loadLabel is a label at the revision asked: "latest" its draft, "published"
// or "" the published one, or a revision's ID.
func (api *API) loadLabel(ctx context.Context, q querier, person member, name string) (*label, error) {
	id, revision, _ := strings.Cut(name, "@")
	who, err := api.labelWho(ctx, person)
	if err != nil {
		return nil, err
	}
	at := "COALESCE(l.published_revision, l.draft_revision)"
	args := append(who, id)
	switch revision {
	case "", "published":
	case "latest":
		at = "l.draft_revision"
	default:
		at = "?4"
		args = append(args, revision)
	}
	one, err := scanLabel(q.QueryRowContext(ctx, labelSelect+at+` WHERE l.id = ?3`, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	return one, err
}

// asAdministrator says whether the request asks with the administrator's
// access and has it.
func (api *API) asAdministrator(request *http.Request, person member) (bool, error) {
	if request.URL.Query().Get("useAdminAccess") != "true" {
		return false, nil
	}
	if api.checks.Administrator != nil {
		if allowed, err := api.checks.Administrator(request.Context(), person.UserID); err != nil || allowed {
			return allowed, err
		}
	}
	return false, forbidden("forbidden", "The user is not an administrator of the domain.")
}

// getLabel answers labels.get.
func (api *API) getLabel(response http.ResponseWriter, request *http.Request, person member) {
	admin, err := api.asAdministrator(request, person)
	if err != nil {
		writeFailure(response, err)
		return
	}
	one, err := api.loadLabel(request.Context(), api.store.DB(), person, request.PathValue("label"))
	if err == nil && !admin && (one.role == "" || !one.InDrive || !one.Published.Valid || one.Revision == one.Draft && one.Draft != one.Published.String) {
		err = errNotFound
	}
	if err == nil {
		err = api.lock(request.Context(), one)
	}
	if !answerLabel(response, err) {
		return
	}
	writeJSON(response, http.StatusOK, written(one.resource(admin, request.URL.Query().Get("view"))))
}

// answerLabel answers for a label that can't be read, and says whether it could.
func answerLabel(response http.ResponseWriter, err error) bool {
	if errors.Is(err, errNotFound) {
		writeError(response, http.StatusNotFound, "notFound", "The label was not found.")
		return false
	}
	if err != nil {
		writeFailure(response, err)
		return false
	}
	return true
}

// listLabels answers labels.list: the published labels the person may apply
// (minimumRole=APPLIER) or see in Drive, by name; with the administrator's
// access, every one in its place, its draft where publishedOnly isn't asked.
func (api *API) listLabels(response http.ResponseWriter, request *http.Request, person member) {
	admin, err := api.asAdministrator(request, person)
	if err != nil {
		writeFailure(response, err)
		return
	}
	ctx, values := request.Context(), request.URL.Query()
	who, err := api.labelWho(ctx, person)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	at, where := "l.published_revision", "l.published_revision IS NOT NULL"
	if admin && values.Get("publishedOnly") != "true" {
		at, where = "l.draft_revision", "1"
	}
	rows, err := api.store.DB().QueryContext(ctx, labelSelect+at+` WHERE `+where, who...)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer rows.Close()
	var all []*label
	for rows.Next() {
		one, err := scanLabel(rows)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		if !admin && (one.role == "" || !one.InDrive || values.Get("minimumRole") == "APPLIER" && one.role == "READER") {
			continue
		}
		all = append(all, one)
	}
	if err := rows.Err(); err != nil {
		writeBackendError(response, err)
		return
	}
	slices.SortFunc(all, func(a, b *label) int {
		if admin && a.Rank != b.Rank {
			return a.Rank - b.Rank
		}
		return strings.Compare(strings.ToLower(a.body.Title), strings.ToLower(b.body.Title))
	})
	if err := api.lock(ctx, all...); err != nil {
		writeBackendError(response, err)
		return
	}
	used, err := api.labelsUsed(ctx, person)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	list := make([]labelWire, 0, len(all))
	for _, one := range all {
		resource := one.resource(admin, values.Get("view"))
		if !admin {
			resource.LeafenAppliedByMeTime = used[one.ID]
		}
		list = append(list, resource)
	}
	writeJSON(response, http.StatusOK, written(listLabelsResponseWire{Labels: list}))
}

// labelsUsed is when the person last put each label on a file themselves, by
// the labels' IDs.
func (api *API) labelsUsed(ctx context.Context, person member) (map[string]string, error) {
	rows, err := api.store.DB().QueryContext(ctx, `SELECT label_id, time FROM label_uses WHERE user_id = ?`, person.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	used := map[string]string{}
	for rows.Next() {
		var id, at string
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		used[id] = at
	}
	return used, rows.Err()
}

// resource is the label as the API answers it: its whole with
// view=LABEL_VIEW_FULL, else its name and state alone.
func (one *label) resource(admin bool, view string) labelWire {
	writes := admin
	resource := labelWire{
		Name: "labels/" + one.ID + "@" + one.Revision, ID: one.ID, RevisionID: one.Revision, LabelType: "ADMIN",
		Properties: labelPropertiesWire{Title: one.body.Title, Description: one.body.Description},
		Lifecycle:  one.lifecycle(),
		DisplayHints: labelDisplayHintsWire{Disabled: one.State == "DISABLED", HiddenInSearch: one.State == "DISABLED" && one.Hide,
			ShownInApply: one.State != "DISABLED" || one.Show, Priority: strconv.Itoa(one.Rank)},
		AppliedCapabilities: labelAppliedCapabilitiesWire{CanRead: one.role != "" || admin, CanApply: one.applies(), CanRemove: one.removes()},
		EnabledAppSettings:  labelEnabledAppSettingsWire{EnabledApps: one.apps()},
		LockStatus:          labelLockStatusWire{Locked: one.locked},
		SchemaCapabilities: labelSchemaCapabilitiesWire{CanUpdate: writes && !one.locked, CanDelete: writes && one.State != "PUBLISHED" && !one.locked,
			CanDisable: writes && one.State == "PUBLISHED" && !one.locked, CanEnable: writes && one.State == "DISABLED"},
		LearnMoreURI: one.body.LearnMore,
	}
	if view != "LABEL_VIEW_FULL" {
		return resource
	}
	person := func(id string) *labelUserInfoWire { return &labelUserInfoWire{Person: "people/" + id} }
	resource.Creator, resource.CreateTime = person(one.Creator), one.Created
	resource.RevisionCreator, resource.RevisionCreateTime = person(one.RevisionBy), one.RevisionAt
	resource.AppliedLabelPolicy = &labelAppliedPolicyWire{CopyMode: one.CopyMode}
	if one.Publisher.Valid {
		resource.Publisher, resource.PublishTime = person(one.Publisher.String), one.PublishTime.String
	}
	if one.State == "DISABLED" {
		resource.Disabler, resource.DisableTime = person(one.Disabler.String), one.DisableTime.String
	}
	resource.Fields = make([]labelFieldWire, 0, len(one.body.Fields))
	for at, field := range one.body.Fields {
		resource.Fields = append(resource.Fields, one.fieldResource(field, at, writes))
	}
	return resource
}

// applies says whether the person may put the label on their files and set
// its fields; removes, whether they may take it off, as they may once it is
// disabled too.
func (one *label) applies() bool {
	return one.removes() && (one.State == "PUBLISHED" || one.Show)
}

func (one *label) removes() bool {
	return one.InDrive && one.role != "" && one.role != "READER" && one.State != "UNPUBLISHED_DRAFT"
}

// apps are the apps the label can be used in, of which Leafen has the one.
func (one *label) apps() []labelEnabledAppWire {
	if !one.InDrive {
		return []labelEnabledAppWire{}
	}
	return []labelEnabledAppWire{{App: "DRIVE"}}
}

func (one *label) lifecycle() labelLifecycleWire {
	changed := one.Published.Valid && one.Draft != one.Published.String
	lifecycle := labelLifecycleWire{State: one.State, HasUnpublishedChanges: &changed}
	if one.State == "DISABLED" {
		lifecycle.DisabledPolicy = &labelDisabledPolicyWire{HideInSearch: one.Hide, ShowInApply: one.Show}
	}
	return lifecycle
}

// lifecycleOf is a field's or an option's state, with what still shows of it.
func lifecycleOf(state string, policy labelPolicy) labelLifecycleWire {
	lifecycle := labelLifecycleWire{State: state}
	if state == "DISABLED" {
		lifecycle.DisabledPolicy = &labelDisabledPolicyWire{HideInSearch: policy.HideInSearch, ShowInApply: policy.ShowInApply}
	}
	return lifecycle
}

func (one *label) fieldResource(field labelField, at int, writes bool) labelFieldWire {
	disabled := field.State == "DISABLED"
	resource := labelFieldWire{
		ID: field.ID, QueryKey: "labels/" + one.ID + "." + field.ID,
		Properties: labelFieldPropertiesWire{DisplayName: field.Name, Required: field.Required},
		Lifecycle:  lifecycleOf(field.State, field.labelPolicy),
		DisplayHints: labelFieldDisplayHintsWire{Required: field.Required, Disabled: disabled, HiddenInSearch: disabled && field.HideInSearch,
			ShownInApply: !disabled || field.ShowInApply},
		AppliedCapabilities: labelFieldAppliedCapabilitiesWire{CanRead: true, CanSearch: !disabled || !field.HideInSearch,
			CanWrite: one.applies() && (!disabled || field.ShowInApply)},
		SchemaCapabilities: labelSchemaCapabilitiesWire{CanUpdate: writes, CanDelete: writes && field.State != "PUBLISHED",
			CanDisable: writes && field.State == "PUBLISHED", CanEnable: writes && disabled},
	}
	var many *labelListOptionsWire
	if field.Most > 0 {
		many = &labelListOptionsWire{MaxEntries: field.Most}
	}
	switch field.Kind {
	case "text":
		resource.TextOptions = &labelTextOptionsWire{MinLength: 0, MaxLength: labelText}
	case "integer":
		resource.IntegerOptions = &labelIntegerOptionsWire{MinValue: strconv.Itoa(-1 << 53), MaxValue: strconv.Itoa(1 << 53)}
	case "date":
		resource.DateOptions = &labelDateOptionsWire{DateFormatType: field.Date}
	case "user":
		resource.UserOptions = &labelUserOptionsWire{ListOptions: many}
	case "selection":
		choices := make([]labelChoiceWire, 0, len(field.Choices))
		for order, choice := range field.Choices {
			choices = append(choices, choice.resource(order, writes))
		}
		resource.SelectionOptions = &labelSelectionOptionsWire{ListOptions: many, Choices: choices}
	}
	return resource
}

func (choice labelChoice) resource(order int, writes bool) labelChoiceWire {
	disabled := choice.State == "DISABLED"
	properties := labelChoicePropertiesWire{DisplayName: choice.Name, Description: choice.Description}
	hints := labelChoiceDisplayHintsWire{Disabled: disabled, HiddenInSearch: disabled && choice.HideInSearch, ShownInApply: !disabled || choice.ShowInApply}
	if choice.Badge != nil {
		color := labelColorWire{Red: choice.Badge.Red, Green: choice.Badge.Green, Blue: choice.Badge.Blue}
		properties.BadgeConfig = &labelBadgeConfigWire{Color: color, PriorityOverride: strconv.FormatInt(choice.Badge.Priority, 10)}
		hints.BadgePriority = strconv.Itoa(order)
		hints.BadgeColors = &labelBadgeColorsWire{BackgroundColor: color, SoloColor: color}
	}
	return labelChoiceWire{
		ID: choice.ID, Properties: properties, Lifecycle: lifecycleOf(choice.State, choice.labelPolicy), DisplayHints: hints,
		AppliedCapabilities: labelChoiceAppliedCapabilitiesWire{CanRead: true, CanSearch: !disabled || !choice.HideInSearch, CanSelect: !disabled || choice.ShowInApply},
		SchemaCapabilities: labelSchemaCapabilitiesWire{CanUpdate: writes, CanDelete: writes && choice.State != "PUBLISHED",
			CanDisable: writes && choice.State == "PUBLISHED", CanEnable: writes && disabled},
	}
}
