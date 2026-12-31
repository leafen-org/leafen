package app

import "encoding/json"

// A workspace as an answer gives it: its settings' fields once they were
// ever changed (settingsRevision 1 or more), the landing page always said
// then; and, from GET /bootstrap, the workspace's permission cursor
// (permissionCursor) — every member, teamspace and permission change moves
// it, and the teamspace list is read at it — under its old name
// teamspaceRevision too, for readers of that name; and the calendar its
// formulas count working days on unasked (business_calendar.go), "" for
// weekends alone.
func (response workspaceResponse) MarshalJSON() ([]byte, error) {
	if response.SettingsRevision == 0 {
		return json.Marshal(struct {
			ID                                    string `json:"id"`
			OrganizationID                        string `json:"organizationId"`
			Name                                  string `json:"name"`
			Role                                  string `json:"role,omitempty"`
			Guest                                 bool   `json:"guest,omitempty"`
			PendingPrivatePages                   bool   `json:"pendingPrivatePages,omitzero"`
			Restricted                            bool   `json:"restricted,omitempty"`
			NoPrivatePages                        bool   `json:"noPrivatePages,omitzero"`
			PagesStayIn                           bool   `json:"pagesStayIn,omitzero"`
			MemberCount                           int    `json:"memberCount,omitempty"`
			AppInstallID                          string `json:"appInstallId,omitempty"`
			AppSlug                               string `json:"appSlug,omitempty"`
			Staging                               bool   `json:"staging,omitzero"`
			MoveState                             string `json:"moveState,omitempty"`
			MovedTo                               string `json:"movedTo,omitempty"`
			PageAnalyticsEnabled                  *bool  `json:"pageAnalyticsEnabled,omitempty"`
			PageAnalyticsAnonymousTrackingEnabled *bool  `json:"pageAnalyticsAnonymousTrackingEnabled,omitempty"`
			TeamspaceRevision                     *int   `json:"teamspaceRevision,omitempty"`
			PermissionCursor                      *int   `json:"permissionCursor,omitempty"`

			WorkdayCalendar *string `json:"workdayCalendar,omitempty"`
		}{
			ID: response.ID, OrganizationID: response.OrganizationID,
			Name: response.Name, Role: response.Role, Guest: response.Guest, PendingPrivatePages: response.PendingPrivatePages,
			Restricted: response.Restricted, NoPrivatePages: response.NoPrivatePages, PagesStayIn: response.PagesStayIn, MemberCount: response.MemberCount,
			AppInstallID:                          response.AppInstallID,
			AppSlug:                               response.AppSlug,
			Staging:                               response.Staging,
			MoveState:                             response.MoveState,
			MovedTo:                               response.MovedTo,
			PageAnalyticsEnabled:                  response.PageAnalyticsEnabled,
			PageAnalyticsAnonymousTrackingEnabled: response.PageAnalyticsAnonymousTrackingEnabled,
			TeamspaceRevision:                     response.TeamspaceRevision,
			PermissionCursor:                      response.PermissionCursor,
			WorkdayCalendar:                       response.WorkdayCalendar,
		})
	}
	icon, domain := "", ""
	if response.Icon != nil {
		icon = *response.Icon
	}
	if response.Domain != nil {
		domain = *response.Domain
	}
	// The landing page is always said, empty when none, so a reader keeping
	// the workspace merges one let go rather than keeping the old one.
	return json.Marshal(struct {
		ID                                    string `json:"id"`
		OrganizationID                        string `json:"organizationId"`
		Name                                  string `json:"name"`
		Icon                                  string `json:"icon"`
		Domain                                string `json:"domain"`
		SettingsRevision                      int    `json:"settingsRevision"`
		Role                                  string `json:"role,omitempty"`
		Guest                                 bool   `json:"guest,omitempty"`
		PendingPrivatePages                   bool   `json:"pendingPrivatePages,omitzero"`
		Restricted                            bool   `json:"restricted,omitempty"`
		NoPrivatePages                        bool   `json:"noPrivatePages,omitzero"`
		PagesStayIn                           bool   `json:"pagesStayIn,omitzero"`
		MemberCount                           int    `json:"memberCount,omitempty"`
		LandingPageID                         string `json:"landingPageId"`
		AppInstallID                          string `json:"appInstallId,omitempty"`
		AppSlug                               string `json:"appSlug,omitempty"`
		Staging                               bool   `json:"staging,omitzero"`
		MoveState                             string `json:"moveState,omitempty"`
		MovedTo                               string `json:"movedTo,omitempty"`
		PageAnalyticsEnabled                  *bool  `json:"pageAnalyticsEnabled,omitempty"`
		PageAnalyticsAnonymousTrackingEnabled *bool  `json:"pageAnalyticsAnonymousTrackingEnabled,omitempty"`
		TeamspaceRevision                     *int   `json:"teamspaceRevision,omitempty"`
		PermissionCursor                      *int   `json:"permissionCursor,omitempty"`

		WorkdayCalendar *string `json:"workdayCalendar,omitempty"`
	}{
		ID: response.ID, OrganizationID: response.OrganizationID, Name: response.Name,
		Icon: icon, Domain: domain, SettingsRevision: response.SettingsRevision, Role: response.Role,
		Guest: response.Guest, PendingPrivatePages: response.PendingPrivatePages, Restricted: response.Restricted,
		NoPrivatePages: response.NoPrivatePages, PagesStayIn: response.PagesStayIn, MemberCount: response.MemberCount,
		LandingPageID:                         response.LandingPageID,
		AppInstallID:                          response.AppInstallID,
		AppSlug:                               response.AppSlug,
		Staging:                               response.Staging,
		MoveState:                             response.MoveState,
		MovedTo:                               response.MovedTo,
		PageAnalyticsEnabled:                  response.PageAnalyticsEnabled,
		PageAnalyticsAnonymousTrackingEnabled: response.PageAnalyticsAnonymousTrackingEnabled,
		TeamspaceRevision:                     response.TeamspaceRevision,
		PermissionCursor:                      response.PermissionCursor,
		WorkdayCalendar:                       response.WorkdayCalendar,
	})
}
