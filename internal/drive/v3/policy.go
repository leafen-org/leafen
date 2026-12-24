package v3

import (
	"context"
	"database/sql"
	"slices"

	"leafen.org/leafen/internal/directory"
)

// The drive's settings in the admin console, which the family's directory
// keeps on each organizational unit and company group (internal/directory):
// a unit's people, and the shared drives it holds, go by them, and a group's
// people by the group's first. The directory answers what a person, or a
// shared drive's unit, goes by.

// Settings types.
const (
	externalSharing      = "drive_and_docs.external_sharing"
	generalAccessDefault = "drive_and_docs.general_access_default"
	sharedDriveCreation  = "drive_and_docs.shared_drive_creation"
	driveSDK             = "drive_and_docs.drive_sdk"
	appAccess            = "drive_and_docs.app_access"
	serviceStatus        = "drive_and_docs.service_status"
	approvalsSetting     = "drive_and_docs.approvals"
	signaturesSetting    = "drive_and_docs.esignature"
	sharedDriveMoves     = "drive_and_docs.shared_drive_moves"
	userStorageLimit     = "drive_and_docs.user_storage_limit"
	driveStorageLimit    = "drive_and_docs.shared_drive_storage_limit"
	targetAudiences      = "drive_and_docs.target_audiences"
	templatesSetting     = "drive_and_docs.templates"
	defaultTemplates     = "drive_and_docs.default_templates"
	userTakeout          = "drive_and_docs.user_takeout"
)

// Settings are the drive's settings, each with what holds until an
// administrator sets it.
func Settings(shared *directory.Directory) []directory.Setting {
	return append([]directory.Setting{
		{Type: externalSharing, Defaults: directory.Values{
			"externalSharingMode":                          "ALLOWED",
			"allowReceivingExternalFiles":                  true,
			"warnForExternalSharing":                       true,
			"allowNonGoogleInvites":                        true,
			"allowPublishingFiles":                         true,
			"accessCheckerSuggestions":                     "RECIPIENTS_OR_AUDIENCE_OR_PUBLIC",
			"allowedPartiesForDistributingContent":         "ALL_ELIGIBLE_USERS",
			"allowReceivingFilesOutsideAllowlistedDomains": true,
			"allowNonGoogleInvitesInAllowlistedDomains":    false,
			"warnForSharingOutsideAllowlistedDomains":      true,
		}, Words: map[string][]string{
			"externalSharingMode":                  {"ALLOWED", "ALLOWLISTED_DOMAINS", "DISALLOWED"},
			"accessCheckerSuggestions":             {"RECIPIENTS_ONLY", "RECIPIENTS_OR_AUDIENCE", "RECIPIENTS_OR_AUDIENCE_OR_PUBLIC"},
			"allowedPartiesForDistributingContent": {"ALL_ELIGIBLE_USERS", "ELIGIBLE_INTERNAL_USERS", "NONE"},
		}},
		{Type: generalAccessDefault, Defaults: directory.Values{"defaultFileAccess": "PRIVATE_TO_OWNER"},
			Words: map[string][]string{"defaultFileAccess": {"PRIVATE_TO_OWNER", "PRIMARY_AUDIENCE_WITH_LINK", "PRIMARY_AUDIENCE_WITH_LINK_OR_SEARCH"}}},
		{Type: sharedDriveCreation, Defaults: directory.Values{
			"allowSharedDriveCreation":           true,
			"orgUnitForNewSharedDrives":          "CUSTOM_ORG_UNIT",
			"customOrgUnit":                      "",
			"allowManagersToOverrideSettings":    true,
			"allowExternalUserAccess":            true,
			"allowNonMemberAccess":               true,
			"allowedPartiesForDownloadPrintCopy": "ALL",
			"allowContentManagersToShareFolders": true,
		}, Words: map[string][]string{
			"orgUnitForNewSharedDrives":          {"CREATOR_ORG_UNIT", "CUSTOM_ORG_UNIT"},
			"allowedPartiesForDownloadPrintCopy": {"ALL", "EDITORS_ONLY", "MANAGERS_ONLY"},
		}},
		{Type: driveSDK, Defaults: directory.Values{"enableDriveSdkApiAccess": true}},
		// Which installed apps reach the drive as their people (installed_apps.go),
		// as Google's API controls have it for Drive: an app trusted, limited or
		// blocked, and Drive open to limited apps or to trusted ones alone.
		{Type: appAccess, Defaults: directory.Values{"driveAccess": "UNRESTRICTED", "trustedApps": []string{}, "blockedApps": []string{}},
			Words: map[string][]string{"driveAccess": {"UNRESTRICTED", "RESTRICTED"}}},
		directory.Status(serviceStatus),
		{Type: approvalsSetting, Defaults: directory.Values{"allowApprovalsOnOwnedFiles": true, "allowRequestingApprovalsOnOtherFiles": true}},
		{Type: signaturesSetting, Defaults: directory.Values{"allowRequestingSignatures": true}},
		shared.AudienceList(targetAudiences),
		{Type: sharedDriveMoves, Defaults: directory.Values{"allowEditorsToMoveFiles": false}},
		{Type: userStorageLimit, Defaults: directory.Values{"limitEnabled": false, "limitBytes": float64(0)}},
		{Type: driveStorageLimit, Defaults: directory.Values{"limitEnabled": false, "limitBytes": float64(0)}},
		{Type: templatesSetting, Defaults: directory.Values{"enableCustomTemplates": true, "submission": "OPEN"},
			Words: map[string][]string{"submission": {"OPEN", "MODERATED", "RESTRICTED"}}},
		// The default template of each kind of file, by its ID (default_templates.go).
		{Type: defaultTemplates, Defaults: directory.Values{"presentation": ""}},
		// Whether people take all they keep in My Drive out at once (takeout.go).
		{Type: userTakeout, Defaults: directory.Values{"takeoutStatus": "ENABLED"}, Words: map[string][]string{"takeoutStatus": {"ENABLED", "DISABLED"}}},
	}, personSettings()...)
}

