package app

import (
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
)

// The audit log is read by the kinds of event its `action` names: one, or
// several separated by commas, only those; a name begun with "-" is left out,
// and with nothing but such names everything else is read. A read the server
// recorded is of two kinds, what someone opened and what came up beside
// others in a list, a search or a preview: `content.read:open` and
// `content.read:list` tell them apart, `content.read` is both.
const (
	organizationAuditKindLeaveOut = "-"
	organizationAuditKindHalf     = ":"
)

// organizationAuditKinds are the names an `action` gives, each once.
func organizationAuditKinds(action string) ([]string, error) {
	kinds := []string{}
	for _, name := range strings.Split(action, ",") {
		if name = strings.TrimSpace(name); name == "" || slices.Contains(kinds, name) {
			continue
		}
		plain := strings.TrimPrefix(name, organizationAuditKindLeaveOut)
		event, half, halved := strings.Cut(plain, organizationAuditKindHalf)
		switch {
		case plain == "" || len([]rune(plain)) > organizationAuditMaxFilterRunes:
			return nil, refuse(errOrganizationAuditInvalid, "action names events of 1–%d characters each, separated by commas, a name begun with \"-\" left out",
				organizationAuditMaxFilterRunes)
		case halved && (event != readLogAction || half != contentReadOpen && half != contentReadList):
			return nil, refuse(errOrganizationAuditInvalid, "action %q: only %s is told apart, as %s:%s and %s:%s", plain,
				readLogAction, readLogAction, contentReadOpen, readLogAction, contentReadList)
		}
		kinds = append(kinds, name)
	}
	if len(kinds) > organizationAuditMaxKinds {
		return nil, refuse(errOrganizationAuditInvalid, "action names at most %d events", organizationAuditMaxKinds)
	}
	return kinds, nil
}

// organizationAuditKindConditions are what an `action` asks of a line.
func organizationAuditKindConditions(action string, params dbx.Params) ([]string, error) {
	kinds, err := organizationAuditKinds(action)
	if err != nil {
		return nil, err
	}
	// A read kept before it said how was one opened.
	const listed = "COALESCE(json_extract([[metadata_json]], '$.how'), '') = '" + contentReadList + "'"
	among := func(names []string) string {
		bound, asked := []string{}, []string{}
		for _, name := range names {
			event, half, _ := strings.Cut(name, organizationAuditKindHalf)
			key := "kind" + strconv.Itoa(len(params))
			params[key] = event
			switch half {
			case contentReadList:
				asked = append(asked, "([[action]] = {:"+key+"} AND "+listed+")")
			case contentReadOpen:
				asked = append(asked, "([[action]] = {:"+key+"} AND NOT "+listed+")")
			default:
				bound = append(bound, "{:"+key+"}")
			}
		}
		if len(bound) > 0 {
			asked = append(asked, "[[action]] IN ("+strings.Join(bound, ", ")+")")
		}
		return "(" + strings.Join(asked, " OR ") + ")"
	}
	only, left := []string{}, []string{}
	for _, kind := range kinds {
		if name, out := strings.CutPrefix(kind, organizationAuditKindLeaveOut); out {
			left = append(left, name)
		} else {
			only = append(only, kind)
		}
	}
	conditions := []string{}
	if len(only) > 0 {
		conditions = append(conditions, among(only))
	}
	if len(left) > 0 {
		conditions = append(conditions, "NOT "+among(left))
	}
	return conditions, nil
}

// organizationAuditKindsKept is an `action` as an export's record holds it,
// whole names up to what it has room for and "…" where more were asked.
func organizationAuditKindsKept(action string) string {
	if len([]rune(action)) <= organizationAuditMaxFilterRunes {
		return action
	}
	kept := ""
	for _, name := range strings.Split(action, ",") {
		if len([]rune(kept))+len([]rune(name))+2 > organizationAuditMaxFilterRunes {
			break
		}
		kept += name + ","
	}
	return kept + "…"
}
