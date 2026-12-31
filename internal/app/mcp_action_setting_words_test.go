package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// askedSettings are the routes that change settings and may ask an agent's
// person first, each with the record its body is in the contracts.
var askedSettings = map[string]string{
	"PUT /organizations/{organizationId}/sharing-security-policy":                          "organizationSharingSecurityPolicyUpdateInput",
	"PUT /organizations/{organizationId}/storage-policy":                                   "organizationStorageLimitUpdateInput",
	"PUT /organizations/{organizationId}/user-key-policy":                                  "organizationUserKeyPolicy",
	"PUT /organizations/{organizationId}/mcp-governance/workspaces/{workspaceId}":          "mcpGovernancePolicyInput",
	"POST /organizations/{organizationId}/mcp-governance/workspaces/{workspaceId}/clients": "mcpGovernanceApprovedClientInput",
	"PUT /organizations/{organizationId}/dlp":                                              "dlpPolicyInput",
	"PUT /organizations/{organizationId}/audit-retention":                                  "auditRetentionUpdateInput",
	"PUT /organizations/{organizationId}/account-history-policy":                           "accountHistoryPolicyInput",
	"PUT /organizations/{organizationId}/view-display-policy":                              "viewDisplayPolicyInput",
	"PUT /organizations/{organizationId}/apps/settings":                                    "organizationAppSettingsInput",
	"PUT /organizations/{organizationId}/apps/{installId}/grant":                           "organizationAppGrantWire",
	"PUT /organizations/{organizationId}/platform-apps/{appId}":                            "organizationPlatformAppInput",
	"POST /organizations/{organizationId}/settings-mutations":                              "organizationSettingsMutationInput",
	"POST /workspaces/{workspaceId}/teamspace-mutations":                                   "teamspaceMutationInput",
	"PATCH /admin/settings":                                                                "administratorSettingsInput",
	"PUT /admin/apps/settings":                                                             "appPlatformSettingsWire",
	"PUT /admin/apps/strict":                                                               "appStrictInput",
	"PUT /admin/apps/oversight":                                                            "appOversightInput",
	"PATCH /admin/apps/installs/{installId}/status":                                        "appStatusInput",
	"PUT /admin/apps/installs/{installId}/grants":                                          "appGrantsInput",
	"PUT /admin/apps/installs/{installId}/guests":                                          "appGuestsInput",
	"PUT /admin/apps/installs/{installId}/endpoint-public":                                 "appEndpointPublicInput",
	"PUT /admin/apps/installs/{installId}/credentials":                                     "appCredentialPolicyInput",
	"PUT /admin/services/{service}":                                                        "administratorServiceSwitchInput",
	"PUT /admin/services/{service}/workspaces/{serviceWorkspaceId}/owner":                  "administratorServiceOwnerInput",
	"PUT /admin/backups/schedule":                                                          "administratorScheduledBackupInput",
}

type askedRecord struct {
	GoName, TsName string
	Fields         []struct{ JSONName, TsType string }
}

// TestEveryAskedSettingHasWords: a setting an agent's person is asked about
// goes by its screen's name, and each of the values it may have by its
// screen's words. One added to a contract without them would be asked by its
// inner name.
func TestEveryAskedSettingHasWords(t *testing.T) {
	byGo, byTs, choices := map[string]askedRecord{}, map[string]askedRecord{}, map[string][]string{}
	files, err := filepath.Glob("../../contracts/*-wire.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no contracts: %v", err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var contract struct {
			Records []askedRecord
			Enums   []struct {
				TsName string
				Values []struct{ Value string }
			}
		}
		if err := json.Unmarshal(raw, &contract); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		for _, record := range contract.Records {
			byGo[record.GoName], byTs[record.TsName] = record, record
		}
		for _, one := range contract.Enums {
			for _, value := range one.Values {
				choices[one.TsName] = append(choices[one.TsName], value.Value)
			}
		}
	}
	quoted := regexp.MustCompile(`"([^"]*)"`)
	for operation, name := range askedSettings {
		record, found := byGo[name]
		if !found {
			t.Errorf("%s: no contract has %s", operation, name)
			continue
		}
		var look func(record askedRecord, path string)
		look = func(record askedRecord, path string) {
			for _, field := range record.Fields {
				key := path + field.JSONName
				if mcpActionQuietFields[key] || mcpActionBodyTargets[operation][key] != "" {
					continue
				}
				if inner, nested := byTs[strings.TrimSuffix(field.TsType, " | null")]; nested {
					look(inner, key+".")
					continue
				}
				named := key
				if alias, found := mcpActionFieldAliases[operation][key]; found {
					named = alias
				}
				_, line := mcpActionFieldLines[named]
				words, worded := mcpActionFieldNames[named]
				if !line && (!worded || words[0] == "" || words[1] == "") {
					t.Errorf("%s asks about %s by that name", operation, key)
				}
				values := choices[field.TsType]
				for _, value := range quoted.FindAllStringSubmatch(field.TsType, -1) {
					values = append(values, value[1])
				}
				for _, value := range values {
					_, line := mcpActionValueLines[named][value]
					if words, worded := mcpActionValueNames[named][value]; value != "" && !line && (!worded || words[0] == "" || words[1] == "") {
						t.Errorf("%s says %s is %q", operation, key, value)
					}
				}
			}
		}
		look(record, "")
	}
	for _, one := range []struct {
		field, ko, en string
		value         any
	}{
		{"viewLinkMaxSeconds", "30분", "30 minutes", json.Number("1800")}, {"storageLimitBytes", "1.5 GB", "1.5 GB", json.Number("1610612736")},
		{"maxPackageBytes", "50 MB", "50 MB", json.Number("52428800")}, {"membersCanInvite", "팀스페이스 소유자만", "Only teamspace owners", false},
		{"guestAccess", "아니요", "No", false}, {"activityDays", "계속 보관", "Kept for good", "0"},
	} {
		for language, want := range map[string]string{"ko": one.ko, "en": one.en} {
			if got := (&mcpActionNamer{language: language}).value(one.field, one.value, nil, nil, language).In(language); got != want {
				t.Errorf("%s %v in %s: %q, not %q", one.field, one.value, language, got, want)
			}
		}
	}
}