// itemSetting is what holds for sharing an item, by a setting: what its
// shared drive's unit goes by, or the sharer for an item in My Drive.
func (api *API) itemSetting(ctx context.Context, q querier, person member, item *file, settingType string) (directory.Values, error) {
	if !item.Drive.Valid {
		return api.directory.SettingFor(ctx, person.UserID, settingType)
	}
	unit, err := driveUnit(ctx, q, item.Drive.String)
	if err != nil {
		return nil, err
	}
	return api.directory.Setting(ctx, unit, settingType)
}

// driveUnit is the unit a shared drive is in, as the drive keeps it: "" for
// one never put in any, which the directory reads as the top one.
func driveUnit(ctx context.Context, q querier, driveID string) (string, error) {
	var unit string
	err := q.QueryRowContext(ctx, `SELECT COALESCE(org_unit_id, '') FROM drives WHERE id = ?`, driveID).Scan(&unit)
	return unit, err
}

// sharingAllows says whether the organization's sharing settings let the
// person give this access to the item: outside the organization — someone
// with no account here, a guest, or anyone with the link — only as far as the
// settings of the unit that holds for the item go. Where they warn of it and
// the request asked to be told (permissionInput.warn), it is refused as a
// warning, for the person to share all the same. The organization and its
// target audiences are given what is theirs to give: one that is offered for
// the item (audiencesFor). A guest, no part of the organization, is offered
// none.
func (api *API) sharingAllows(ctx context.Context, q querier, person member, item *file, wanted permissionInput, to recipient) error {
	if wanted.Type == "domain" {
		if outside, err := api.isOutside(ctx, person.UserID); err != nil || outside {
			if err == nil {
				err = forbidden("sharingNotSupported", "Only the organization's people can open an item to it.")
			}
			return err
		}
		if wanted.gallery {
			return nil
		}
		offered, err := api.audiencesFor(ctx, q, person, item)
		if err != nil || slices.ContainsFunc(offered, func(audience directory.TargetAudience) bool {
			return audience.Domain(person.organizationID) == to.organization
		}) {
			return err
		}
		return forbidden("sharingNotSupported", "The organization doesn't offer this target audience for this item.")
	}
	rules, trusting, err := api.trustRules(ctx)
	if err != nil {
		return err
	}
	if trusting && (to.userID != "" || to.address != "") {
		return api.trustAllowsShare(ctx, q, person, item, wanted, to, rules)
	}
	if wanted.Type != "anyone" && !to.outside {
		return nil
	}
	values, err := api.itemSetting(ctx, q, person, item, externalSharing)
	if err != nil {
		return err
	}
	mode := values.Word("externalSharingMode")
	if wanted.Type == "anyone" {
		if published, err := api.publishes(ctx, q, item, values); err != nil || published {
			return err
		}
		return forbidden("publishOutNotPermitted", "This item can't be shared with anyone who has the link.")
	}
	// Whether those with no account here may be invited is asked only of them.
	address, invites := to.shown, to.userID == ""
	warns := "warnForExternalSharing"
	switch mode {
	case "DISALLOWED":
		return about(forbidden("shareOutNotPermitted", "This item can't be shared outside the organization."), address)
	case "ALLOWLISTED_DOMAINS":
		listed, err := api.directory.Allowlists(ctx, address)
		if err != nil {
			return err
		}
		if !listed {
			return about(forbidden("shareOutNotPermitted", "This item can be shared outside the organization only with allowlisted domains."), address)
		}
		if invites && !values.Flag("allowNonGoogleInvitesInAllowlistedDomains") {
			return about(forbidden("shareOutNotPermitted", "Only people with an account on this server can be invited."), address)
		}
		warns = "warnForSharingOutsideAllowlistedDomains"
	default:
		if invites && !values.Flag("allowNonGoogleInvites") {
			return about(forbidden("shareOutNotPermitted", "Only people with an account on this server can be invited."), address)
		}
	}
	if wanted.warn && values.Flag(warns) {
		return about(forbidden("shareOutWarning", address+" is outside the organization, which asks for care in sharing outside it."), address)
	}
	return nil
}

