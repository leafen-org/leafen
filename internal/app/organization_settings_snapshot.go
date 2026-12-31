package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type storedOrganizationSettingsSummary struct {
	Name                    string `db:"name"`
	OwnerID                 string `db:"owner_id"`
	Revision                int    `db:"revision"`
	WorkspaceCreationPolicy string `db:"workspace_creation_policy"`
	// Whether the policy rules anyone: it is of emails on the server's
	// verified domains (organization/organization_workspace_creation.go).
	WorkspaceCreationRules bool `db:"workspace_creation_rules"`
}

type storedOrganizationSettingsMember struct {
	ID          string `db:"id"`
	UserID      string `db:"user_id"`
	DisplayName string `db:"display_name"`
	Email       string `db:"email"`
	Avatar      string `db:"avatar"`
	Role        string `db:"role"`
	Status      string `db:"status"`
	CreatedAt   string `db:"created_at"`
	UpdatedAt   string `db:"updated_at"`
	OwnsContent int    `db:"owns_content"`
	TwoStep     int    `db:"two_step"`
	// Suspended is the account stopped on the whole server, whatever its membership (account_standing_told.go).
	Suspended bool `db:"suspended"`
}

func registerOrganizationSettingsRoutes(event *core.ServeEvent) {
	event.Router.Route(
		organizationSettingsSnapshotMethod, apiRoot+organizationSettingsSnapshotPath,
		organizationSettingsSnapshot,
	)
	event.Router.Route(
		organizationSettingsMembersMethod, apiRoot+organizationSettingsMembersPath,
		readOrganizationSettingsMembers,
	)
	event.Router.Route(
		organizationMemberLeftBehindReadMethod, apiRoot+organizationMemberLeftBehindReadPath,
		readOrganizationMemberLeftBehind,
	)
	event.Router.Route(
		organizationSettingsGroupMembersMethod, apiRoot+organizationSettingsGroupMembersPath,
		readOrganizationSettingsGroupMembers,
	)
	event.Router.Route(
		organizationSettingsGroupCandidatesMethod, apiRoot+organizationSettingsGroupCandidatesPath,
		readOrganizationSettingsGroupCandidates,
	)
	event.Router.Route(
		organizationSettingsMutationMethod, apiRoot+organizationSettingsMutationPath,
		mutateOrganizationSettings,
	).Bind(requestBodyLimit(organizationSettingsMutationBodyBytes))
}

