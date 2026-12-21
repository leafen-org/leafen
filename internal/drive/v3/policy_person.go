package v3

import (
	"context"

	"leafen.org/leafen/internal/directory"
)

// What the organization lets one person do in the drive's screens, beside
// what they choose for themselves (settings.go): making and uploading files,
// the people suggested as they share, the mark on what is from outside,
// keeping files on their device, and taking all their files back to a time. The screens read it with the person's own
// settings, under organization; what the server does itself — making a file,
// suggesting people — it refuses or leaves out by the same.

// Settings types of these. Google's policies name only the mark's; the
// others are named as they would be.
const (
	fileCreation         = "drive_and_docs.file_creation"
	sharingSuggestions   = "drive_and_docs.sharing_suggestions"
	externalFileWarning  = "drive_and_docs.external_file_warning"
	offlineAccessSetting = "drive_and_docs.offline"
	fileRestoration      = "drive_and_docs.file_restoration"
)

// personSettings are their settings, as a new Google Workspace has them.
func personSettings() []directory.Setting {
	return []directory.Setting{
		{Type: fileCreation, Defaults: directory.Values{"allowCreatingAndUploadingFiles": true, "allowCreatingDocuments": true}},
		{Type: sharingSuggestions, Defaults: directory.Values{"enableSharingSuggestions": true}},
		{Type: externalFileWarning, Defaults: directory.Values{"highlightingEnabled": true}},
		{Type: offlineAccessSetting, Defaults: directory.Values{"allowOfflineAccess": true}},
		{Type: fileRestoration, Defaults: directory.Values{"allowVersionRestore": true}},
		defaultClassificationSetting(),
		{Type: viewHistory, Defaults: directory.Values{"viewHistory": "ON", "viewHistoryAccess": "ON"},
			Words: map[string][]string{"viewHistory": {"ON", "OFF"}, "viewHistoryAccess": {"ON", "OFF"}}},
	}
}

// organizationLets is what the organization lets a person do, as the
// settings' organization writes it.
func (api *API) organizationLets(ctx context.Context, userID string) (organizationLetsWire, error) {
	var lets organizationLetsWire
	making, err := api.directory.SettingFor(ctx, userID, fileCreation)
	if err != nil {
		return lets, err
	}
	lets.CreateFiles = making.Flag("allowCreatingAndUploadingFiles")
	// A new document is a file too.
	lets.CreateDocuments = making.Flag("allowCreatingAndUploadingFiles") && making.Flag("allowCreatingDocuments")
	for setting, let := range map[[2]string]*bool{
		{sharingSuggestions, "enableSharingSuggestions"}: &lets.SharingSuggestions,
		{externalFileWarning, "highlightingEnabled"}:     &lets.HighlightExternalFiles,
		{offlineAccessSetting, "allowOfflineAccess"}:     &lets.Offline,
		{fileRestoration, "allowVersionRestore"}:         &lets.RestoreVersions,
	} {
		values, err := api.directory.SettingFor(ctx, userID, setting[0])
		if err != nil {
			return lets, err
		}
		*let = values.Flag(setting[1])
	}
	views, err := api.directory.SettingFor(ctx, userID, viewHistory)
	if err != nil {
		return lets, err
	}
	lets.ViewHistory = viewsShow(views)
	if lets.Name, err = api.directory.OrganizationName(ctx, userID); err != nil {
		return lets, err
	}
	offered, err := api.directory.AudiencesFor(ctx, userID, targetAudiences)
	if err != nil {
		return lets, err
	}
	lets.TargetAudiences, err = api.audiencesShown(ctx, offered)
	return lets, err
}

// audiencesShown are target audiences as the settings write them, the first
// the one general access is given to by default: each with the domain a
// permission names it by.
func (api *API) audiencesShown(ctx context.Context, audiences []directory.TargetAudience) ([]targetAudienceWire, error) {
	organization, err := api.directory.Organization(ctx)
	if err != nil {
		return nil, err
	}
	shown := []targetAudienceWire{}
	for _, audience := range audiences {
		shown = append(shown, targetAudienceWire{ID: audience.ID, Name: audience.Name, Description: audience.Description,
			Domain: audience.Domain(organization.ID), Everyone: audience.ID == directory.Everyone})
	}
	return shown, nil
}

// suggestsPeople says whether the organization has people suggested to a
// person before they type anyone's name.
func (api *API) suggestsPeople(ctx context.Context, userID string) (bool, error) {
	values, err := api.directory.SettingFor(ctx, userID, sharingSuggestions)
	return values.Flag("enableSharingSuggestions"), err
}

// mayMakeFiles refuses a person whom the organization doesn't let make or
// upload files; moving, editing and sharing the ones there are, and making
// folders and shortcuts, stay theirs.
func (api *API) mayMakeFiles(ctx context.Context, userID string) error {
	values, err := api.directory.SettingFor(ctx, userID, fileCreation)
	if err != nil {
		return err
	}
	if !values.Flag("allowCreatingAndUploadingFiles") {
		return forbidden("fileCreationDisabled", "The organization's administrator has turned off making and uploading files for this user.")
	}
	return nil
}

// MayUseOffline says whether the organization lets a person keep files on
// their device to open without the server.
func (api *API) MayUseOffline(ctx context.Context, userID string) (bool, error) {
	values, err := api.directory.SettingFor(ctx, userID, offlineAccessSetting)
	return values.Flag("allowOfflineAccess"), err
}