// audiencesFor are the target audiences an item may be opened to, the first
// the one taken for its own: those its shared drive's unit is offered, or,
// in My Drive, the person sharing it.
func (api *API) audiencesFor(ctx context.Context, q querier, person member, item *file) ([]directory.TargetAudience, error) {
	if outside, err := api.isOutside(ctx, person.UserID); err != nil || outside {
		return nil, err
	}
	if !item.Drive.Valid {
		return api.directory.AudiencesFor(ctx, person.UserID, targetAudiences)
	}
	unit, err := driveUnit(ctx, q, item.Drive.String)
	if err != nil {
		return nil, err
	}
	return api.directory.AudiencesOn(ctx, unit, targetAudiences)
}

// letsNoneOut says whether sharing settings keep everything of a unit's in
// the organization.
func letsNoneOut(values directory.Values) bool {
	return values.Word("externalSharingMode") == "DISALLOWED"
}

// mayPublish says whether sharing settings let files be opened to anyone
// with the link.
func mayPublish(values directory.Values) bool {
	return values.Word("externalSharingMode") == "ALLOWED" && values.Flag("allowPublishingFiles")
}

// scopesOf are the general accesses an item may be given: not what its shared
// drive, or the organization's settings, would refuse (driveAllows,
// sharingAllows), with the target audiences domain is to choose from, and
// which of them the access checker offers as someone is named who can't open
// the item, beside giving it to them alone.
type scopes struct {
	allowed, checked []string
	audiences        []targetAudienceWire
}

func (api *API) scopesOf(ctx context.Context, q querier, person member, item *file) (scopes, error) {
	may := scopes{allowed: []string{"restricted"}, checked: []string{}, audiences: []targetAudienceWire{}}
	if item.Rules.has(ruleMembersOnly) {
		return may, nil
	}
	offered, err := api.audiencesFor(ctx, q, person, item)
	if err != nil {
		return may, err
	}
	if may.audiences, err = api.audiencesShown(ctx, offered); err != nil {
		return may, err
	}
	values, err := api.itemSetting(ctx, q, person, item, externalSharing)
	if err != nil {
		return may, err
	}
	checker := values.Word("accessCheckerSuggestions")
	if len(offered) > 0 {
		may.allowed = append(may.allowed, "domain")
		if checker != "RECIPIENTS_ONLY" {
			may.checked = append(may.checked, "domain")
		}
	}
	published, err := api.publishes(ctx, q, item, values)
	if err != nil {
		return may, err
	}
	if published && !item.Rules.has(ruleDomainOnly) {
		may.allowed = append(may.allowed, "anyone")
		if checker == "RECIPIENTS_OR_AUDIENCE_OR_PUBLIC" {
			may.checked = append(may.checked, "anyone")
		}
	}
	return may, nil
}