func organizationSettingsSnapshot(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	organizationID := strings.TrimSpace(event.Request.PathValue("organizationId"))
	if organizationID == "" || utf8.RuneCountInString(organizationID) > organizationIdentifierMaxRunes {
		return organizationSettingsError(event, organizationSettingsRefused(queryPathProblem), "snapshot-validate")
	}
	cursor, err := decodeOrganizationSettingsCursor(
		event.Request.URL.Query().Get("cursor"), user.Id, organizationID,
	)
	if err != nil {
		return organizationSettingsError(event, err, "snapshot-cursor")
	}
	response := organizationSettingsSnapshotResponse{}
	err = runReadSnapshot(event.Request.Context(), event.App, func(txApp core.App) error {
		authorization, err := authorizeOrganization(
			txApp, user.Id, organizationID, permissionOrganizationAdmin,
		)
		if err != nil {
			return err
		}
		summary, err := readOrganizationSettingsSummary(txApp, authorization)
		if err != nil {
			return err
		}
		if cursor.Revision == 0 && strings.TrimSpace(event.Request.URL.Query().Get("cursor")) == "" {
			cursor.Revision = summary.Revision
		} else if cursor.Revision != summary.Revision {
			return errOrganizationSettingsPagesMoved
		}
		response.Organization = summary
		// Each admin role sees only the parts of the settings it covers.
		if !authorization.allows(permissionOrganizationPeopleAdmin) {
			cursor.MembersDone, cursor.GroupsDone = true, true
		}
		if !authorization.allows(permissionOrganizationIdentityAdmin) {
			cursor.DomainsDone = true
		}
		// The members come in their first window only, by name in the
		// reader's language as the members table first shows them, with
		// those who hold an admin role, whom its admin roles list; the table
		// reads on through the members' own read (readOrganizationSettingsMembers).
		// The first window is long, so most organizations come whole and
		// their table sorts and searches on the screen at once.
		response.Members, response.AdminRoleMembers = []organizationSettingsMember{}, []organizationSettingsMember{}
		response.AdminGroups = []organizationSettingsAdminGroup{}
		if !cursor.MembersDone {
			order := organizationSettingsMemberOrder{
				Sort: organizationSettingsMemberSortUser, Locale: strings.TrimSpace(event.Request.URL.Query().Get("locale")),
			}
			if len(order.Locale) > organizationSettingsLocaleBytes {
				order.Locale = ""
			}
			response.Members, response.MemberCount, response.MembersNextCursor, err =
				organizationSettingsMembersWindow(txApp, authorization, organizationSettingsMembersRead{
					Order: order, Size: organizationSettingsMemberFirstWindowSize,
				})
			if err != nil {
				return err
			}
			if response.AdminRoleMembers, err = loadOrganizationSettingsAdminRoleMembers(txApp, authorization, order); err != nil {
				return err
			}
			if response.AdminGroups, err = loadOrganizationSettingsAdminGroups(txApp, organizationID); err != nil {
				return err
			}
			cursor.MembersDone = true
		}
		if !cursor.GroupsDone {
			response.Groups, cursor.GroupAuthority, cursor.GroupAfter, cursor.GroupsDone, err = loadOrganizationSettingsGroups(
				txApp, organizationID, user.Id, cursor.GroupAuthority, cursor.GroupAfter,
			)
			if err != nil {
				return err
			}
		} else {
			response.Groups = []organizationSettingsGroup{}
		}
		if !cursor.DomainsDone {
			response.Domains, cursor.DomainAfter, cursor.DomainsDone, err =
				loadOrganizationSettingsDomains(txApp, organizationID, cursor.DomainAfter)
			if err != nil {
				return err
			}
		} else {
			response.Domains = []organizationSettingsDomain{}
		}
		response.SnapshotIdentity = organizationSettingsSnapshotIdentity(cursor)
		// The audit log is no part of it: the log reads its own pages as it
		// is opened (organization_audit_storage.go), and walking all of it
		// here took hundreds of reads on each open of the settings.
		response.HasMore = !(cursor.MembersDone && cursor.GroupsDone && cursor.DomainsDone)
		if response.HasMore {
			next, err := encodeOrganizationSettingsCursor(cursor)
			if err != nil {
				return err
			}
			response.NextCursor = &next
		}
		return nil
	})
	if err != nil {
		return organizationSettingsError(event, err, "snapshot")
	}
	return event.JSON(http.StatusOK, response)
}

func readOrganizationSettingsSummary(
	app core.App, authorization organizationAuthorization,
) (organizationSettingsSummary, error) {
	row := storedOrganizationSettingsSummary{}
	err := app.DB().NewQuery(`SELECT [[organization]].[[name]], [[organization]].[[owner]] AS [[owner_id]],
		[[policy]].[[settings_revision]] AS [[revision]], [[policy]].[[workspace_creation_policy]],
		EXISTS (` + serverVerifiedDomainsSQL() + `) AS [[workspace_creation_rules]]
		FROM {{leafen_organizations}} [[organization]]
		JOIN {{leafen_organization_policy_state}} [[policy]] ON [[policy]].[[organization_id]]=[[organization]].[[id]]
		WHERE [[organization]].[[id]]={:organizationId}`).Bind(dbx.Params{
		"organizationId": authorization.OrganizationID,
	}).One(&row)
	if err != nil {
		return organizationSettingsSummary{}, err
	}
	retention, err := loadOrganizationActivityRetention(app, authorization.OrganizationID)
	if err != nil {
		return organizationSettingsSummary{}, err
	}
	return organizationSettingsSummary{
		OrganizationID: authorization.OrganizationID, Name: row.Name, OwnerID: row.OwnerID,
		Role: authorization.Role, Status: authorization.Status, Revision: row.Revision,
		AdminRoles:              append([]string{}, authorization.AdminRoles...),
		WorkspaceCreationPolicy: row.WorkspaceCreationPolicy, WorkspaceCreationRules: row.WorkspaceCreationRules,
		FeedRetentionDays: retention.FeedDays, AnalyticsRetentionDays: retention.AnalyticsDays,
		Capabilities: organizationSettingsCapabilitiesFor(authorization),
	}, nil
}

