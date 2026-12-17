package v3

import (
	"context"
	"strings"
)

// What an administrator does to a label stands in the administrators' log:
// making and publishing one, taking it out of use and back, deleting it, who
// may use it and where. A draft is saved at every change of it and reaches no
// file, so the log tells of it once, as it is published.

// labelChange is what the label's custom methods are asked with.
type labelChange struct {
	Requests []deltaRequest `json:"requests"`
	Policy   policyInput    `json:"disabledPolicy"`
	CopyMode string         `json:"copyMode"`
	Apps     *appsInput     `json:"enabledAppSettings"`
	Rank     int            `json:"rank"`
}

// labelActs are the acts of the label's custom methods (changeLabel).
var labelActs = map[string]string{
	"publish": "PUBLISH_LABEL", "disable": "DISABLE_LABEL", "enable": "ENABLE_LABEL",
	"updateLabelCopyMode": "CHANGE_LABEL", "updateLabelEnabledAppSettings": "CHANGE_LABEL", "leafenRank": "CHANGE_LABEL",
}

// tellLabel tells the log of one of those methods done on a label named so.
func (api *API) tellLabel(ctx context.Context, method, title string, wanted labelChange) {
	act, told := labelActs[method]
	if !told {
		return
	}
	setting, value := "", ""
	switch method {
	case "updateLabelCopyMode":
		setting, value = "COPY_MODE", wanted.CopyMode
	case "updateLabelEnabledAppSettings":
		setting, value = "IN_DRIVE", map[bool]string{true: "true", false: "false"}[wanted.Apps.drive()]
	case "leafenRank":
		setting, value = "RANK", itoa(wanted.Rank)
	}
	api.tellLog(ctx, act, "LABEL_NAME", title, "LABEL_SETTING", setting, "NEW_VALUE", value)
}

// tellLabelRole tells the log of who was given a role on a label, or had it
// taken (role "").
func (api *API) tellLabelRole(ctx context.Context, person member, label, kind, principal, role string) {
	one, err := api.loadLabel(ctx, api.store.DB(), person, label+"@latest")
	if err != nil {
		return
	}
	who := []string{"LABEL_AUDIENCE", "default"}
	switch kind {
	case "user":
		who = []string{"USER_EMAIL", api.addressOf(ctx, principal)}
	case "group":
		who = []string{"GROUP_NAME", api.companyGroupName(ctx, principal)}
	}
	if role == "" {
		role = "NONE"
	}
	api.tellLog(ctx, "CHANGE_LABEL_PERMISSION", append(who, "LABEL_NAME", one.body.Title, "NEW_VALUE", role)...)
}

// companyGroupName is what the company calls a group, its ID when it has none.
func (api *API) companyGroupName(ctx context.Context, id string) string {
	if api.checks.CompanyGroups != nil {
		if groups, err := api.checks.CompanyGroups(ctx); err == nil {
			for _, group := range groups {
				if group.ID == id && strings.TrimSpace(group.Name) != "" {
					return group.Name
				}
			}
		}
	}
	return id
}