// mayCreateDrives says whether the organization lets the person make shared drives.
// A shared drive is the organization's: a guest makes none.
func (api *API) mayCreateDrives(ctx context.Context, userID string) (bool, error) {
	if outside, err := api.isOutside(ctx, userID); err != nil || outside {
		return false, err
	}
	values, err := api.directory.SettingFor(ctx, userID, sharedDriveCreation)
	if err != nil {
		return false, err
	}
	return values.Flag("allowSharedDriveCreation"), nil
}

// unitForDrive is the unit a shared drive someone makes goes in: the one the
// setting names — the top one for none, or for one that isn't there — or
// theirs.
func (api *API) unitForDrive(ctx context.Context, userID string, made directory.Values) (string, error) {
	if made.Word("orgUnitForNewSharedDrives") == "CUSTOM_ORG_UNIT" {
		return made.Word("customOrgUnit"), nil
	}
	return api.directory.UnitOf(ctx, userID)
}

// domainSharingPolicy is the person's sharing outside the organization in
// about's words: allowed, allowedWithWarning, incomingOnly or disallowed.
// While the trust rules are on it is what they say of their sharing with
// anyone at all.
func (api *API) domainSharingPolicy(ctx context.Context, userID string) (string, error) {
	rules, on, err := api.trustRules(ctx)
	if err != nil {
		return "", err
	}
	if on {
		whose, err := api.side(ctx, userID, "")
		if err != nil {
			return "", err
		}
		action, _, err := api.trusts(ctx, rules, whose, trusted{outside: true})
		return map[string]string{trustAllows: "allowed", trustWarns: "allowedWithWarning", trustBlocks: "disallowed"}[action], err
	}
	values, err := api.directory.SettingFor(ctx, userID, externalSharing)
	if err != nil {
		return "", err
	}
	switch {
	case values.Word("externalSharingMode") == "DISALLOWED" && values.Flag("allowReceivingExternalFiles"):
		return "incomingOnly", nil
	case values.Word("externalSharingMode") == "DISALLOWED":
		return "disallowed", nil
	case values.Flag("warnForExternalSharing"):
		return "allowedWithWarning", nil
	}
	return "allowed", nil
}