// loadOrganizationSettingsAdminRoleMembers is everyone who holds an admin
// role — given one, or by a role that carries some — by name: the few the
// admin roles list as their holders, whichever window of the members
// they stand in. A company group's people are listed as the group
// (organization_admin_groups.go), however many they are.
func loadOrganizationSettingsAdminRoleMembers(
	app core.App, authorization organizationAuthorization, order organizationSettingsMemberOrder,
) ([]organizationSettingsMember, error) {
	assigned, err := loadOrganizationMembersAdminRoles(app, authorization.OrganizationID)
	if err != nil {
		return nil, err
	}
	users := make([]string, 0, len(assigned))
	for userID, held := range assigned {
		if len(held.Given) > 0 {
			users = append(users, userID)
		}
	}
	encoded, err := json.Marshal(users)
	if err != nil {
		return nil, err
	}
	rows := []storedOrganizationSettingsMemberName{}
	if err := app.DB().NewQuery(`SELECT [[membership]].[[id]], [[membership]].[[user]] AS [[user_id]],
			[[user]].[[name]] AS [[display_name]], [[user]].[[email]], [[membership]].[[role]]
		FROM {{leafen_organization_memberships}} [[membership]]
		JOIN {{users}} [[user]] ON [[user]].[[id]]=[[membership]].[[user]]
		WHERE [[membership]].[[organization]]={:organizationId}
			AND ([[membership]].[[role]] IN ({:admin}, {:security}, {:billing})
				OR [[membership]].[[user]] IN (SELECT [[value]] FROM json_each({:users})))`).Bind(dbx.Params{
		"organizationId": authorization.OrganizationID, "users": string(encoded),
		"admin": organizationRoleAdmin, "security": organizationRoleSecurityAdmin, "billing": organizationRoleBillingAdmin,
	}).All(&rows); err != nil {
		return nil, err
	}
	names := newPeopleNameOrder(order.Locale)
	places := make([]organizationSettingsMemberPlace, 0, len(rows))
	for _, row := range rows {
		places = append(places, organizationSettingsMemberPlace{
			name: names.key(organizationSettingsMemberLabel(row)), userID: row.UserID, id: row.ID,
		})
	}
	slices.SortFunc(places, order.compare)
	ids := make([]string, 0, len(places))
	for _, place := range places {
		ids = append(ids, place.id)
	}
	members, err := loadOrganizationSettingsMembersByIDs(app, authorization, ids)
	if err != nil {
		return nil, err
	}
	// Only those whose roles carry one: a role given to someone since made a guest carries none.
	return slices.DeleteFunc(members, func(member organizationSettingsMember) bool { return len(member.AdminRoles) == 0 }), nil
}

func organizationSettingsSnapshotIdentity(cursor organizationSettingsCursor) string {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d", cursor.OrganizationID, cursor.Revision)))
	return hex.EncodeToString(digest[:])
}

func organizationSettingsError(event *core.RequestEvent, err error, stage string) error {
	status, code, message := http.StatusInternalServerError,
		errorCodeOrganizationSettingsStateInvalid, "Couldn't process the organization settings."
	switch {
	case isPermissionDenied(err):
		status, code, message = organizationRefusal(err)
	case errors.Is(err, errOrganizationSettingsInvalid):
		status, code, message = http.StatusBadRequest, errorCodeOrganizationSettingsInvalid,
			refusalMessage("Check the organization settings request.", refusalReason(err))
	case strings.Contains(err.Error(), errorCodeOrganizationSettingsCursorInvalid):
		status, code, message = http.StatusBadRequest, errorCodeOrganizationSettingsCursorInvalid, "The organization settings query position is invalid."
	case strings.Contains(err.Error(), errorCodeOrganizationSettingsRequestIDReused):
		status, code, message = http.StatusConflict, errorCodeOrganizationSettingsRequestIDReused, "The same change ID can't be used for a different request."
	case errors.Is(err, errOrganizationSettingsPagesMoved):
		status, code, message = http.StatusConflict, errorCodeOrganizationSettingsConflict, pagesMovedMessage(
			"The organization settings changed since their first page was read",
			"GET /organizations/{organizationId}/settings-snapshot without cursor", "nextCursor")
	case strings.Contains(err.Error(), errorCodeOrganizationSettingsConflict):
		status, code, message = http.StatusConflict, errorCodeOrganizationSettingsConflict,
			revisionMovedMessage("The organization settings changed since they were read", revisionReadOrganization)
	case strings.Contains(err.Error(), errorCodeOrganizationSettingsGroupConflict):
		status, code, message = http.StatusConflict, errorCodeOrganizationSettingsGroupConflict, "A group with the same name already exists."
	case strings.Contains(err.Error(), errorCodeOrganizationSettingsDomainConflict):
		status, code, message = http.StatusConflict, errorCodeOrganizationSettingsDomainConflict,
			"The organization already has this domain; it stays as it is."
	case strings.Contains(err.Error(), errorCodeOrganizationSettingsDomainInvalid):
		status, code, message = http.StatusBadRequest, errorCodeOrganizationSettingsDomainInvalid,
			"The domain isn't a domain name, such as example.com."
	case strings.Contains(err.Error(), errorCodeOrganizationSettingsVerificationFailed):
		status, code, message = http.StatusConflict, errorCodeOrganizationSettingsVerificationFailed, "Domain verification record not found."
	}
	return apiErrorWithCause(event, status, code, message, "organization_settings", stage, code, err)
}

