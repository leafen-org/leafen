package drive

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"leafen.org/leafen/internal/agenttools"
	"leafen.org/leafen/internal/drive/v3"
)

// appTools are the apps a person opens files with — Leafen's editors, the
// organization's outside editors and the apps installed on the server that
// open or make files in the drive (v3/installed_apps.go) —, and, for the
// administrator, the installed apps whose reach into the drive the API
// controls set (the setting drive_and_docs.app_access).
func appTools() []agenttools.Tool {
	return []agenttools.Tool{
		{
			Name: "drive-list-apps", Title: "List the apps files open with", Reads: true,
			Description: "Lists the apps the person opens files with in Leafen Drive, as Google's apps.list: Leafen's editors, the " +
				"organization's outside editors and the apps installed on the server that open or make files (id `app:…`), each with " +
				"the file types and endings it opens, whether the person connected it (authorized) and uses it by default " +
				"(useByDefault — set with drive-update-settings' defaultApps). Give a type or an ending to list those that open it.",
			Input: schema(map[string]any{
				"mimeType":      text("Only the apps that open files of this MIME type."),
				"fileExtension": text("Only the apps that open files with this ending, such as `pdf`."),
			}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ MimeType, FileExtension string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				query := url.Values{}
				if in.MimeType != "" {
					query.Set("appFilterMimeTypes", in.MimeType)
				}
				if in.FileExtension != "" {
					query.Set("appFilterExtensions", in.FileExtension)
				}
				return toolRequest(ctx, http.MethodGet, v3.Root+"apps", query, nil, "")
			},
		},
	}
}

// installedAppAdminTools are the administrator's.
func installedAppAdminTools() []agenttools.Tool {
	return []agenttools.Tool{
		{
			Name: "drive-admin-list-installed-apps", Title: "List the installed apps that use the drive", Reads: true,
			Description: "Lists the apps installed on the server that use Leafen Drive, for the server's administrator: each app's id " +
				"(`app:…`), name, what it asks to do in the drive (read, or change too) and whether it opens files. Whether each reaches " +
				"the drive is the API controls' setting drive_and_docs.app_access on an org unit or group (drive-admin-set-setting): " +
				"driveAccess UNRESTRICTED (trusted and limited apps reach it) or RESTRICTED (trusted ones alone), and the lists " +
				"trustedApps and blockedApps of app ids; an app in neither is limited. Installing apps and who may use them is the " +
				"server's administration, not the drive's.",
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return toolRequest(ctx, http.MethodGet, v3.InstalledAppsPath, nil, nil, "")
			},
		},
	}
}
