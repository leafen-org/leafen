package v1

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
)

// The admin console's settings on each organizational unit, inherited down
// the units, and on the company's groups, as Google's policies (Cloud
// Identity's) shape them; the mail domains the organization allowlists; and
// its custom directories.

// A policy's name is its target and its setting's type: a unit's ID, or
// "group." and a group's, then "~" and the type.
const groupTarget = "group."

func policyName(target, settingType string) string { return "policies/" + target + "~" + settingType }

func policyResource(unit, settingType string, value directory.Values, order int) map[string]any {
	return map[string]any{"name": policyName(unit, settingType), "customer": "customers/my_customer", "type": "ADMIN",
		"policyQuery": map[string]any{"orgUnit": "orgUnits/" + unit, "query": "", "sortOrder": order},
		"setting":     map[string]any{"type": "settings/" + settingType, "value": value}}
}

// groupPolicy is a setting on a group as a policy: on the top unit, which
// every group's people are under, narrowed to the group.
func groupPolicy(top, group, settingType string, value directory.Values, order int) map[string]any {
	return map[string]any{"name": policyName(groupTarget+group, settingType), "customer": "customers/my_customer", "type": "ADMIN",
		"policyQuery": map[string]any{"orgUnit": "orgUnits/" + top, "group": "groups/" + group, "sortOrder": order,
			"query": "entity.groups.exists(group, group.group_id == groupId('" + group + "'))"},
		"setting": map[string]any{"type": "settings/" + settingType, "value": value}}
}