// organizationAuditTargetNameSQL names what an audit event touched, for
// the log and its CSV alike: a person by name —
// by their account, or by their membership of the organization — a group,
// the organization, a workspace, page, row or teamspace by its name or title
// (the organization's own only), a database's data source, view or property
// by its name now (one without a name is an empty string, as an untitled page), a SCIM
// token or personal access token by its name, an invitation by its address. A target gone since, or one no
// record names, takes the name its line kept from then (metadata's name). It
// is NULL when there is no name to show; a page without a title is an empty string. A
// database's template is named by its template's name, as its database
// names it, not by its page's title, which a template named only in its
// database's list leaves empty (a template deleted for good read untitled in
// its 30 days, the name its line kept unread while its page was there).
// A group's line — the organization's or a workspace's — names the group as
// it was then, so a line written before a rename reads the same right after
// it and once the log is read again; a line that kept no name takes the
// group's name now. An account's deletion line names the account by the
// email it had then (recordAccountDeletionAudit), and no other line by it:
// a member's line names them by their account now (metadata's userId), and
// one whose account is gone by nothing (organization_audit_gone_people.go).
// A line about a database inside a page (metadata's databaseId) names the
// database as it was then, not the page around it.
// A legal hold's line names the hold as it was then, and the SAML lines the
// identity provider's entity ID; an export's line names its file, which its
// line kept (2026-11-13: these read with no target at all). A change of who
// makes workspaces or how long something is kept names the value it took in
// words, which the screens say in the reader's language, its code staying the
// target's id; the workspace's teamspace settings, once kept as a teamspace's
// line, are the workspace's.
var organizationAuditTargetNameSQL = `COALESCE((CASE
		WHEN {{leafen_organization_audit_events}}.[[action]] = 'user.deleted'
			THEN NULLIF(json_extract({{leafen_organization_audit_events}}.[[metadata_json]], '$.email'), '')
		WHEN {{leafen_organization_audit_events}}.[[action]] = 'organization_settings.workspace_creation_policy'
			THEN CASE {{leafen_organization_audit_events}}.[[subject_id]] WHEN 'owners_admins' THEN 'Organization owners and admins'
				WHEN 'members' THEN 'Everyone with an email on a verified domain' ELSE {{leafen_organization_audit_events}}.[[subject_id]] END
		WHEN {{leafen_organization_audit_events}}.[[action]] IN ('organization_settings.feed_retention', 'organization_settings.analytics_retention')
			THEN CASE {{leafen_organization_audit_events}}.[[subject_id]] WHEN '0' THEN 'Never deleted'
				ELSE {{leafen_organization_audit_events}}.[[subject_id]] || ' days' END
		WHEN {{leafen_organization_audit_events}}.[[action]] LIKE 'organization\_settings.group\_%' ESCAPE '\'
			THEN COALESCE(NULLIF(json_extract({{leafen_organization_audit_events}}.[[metadata_json]], '$.name'), ''),
				(SELECT [[org_group]].[[name]] FROM {{leafen_organization_groups}} [[org_group]]
					WHERE [[org_group]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]]
						AND [[org_group]].[[organization_id]] = {{leafen_organization_audit_events}}.[[organization_id]]))
		WHEN {{leafen_organization_audit_events}}.[[subject_type]] IN ('permission_group', 'permission_group_member')
			THEN COALESCE(NULLIF(json_extract({{leafen_organization_audit_events}}.[[metadata_json]], '$.name'), ''),
				(SELECT [[space_group]].[[name]] FROM {{leafen_workspace_permission_groups}} [[space_group]]
					JOIN {{leafen_workspaces}} [[space]] ON [[space]].[[id]] = [[space_group]].[[workspace_id]]
					WHERE [[space_group]].[[id]] = (CASE WHEN instr({{leafen_organization_audit_events}}.[[subject_id]], ':') > 0
							THEN substr({{leafen_organization_audit_events}}.[[subject_id]], 1, instr({{leafen_organization_audit_events}}.[[subject_id]], ':') - 1)
							ELSE {{leafen_organization_audit_events}}.[[subject_id]] END)
						AND [[space]].[[organization]] = {{leafen_organization_audit_events}}.[[organization_id]]))
		WHEN {{leafen_organization_audit_events}}.[[subject_type]] IN ('user', 'workspace_member', 'workspace_owner', 'organization_owner', 'organization_settings', 'organization_membership')
			THEN COALESCE(
				(SELECT ` + accountNameOrEmailSQL("target") + ` FROM {{users}} [[target]]
					WHERE [[target]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]]),
				(SELECT ` + accountNameOrEmailSQL("member_now") + ` FROM {{users}} [[member_now]]
					WHERE [[member_now]].[[id]] = json_extract({{leafen_organization_audit_events}}.[[metadata_json]], '$.userId')),
				(SELECT ` + accountNameOrEmailSQL("member_account") + ` FROM {{leafen_organization_memberships}} [[membership]]
					JOIN {{users}} [[member_account]] ON [[member_account]].[[id]] = [[membership]].[[user]]
					WHERE [[membership]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]]
						AND [[membership]].[[organization]] = {{leafen_organization_audit_events}}.[[organization_id]]),
				(SELECT [[org_group]].[[name]] FROM {{leafen_organization_groups}} [[org_group]]
					WHERE [[org_group]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]]
						AND [[org_group]].[[organization_id]] = {{leafen_organization_audit_events}}.[[organization_id]]))
		WHEN {{leafen_organization_audit_events}}.[[subject_type]] = 'scim_group'
			THEN (SELECT [[scim_group]].[[display_name]] FROM {{leafen_company_groups}} [[scim_group]]
				WHERE [[scim_group]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]]
					AND [[scim_group]].[[connection_id]] = {{leafen_organization_audit_events}}.[[organization_id]]
					AND [[scim_group]].[[deleted_at]] = 0)
		WHEN {{leafen_organization_audit_events}}.[[subject_type]] = 'organization'
			THEN (SELECT [[org]].[[name]] FROM {{leafen_organizations}} [[org]]
				WHERE [[org]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]]
					AND [[org]].[[id]] = {{leafen_organization_audit_events}}.[[organization_id]])
		WHEN {{leafen_organization_audit_events}}.[[subject_type]] = 'scim_token'
			THEN (SELECT [[scim_token]].[[label]] FROM {{leafen_scim_tokens}} [[scim_token]]
				WHERE [[scim_token]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]]
					AND [[scim_token]].[[connection_id]] = {{leafen_organization_audit_events}}.[[organization_id]])
		WHEN {{leafen_organization_audit_events}}.[[subject_type]] = 'personal_access_token'
			THEN (SELECT [[key]].[[name]] FROM {{leafen_notion_personal_access_tokens}} [[key]]
				JOIN {{leafen_workspaces}} [[space]] ON [[space]].[[id]] = [[key]].[[workspace_id]]
				WHERE [[key]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]]
					AND [[space]].[[organization]] = {{leafen_organization_audit_events}}.[[organization_id]])
		WHEN {{leafen_organization_audit_events}}.[[subject_type]] = 'workspace'
			THEN (SELECT [[space]].[[name]] FROM {{leafen_workspaces}} [[space]]
				WHERE [[space]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]]
					AND [[space]].[[organization]] = {{leafen_organization_audit_events}}.[[organization_id]])
		WHEN {{leafen_organization_audit_events}}.[[subject_type]] IN ('page', 'row')
			THEN COALESCE(CASE WHEN json_extract({{leafen_organization_audit_events}}.[[metadata_json]], '$.databaseId') != ''
					THEN NULLIF(json_extract({{leafen_organization_audit_events}}.[[metadata_json]], '$.name'), '') END,
				(SELECT COALESCE((SELECT ` + databaseTemplateNameSQL("[[template]]") + ` FROM {{leafen_database_templates}} [[template]]
					WHERE [[template]].[[id]] = [[page]].[[id]]), [[page]].[[title]]) FROM {{leafen_pages}} [[page]]
				JOIN {{leafen_workspaces}} [[space]] ON [[space]].[[id]] = [[page]].[[workspace]]
				WHERE [[page]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]]
					AND [[space]].[[organization]] = {{leafen_organization_audit_events}}.[[organization_id]]))
		WHEN {{leafen_organization_audit_events}}.[[subject_type]] = 'dataSource'
			THEN (SELECT [[source]].[[title]] FROM {{leafen_data_sources}} [[source]]
				JOIN {{leafen_workspaces}} [[space]] ON [[space]].[[id]] = [[source]].[[workspace_id]]
				WHERE [[source]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]]
					AND [[space]].[[organization]] = {{leafen_organization_audit_events}}.[[organization_id]])
		WHEN {{leafen_organization_audit_events}}.[[subject_type]] = 'view'
			THEN (SELECT [[view]].[[name]] FROM {{leafen_database_views}} [[view]]
				JOIN {{leafen_workspaces}} [[space]] ON [[space]].[[id]] = [[view]].[[workspace_id]]
				WHERE [[view]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]]
					AND [[space]].[[organization]] = {{leafen_organization_audit_events}}.[[organization_id]])
		WHEN {{leafen_organization_audit_events}}.[[subject_type]] = 'property'
			THEN (SELECT [[property]].[[name]] FROM {{leafen_database_properties}} [[property]]
				JOIN {{leafen_workspaces}} [[space]] ON [[space]].[[id]] = [[property]].[[workspace_id]]
				WHERE [[property]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]]
					AND [[property]].[[data_source_id]] = json_extract({{leafen_organization_audit_events}}.[[metadata_json]], '$.sourceId')
					AND [[space]].[[organization]] = {{leafen_organization_audit_events}}.[[organization_id]])
		WHEN {{leafen_organization_audit_events}}.[[subject_type]] = 'teamspace'
			THEN COALESCE((SELECT [[team]].[[name]] FROM {{leafen_teamspaces}} [[team]]
				JOIN {{leafen_workspaces}} [[space]] ON [[space]].[[id]] = [[team]].[[workspace_id]]
				WHERE [[team]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]]
					AND [[space]].[[organization]] = {{leafen_organization_audit_events}}.[[organization_id]]),
				(SELECT [[space]].[[name]] FROM {{leafen_workspaces}} [[space]]
				WHERE [[space]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]]
					AND [[space]].[[organization]] = {{leafen_organization_audit_events}}.[[organization_id]]))
		WHEN {{leafen_organization_audit_events}}.[[subject_type]] = 'workspace_invitation'
			THEN (SELECT [[invite]].[[email]] FROM {{leafen_workspace_invitations}} [[invite]]
				WHERE [[invite]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]])
		WHEN {{leafen_organization_audit_events}}.[[subject_type]] = 'legal_hold'
			THEN COALESCE(NULLIF(json_extract({{leafen_organization_audit_events}}.[[metadata_json]], '$.name'), ''),
				(SELECT [[hold]].[[name]] FROM {{leafen_organization_legal_holds}} [[hold]]
					WHERE [[hold]].[[id]] = {{leafen_organization_audit_events}}.[[subject_id]]
						AND [[hold]].[[organization_id]] = {{leafen_organization_audit_events}}.[[organization_id]]))
		WHEN {{leafen_organization_audit_events}}.[[subject_type]] = 'saml_provider'
			THEN COALESCE(NULLIF(json_extract({{leafen_organization_audit_events}}.[[metadata_json]], '$.name'), ''),
				(SELECT [[saml]].[[issuer]] FROM {{leafen_saml_providers}} [[saml]]
					WHERE [[saml]].[[id]] = (CASE WHEN instr({{leafen_organization_audit_events}}.[[subject_id]], ':') > 0
							THEN substr({{leafen_organization_audit_events}}.[[subject_id]], 1, instr({{leafen_organization_audit_events}}.[[subject_id]], ':') - 1)
							ELSE {{leafen_organization_audit_events}}.[[subject_id]] END)
						AND [[saml]].[[connection_id]] = {{leafen_organization_audit_events}}.[[organization_id]]))
		ELSE NULL END),
	NULLIF(json_extract({{leafen_organization_audit_events}}.[[metadata_json]], '$.name'), ''))`

func organizationAuditTargetName(name sql.NullString) *string {
	if !name.Valid {
		return nil
	}
	return &name.String
}
