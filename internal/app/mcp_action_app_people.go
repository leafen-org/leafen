package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"

	"leafen.org/leafen/internal/meant"
)

// Who may use a page plugin, in the question that asks to change it: who may
// now and who will, in each organization the request names, by name. Its
// fields don't say so themselves — the server's administrator sends a list,
// of which the question said only how long it is, and "on" alone turns the
// plugin on for those it was for.

var (
	mcpWordsMayUse          = mcpWords{"사용할 수 있는 사람", "Who can use it"}
	mcpWordsNoOne           = mcpWords{"없음(꺼짐)", "No one (off)"}
	mcpWordsEveryMember     = mcpWords{"조직 멤버 모두", "Everyone in the organization"}
	mcpWordsEveryoneOutside = mcpWords{"조직 밖 워크스페이스의 멤버 모두", "Everyone in workspaces outside an organization"}
)

// mcpAppPeopleAsked are the choices a request for who may use a plugin makes,
// false for any other request.
func mcpAppPeopleAsked(operation string, body []byte, values [][2]string) ([]appGrantWire, bool) {
	switch operation {
	case "PUT " + organizationAppGrantSetPath:
		asked := organizationAppGrantWire{}
		if json.Unmarshal(body, &asked) != nil {
			return nil, false
		}
		return []appGrantWire{{TenancyKey: "org:" + mcpPathValue(values, "organizationId"), On: asked.On, Everyone: asked.Everyone,
			UserIDs: asked.UserIDs, GroupIDs: asked.GroupIDs}}, true
	case "PUT " + appPlatformInstallGrantsPath:
		asked := appGrantsInput{}
		return asked.Grants, json.Unmarshal(body, &asked) == nil && len(asked.Grants) > 0
	}
	return nil, false
}

// appPeopleWords are a request's words with the people it gives a plugin to,
// and takes it from, in place of its fields.
func appPeopleWords(namer *mcpActionNamer, operation string, body []byte, values [][2]string, words mcpActionWords) mcpActionWords {
	asked, found := mcpAppPeopleAsked(operation, body, values)
	if !found {
		return words
	}
	installID := mcpPathValue(values, "installId")
	install, err := loadAppInstall(namer.app, installID)
	if err != nil { // dropped read: words only; unread, the question tells the request's own fields
		return words
	}
	kept, err := keptAppGrants(namer.app, installID)
	if err != nil { // dropped read: as above
		return words
	}
	words.Changes, words.Unchanged = nil, 0
	for _, grant := range asked {
		on := install.OpenByDefault
		now := appGrantWire{TenancyKey: grant.TenancyKey, On: &on, Everyone: on}
		if chosen := kept[grant.TenancyKey]; chosen != nil {
			now = *chosen
		}
		field := mcpWordsMayUse.line(namer.language)
		// The route of one organization names it as its target; the server's says which each is.
		if operation == "PUT "+appPlatformInstallGrantsPath {
			place, named := namer.named("tenancyKey", grant.TenancyKey, values)
			if !named {
				place = grant.TenancyKey
			}
			field = meant.Plain(place + " · " + mcpWordsMayUse.in(namer.language))
		}
		said := meant.ListChange(field, namer.peopleOf(now, values), namer.peopleOf(appGrantAfter(kept[grant.TenancyKey], grant), values),
			meant.Nothing.In(namer.language), namer.language)
		if len(said) == 0 {
			words.Unchanged++
			continue
		}
		words.Changes = append(words.Changes, mcpActionChange{Key: "grants", Named: true, Sent: grant, Field: field, Said: said})
	}
	return words
}

// toldOfApp is whether the person is told of an installed app by its name:
// one they may use, or one whose people in their organization they choose,
// themself among them or not — who asks for that administers it there.
func (namer *mcpActionNamer) toldOfApp(installID string) bool {
	return appUsedBy(namer.app, namer.personID, installID) || namer.operation == "PUT "+organizationAppGrantSetPath
}

// organizationGroupNamed is a group an organization gives its plugins to, by
// its name, its own or a company's, as it is called there
// (company_group_names.go); who sets a plugin's people reads them.
func (namer *mcpActionNamer) organizationGroupNamed(tenancyKey, id string) (string, bool) {
	return namer.remembered("organizationGroup", tenancyKey+" "+id, func() (string, bool) {
		name := ""
		found, err := queryRow(namer.app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_organization_groups}} WHERE [[id]] = {:id}
			UNION ALL SELECT `+companyGroupCalledInOrganizationSQL("[[company]]", "{:organizationId}")+` FROM {{leafen_company_groups}} [[company]]
				WHERE [[company]].[[id]] = {:id} AND [[company]].[[deleted_at]] = 0 LIMIT 1`).
			Bind(dbx.Params{"id": id, "organizationId": strings.TrimPrefix(tenancyKey, "org:")}), &name)
		if err != nil { // dropped read: names in the approval's words only; unread, the group goes unnamed
			return "", false
		}
		return name, found
	})
}