// applyGeneralAccessDefault gives a new item in My Drive the general access
// the maker's unit gives new items: none, or the first target audience they
// are offered, with the link (and finding it by search). A guest is offered
// none.
func (api *API) applyGeneralAccessDefault(ctx context.Context, q querier, person member, id string) error {
	values, err := api.directory.SettingFor(ctx, person.UserID, generalAccessDefault)
	if err != nil {
		return err
	}
	discovery := 0
	switch values.Word("defaultFileAccess") {
	case "PRIMARY_AUDIENCE_WITH_LINK":
	case "PRIMARY_AUDIENCE_WITH_LINK_OR_SEARCH":
		discovery = 1
	default:
		return nil
	}
	offered, err := api.directory.AudiencesFor(ctx, person.UserID, targetAudiences)
	if err != nil || len(offered) == 0 {
		return err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO permissions (id, file_id, type, role, domain, allow_file_discovery, created_time)
		VALUES (?, ?, 'domain', 'reader', ?, ?, ?)`, NewID(), id, offered[0].Domain(person.organizationID), discovery, Now())
	return err
}

// approvalsAllowed says whether the organization lets the person ask for
// approvals on an item: one of the organization's own, a shared drive's
// among them, or one of somebody's outside it, each a setting of its own.
func (api *API) approvalsAllowed(ctx context.Context, userID string, item *file) (bool, error) {
	values, err := api.directory.SettingFor(ctx, userID, approvalsSetting)
	if err != nil {
		return false, err
	}
	outside, err := api.isOutside(ctx, item.Owner.String)
	if err != nil {
		return false, err
	}
	if outside {
		return values.Flag("allowRequestingApprovalsOnOtherFiles"), nil
	}
	return values.Flag("allowApprovalsOnOwnedFiles"), nil
}

// signaturesAllowed says whether the organization lets the person ask for
// electronic signatures; one who is asked to sign always may.
func (api *API) signaturesAllowed(ctx context.Context, userID string) (bool, error) {
	values, err := api.directory.SettingFor(ctx, userID, signaturesSetting)
	if err != nil {
		return false, err
	}
	return values.Flag("allowRequestingSignatures"), nil
}

// takeoutAllowed says whether the organization lets the person export all they
// keep in My Drive at once.
func (api *API) takeoutAllowed(ctx context.Context, userID string) (bool, error) {
	values, err := api.directory.SettingFor(ctx, userID, userTakeout)
	if err != nil {
		return false, err
	}
	return values.Word("takeoutStatus") != "DISABLED", nil
}

// serviceAllows says whether the person has the drive on, and, for a
// request an agent or app makes with a key, whether it lets apps reach the
// drive through the API (Google's Drive SDK setting).
func (api *API) serviceAllows(ctx context.Context, userID string, key bool) error {
	status, err := api.directory.SettingFor(ctx, userID, serviceStatus)
	if err != nil {
		return err
	}
	if !status.On() {
		return forbidden("domainPolicy", "Leafen Drive is turned off for this user.")
	}
	if key {
		sdk, err := api.directory.SettingFor(ctx, userID, driveSDK)
		if err != nil {
			return err
		}
		if !sdk.Flag("enableDriveSdkApiAccess") {
			return forbidden("domainPolicy", "The domain administrators have disabled Drive apps.")
		}
	}
	return nil
}

// editorsMoveIntoSharedDrives says whether the person's setting lets editors move
// files they edit from My Drive into shared drives.
func (api *API) editorsMoveIntoSharedDrives(ctx context.Context, userID string) (bool, error) {
	values, err := api.directory.SettingFor(ctx, userID, sharedDriveMoves)
	if err != nil {
		return false, err
	}
	return values.Flag("allowEditorsToMoveFiles"), nil
}

// limitFor is the storage limit that holds for a shared drive's files, by
// its unit's setting, or a person's, by theirs, and what is used of it;
// limited is false where there is none.
func (api *API) limitFor(ctx context.Context, q querier, driveID, ownerID string) (limit, used int64, limited bool, err error) {
	var values directory.Values
	if driveID != "" {
		// An app's place counts against no one's storage: the disk's room bounds it.
		if app, err := api.appOf(ctx, q, driveID); err != nil || app != "" {
			return 0, 0, false, err
		}
		unit := ""
		if unit, err = driveUnit(ctx, q, driveID); err == nil {
			values, err = api.directory.Setting(ctx, unit, driveStorageLimit)
		}
	} else {
		values, err = api.directory.SettingFor(ctx, ownerID, userStorageLimit)
	}
	if err != nil || !values.Flag("limitEnabled") {
		return 0, 0, false, err
	}
	used, err = usedBy(ctx, q, driveID, ownerID)
	return int64(values.Number("limitBytes")), used, true, err
}

// usedBy is what a shared drive's files take, or a person's in My Drive,
// as the drive keeps it (the usage table).
func usedBy(ctx context.Context, q querier, driveID, ownerID string) (int64, error) {
	owner := ownerID
	if driveID != "" {
		owner = ""
	}
	var used int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE((SELECT bytes FROM usage WHERE owner_id = ? AND drive_id = ?), 0)`, owner, driveID).Scan(&used)
	return used, err
}

// roomFor refuses a write that added bytes past the storage limit of the
// shared drive or the person the item counts against.
func (api *API) roomFor(ctx context.Context, q querier, fileID string, added int64) error {
	if added <= 0 {
		return nil
	}
	var drive, owner sql.NullString
	if err := q.QueryRowContext(ctx, `SELECT drive_id, owner_id FROM files WHERE id = ?`, fileID).Scan(&drive, &owner); err != nil {
		return err
	}
	if !drive.Valid && !owner.Valid {
		return nil
	}
	limit, used, limited, err := api.limitFor(ctx, q, drive.String, owner.String)
	if err != nil || !limited || used <= limit {
		return err
	}
	if drive.Valid {
		return forbidden("storageQuotaExceeded", "The shared drive's storage limit has been reached.")
	}
	return forbidden("storageQuotaExceeded", "The user's Drive storage quota has been exceeded.")
}