// listPolicies answers the settings set on the organization's units and
// groups; a unit that sets none goes by the one above it, the top one by the
// services' defaults, which the answer carries too. Of the policies of one
// setting that reach a person, the one with the highest sortOrder is theirs,
// as Google's are read: a unit's is above its parent's, a group's above every
// unit's, and the group an administrator put first above the others.
func (api *API) listPolicies(response http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	set, err := api.directory.Settings(ctx)
	var onGroups []directory.SetOnGroup
	if err == nil {
		onGroups, err = api.directory.GroupSettings(ctx)
	}
	var groups []account.CompanyGroup
	if err == nil {
		groups, err = api.groups(ctx)
	}
	var units directory.Units
	if err == nil {
		units, err = api.directory.Units(ctx)
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	// Every unit after those above it.
	order := map[string]int{}
	for at, unit := range units.All() {
		order[unit.ID] = at
	}
	policies := []map[string]any{}
	for _, setting := range set {
		policies = append(policies, policyResource(setting.Unit, setting.Type, setting.Value, order[setting.Unit]))
	}
	after := map[string]int{}
	for _, setting := range onGroups {
		after[setting.Type]++
	}
	for _, setting := range onGroups {
		place := len(order) + after[setting.Type]
		after[setting.Type]--
		if isGroup(groups, setting.Group) {
			policies = append(policies, groupPolicy(units.Top().ID, setting.Group, setting.Type, setting.Value, place))
		}
	}
	defaults := map[string]any{}
	for settingType, value := range api.directory.Defaults() {
		defaults["settings/"+settingType] = value
	}
	writeJSON(response, http.StatusOK, map[string]any{"policies": policies, "defaults": defaults})
}

func isGroup(groups []account.CompanyGroup, id string) bool {
	return slices.ContainsFunc(groups, func(group account.CompanyGroup) bool { return group.ID == id })
}

// setPolicy sets a setting on a unit, or on a group where policyQuery names
// one: its whole value, the fields given over what the unit goes by or the
// group holds.
func (api *API) setPolicy(response http.ResponseWriter, request *http.Request) {
	var wanted struct {
		PolicyQuery struct {
			OrgUnit string `json:"orgUnit"`
			Group   string `json:"group"`
		} `json:"policyQuery"`
		Setting struct {
			Type  string           `json:"type"`
			Value directory.Values `json:"value"`
		} `json:"setting"`
	}
	if !readJSON(response, request, &wanted) {
		return
	}
	ctx, settingType := request.Context(), strings.TrimPrefix(wanted.Setting.Type, "settings/")
	if wanted.PolicyQuery.Group != "" {
		group := strings.TrimPrefix(wanted.PolicyQuery.Group, "groups/")
		groups, err := api.groups(ctx)
		if err != nil {
			writeBackendError(response)
			return
		}
		if !isGroup(groups, group) {
			writeInvalid(response, "Not one of the server's company groups: "+group)
			return
		}
		value, err := api.directory.SetForGroup(ctx, group, settingType, wanted.Setting.Value)
		if err != nil {
			writeRefusal(response, err)
			return
		}
		units, err := api.directory.Units(ctx)
		if err != nil {
			writeBackendError(response)
			return
		}
		writeJSON(response, http.StatusOK, groupPolicy(units.Top().ID, group, settingType, value, 0))
		return
	}
	unit := strings.TrimPrefix(wanted.PolicyQuery.OrgUnit, "orgUnits/")
	value, err := api.directory.Set(ctx, unit, settingType, wanted.Setting.Value)
	if errors.Is(err, directory.ErrNoUnit) {
		writeInvalid(response, "Invalid orgUnit: "+wanted.PolicyQuery.OrgUnit)
		return
	}
	if err != nil {
		writeRefusal(response, err)
		return
	}
	writeJSON(response, http.StatusOK, policyResource(unit, settingType, value, 0))
}

// deletePolicy takes a setting off a unit, which goes by the unit above it
// again, or off a group, whose people go by their other groups and units.
func (api *API) deletePolicy(response http.ResponseWriter, request *http.Request) {
	target, settingType, named := strings.Cut(strings.TrimPrefix(request.PathValue("name"), "policies/"), "~")
	err := directory.ErrNotSet
	if group, onGroup := strings.CutPrefix(target, groupTarget); named && onGroup {
		err = api.directory.ClearForGroup(request.Context(), group, settingType)
	} else if named {
		err = api.directory.Clear(request.Context(), target, settingType)
	}
	if errors.Is(err, directory.ErrNotSet) {
		writeError(response, http.StatusNotFound, "notFound", "Policy not found")
		return
	}
	if err != nil {
		writeRefusal(response, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

// putPriorities puts the groups a setting is set on in an order, the first
// the one that wins: Leafen's beside Google's, whose API only reads it.
func (api *API) putPriorities(response http.ResponseWriter, request *http.Request) {
	var wanted struct {
		Type   string   `json:"type"`
		Groups []string `json:"groups"`
	}
	if !readJSON(response, request, &wanted) {
		return
	}
	groups, err := api.groups(request.Context())
	if err != nil {
		writeBackendError(response)
		return
	}
	settingType := strings.TrimPrefix(wanted.Type, "settings/")
	if err := api.directory.PlaceGroups(request.Context(), settingType, wanted.Groups, func(group string) bool { return isGroup(groups, group) }); err != nil {
		writeRefusal(response, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"type": "settings/" + settingType, "groups": append([]string{}, wanted.Groups...)})
}

// getEffective answers what a person (userKey) goes by for every setting,
// each with the policy that holds for them, "" for a service's default:
// Leafen's beside Google's, whose API leaves that to whoever reads the
// policies.
func (api *API) getEffective(response http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	person, err := api.person(ctx, request.URL.Query().Get("userKey"))
	if err != nil {
		writePersonRefusal(response, err)
		return
	}
	settings := []map[string]any{}
	types := []string{}
	for settingType := range api.directory.Defaults() {
		types = append(types, settingType)
	}
	slices.Sort(types)
	for _, settingType := range types {
		value, source, err := api.directory.SettingSource(ctx, person.UserID, settingType)
		if err != nil {
			writeBackendError(response)
			return
		}
		row := map[string]any{"type": "settings/" + settingType, "value": value}
		switch {
		case source.Group != "":
			row["policy"], row["group"] = policyName(groupTarget+source.Group, settingType), "groups/"+source.Group
		case source.Unit != "":
			row["policy"], row["orgUnit"] = policyName(source.Unit, settingType), "orgUnits/"+source.Unit
		}
		settings = append(settings, row)
	}
	writeJSON(response, http.StatusOK, map[string]any{"userId": person.UserID, "settings": settings})
}

func (api *API) getDomains(response http.ResponseWriter, request *http.Request) {
	domains, err := api.directory.Domains(request.Context())
	if err != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"domains": append([]string{}, domains...)})
}

func (api *API) putDomains(response http.ResponseWriter, request *http.Request) {
	var wanted struct {
		Domains []string `json:"domains"`
	}
	if !readJSON(response, request, &wanted) {
		return
	}
	domains, err := api.directory.SetDomains(request.Context(), wanted.Domains)
	if err != nil {
		writeRefusal(response, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"domains": append([]string{}, domains...)})
}

// Custom directories are Leafen's beside Google's, whose API has none: an
// ID, a name and the groups whose people are found by it.

func customResource(custom directory.CustomDirectory) map[string]any {
	return map[string]any{"id": custom.ID, "name": custom.Name, "groupIds": append([]string{}, custom.Groups...)}
}

func (api *API) listCustom(response http.ResponseWriter, request *http.Request) {
	all, err := api.directory.CustomDirectories(request.Context())
	if err != nil {
		writeBackendError(response)
		return
	}
	listed := []map[string]any{}
	for _, custom := range all {
		listed = append(listed, customResource(custom))
	}
	writeJSON(response, http.StatusOK, map[string]any{"customDirectories": listed})
}

// putCustom makes a custom directory, or writes the whole of one.
func (api *API) putCustom(response http.ResponseWriter, request *http.Request) {
	var wanted struct {
		Name     string   `json:"name"`
		GroupIDs []string `json:"groupIds"`
	}
	if !readJSON(response, request, &wanted) {
		return
	}
	groups, err := api.groups(request.Context())
	if err != nil {
		writeBackendError(response)
		return
	}
	for _, id := range wanted.GroupIDs {
		if !slices.ContainsFunc(groups, func(group account.CompanyGroup) bool { return group.ID == id }) {
			writeInvalid(response, "Not one of the server's company groups: "+id)
			return
		}
	}
	kept, err := api.directory.PutCustomDirectory(request.Context(), directory.CustomDirectory{ID: request.PathValue("id"), Name: wanted.Name, Groups: wanted.GroupIDs})
	if err != nil {
		writeRefusal(response, err)
		return
	}
	writeJSON(response, http.StatusOK, customResource(kept))
}

func (api *API) deleteCustom(response http.ResponseWriter, request *http.Request) {
	if err := api.directory.RemoveCustomDirectory(request.Context(), request.PathValue("id")); err != nil {
		writeRefusal(response, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}
