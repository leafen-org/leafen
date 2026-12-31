package app

import (
	"context"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Someone given an organization admin role hears of it in their inbox, by
// push and by mail, as someone added to a workspace does: they had learned of
// it from no one but whoever gave it, and what it opens is a part of the
// settings they hadn't seen. The notice opens what the role manages. It waits
// in the first of the organization's workspaces they are in; someone in none
// of them has no inbox of the organization's, and is told nothing. A role a
// company group gives tells no one: the group moves many people at once, and
// the one who set it chose the group, not them.

// organizationRoleGivenActivityPrefix starts the notice's key, the role and
// when it was given after it.
const organizationRoleGivenActivityPrefix = "organization-role-given:"

// organizationRoleSettingsPlace is the settings a role manages: a billing
// admin's storage, an analytics viewer's analytics, the organization's for
// the others.
func organizationRoleSettingsPlace(role string) string {
	section := "organization"
	switch role {
	case organizationAdminRoleBilling:
		section = "usage"
	case organizationAdminRoleAnalytics:
		section = "analytics"
	}
	return "/settings?section=" + section
}

// notifyOrganizationRoleGiven tells a person of the admin role the actor gave them.
func notifyOrganizationRoleGiven(app core.App, organizationID, actorID, userID, role string, now int64) error {
	if userID == "" || userID == actorID {
		return nil
	}
	role = strings.ToLower(strings.TrimSpace(role))
	workspaceID, err := personWorkspaceInbox(app, userID, organizationID)
	if err != nil || workspaceID == "" {
		return err
	}
	name, err := organizationNameNow(app, organizationID)
	if err != nil {
		return err
	}
	stamp := strconv.FormatInt(now, 10)
	_, err = upsertProductNotifications(context.Background(), app, []productNotificationProjection{{
		ID:          appNoticeID("organization-role-given", organizationID, userID, role, stamp),
		EventID:     appNoticeID("organization-role-given-event", organizationID, userID, role, stamp),
		WorkspaceID: workspaceID, UserID: userID, ActivityKey: organizationRoleGivenActivityPrefix + role + ":" + stamp,
		Kind: "system", PageID: workspaceNoticePagePrefix + workspaceID, ActorID: actorID, Title: name,
		Target: workspacePath(app, workspaceID, organizationRoleSettingsPlace(role)), OccurredAt: now, Personal: true,
	}}, now)
	return err
}

// organizationRoleGivenWords names the role a notice's key holds, as the
// organization's settings do (workspaceSettingsDialog adminRole…).
func organizationRoleGivenWords(ko bool, activityKey string) string {
	role, _, _ := strings.Cut(strings.TrimPrefix(activityKey, organizationRoleGivenActivityPrefix), ":")
	words := map[string][2]string{
		organizationAdminRoleCompliance: {"Compliance admin", "규정 준수 관리자"},
		organizationAdminRolePeople:     {"People admin", "멤버 관리자"},
		organizationAdminRoleIT:         {"IT admin", "IT 관리자"},
		organizationAdminRoleAnalytics:  {"Analytics viewer", "분석 열람자"},
		organizationAdminRoleBilling:    {"Billing admin", "결제 관리자"},
	}[role]
	if ko {
		return words[1]
	}
	return words[0]
}
