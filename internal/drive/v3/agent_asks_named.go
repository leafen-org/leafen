package v3

import (
	"context"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
)

// What an administrator's question calls the things a request names by their
// IDs (agent_asks_said.go), as the person knows them: a unit by its place, a
// group, a shared drive, a target audience, a custom directory, a label and
// the organization by their names, a person by their address. What isn't
// there, or can't be read, is said as the request has it: the route answers
// for it.

// labelTitle is a label's title, as published or else as drafted.
const labelTitle = `SELECT COALESCE(json_extract(r.body, '$.title'), '') FROM labels l
	JOIN label_revisions r ON r.id = COALESCE(l.published_revision, l.draft_revision) WHERE l.id = ?`

// organizationNamed is what the thing a route of the directory's is about is
// called, by how its address names it.
func (api *API) organizationNamed(ctx context.Context, person, word, id string) string {
	switch word {
	case "org.deletesUnit":
		return api.unitSaid(ctx, id)
	case "org.resets":
		// The unit or the group, then the setting.
		target, setting, _ := strings.Cut(strings.TrimPrefix(id, "policies/"), "~")
		name := ""
		if group, onGroup := strings.CutPrefix(target, "group."); onGroup {
			name = api.groupNamed(ctx, group)
		} else {
			name = api.unitSaid(ctx, "id:"+target)
		}
		return name + " · " + setting
	case "org.renames":
		if name, err := api.directory.OrganizationName(ctx, person); err == nil && name != "" {
			return name
		}
	case "org.savesDirectory", "org.deletesDirectory":
		customs, _ := api.directory.CustomDirectories(ctx)
		return nameAmong(customs, id, func(one directory.CustomDirectory) (string, string) { return one.ID, one.Name })
	case "org.savesAudience", "org.deletesAudience":
		return api.audienceNamed(ctx, id)
	}
	return id
}

// sentNamed is a value a request sends, as a question says it, by where it is
// in what is sent.
func (api *API) sentNamed(ctx context.Context, at, value string) string {
	if unit, named := strings.CutPrefix(value, "orgUnits/"); named {
		return api.unitSaid(ctx, "id:"+strings.TrimPrefix(unit, "id:"))
	}
	if value == "" {
		return value
	}
	at = strings.ToLower(at[strings.LastIndex(at, ".")+1:])
	if bracket := strings.Index(at, "["); bracket >= 0 {
		at = at[:bracket]
	}
	switch at = strings.TrimSuffix(at, "s"); {
	case strings.HasSuffix(at, "orgunitid"):
		return api.unitSaid(ctx, "id:"+strings.TrimPrefix(value, "id:"))
	case strings.HasSuffix(at, "groupid"), at == "group":
		return api.groupNamed(ctx, strings.TrimPrefix(value, "groups/"))
	case at == "shareddriveid":
		if name := api.driveName(ctx, value); name != "" {
			return name
		}
	case at == "userid", at == "userkey", at == "accountid":
		if address := api.addressOf(ctx, value); address != "" {
			return address
		}
	case at == "labelid":
		title := ""
		if err := api.store.DB().QueryRowContext(ctx, labelTitle, value).Scan(&title); err == nil && title != "" {
			return title
		}
	case at == "audience", at == "targetaudience":
		return api.audienceNamed(ctx, value)
	}
	return value
}

// unitSaid is the path of a unit, named by it or by "id:" and its ID.
func (api *API) unitSaid(ctx context.Context, key string) string {
	if units, err := api.directory.Units(ctx); err == nil {
		if unit, found := units.Find(key); found {
			return unit.Path
		}
	}
	return key
}

func (api *API) groupNamed(ctx context.Context, id string) string {
	if api.checks.CompanyGroups == nil {
		return id
	}
	groups, _ := api.checks.CompanyGroups(ctx)
	return nameAmong(groups, id, func(one account.CompanyGroup) (string, string) { return one.ID, one.Name })
}

func (api *API) audienceNamed(ctx context.Context, id string) string {
	audiences, _ := api.directory.Audiences(ctx)
	return nameAmong(audiences, id, func(one directory.TargetAudience) (string, string) { return one.ID, one.Name })
}

// nameAmong is the name of the one among many of the ID given, the ID itself
// where none is or it has none.
func nameAmong[One any](many []One, id string, of func(One) (id, name string)) string {
	for _, one := range many {
		if its, name := of(one); its == id && name != "" {
			return name
		}
	}
	return id
}
