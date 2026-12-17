package v3

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// The apps a person opens and makes files with, as Google's apps resource
// lists those added to a drive: Leafen's own editors, for someone who has
// their package, the outside editors the organization gave its people, and
// the apps installed on the server that open or make files in the drive
// (installed_apps.go). The server's administrator installs apps, so the list
// is what there is to open a file with and no marketplace.

// editorApp is one of Leafen's editors as an app. Each is the office's, and
// called so, as a page's file names what it opens in (the office's file
// openers), whatever app its package once was; its object type says which
// kind of file it makes.
type editorApp struct {
	kind, name, object, pack string
	types, endings           []string
}

var editorApps = []editorApp{
	{"document", "Office", "Document", "office", []string{"application/vnd.openxmlformats-officedocument.wordprocessingml.document"}, []string{"docx"}},
	{"spreadsheets", "Office", "Spreadsheet", "office", []string{"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"}, []string{"xlsx"}},
	{"presentation", "Office", "Presentation", "office", []string{"application/vnd.openxmlformats-officedocument.presentationml.presentation"}, []string{"pptx"}},
	{"hwp", "Office", "Hangul document", "hwp", []string{"application/x-hwp", "application/hwp+zip", "application/haansofthwp",
		"application/vnd.hancom.hwp", "application/vnd.hancom.hwpx"}, []string{"hwp", "hwpx"}},
}

// UseEditors hands the API the question whether a person has the editors of
// a package ("office", "hwp").
func (api *API) UseEditors(has func(ctx context.Context, userID, pack string) (bool, error)) {
	api.hasEditors = has
}

// officeAnswers says whether the office's editors answer for a person: not
// where the server has the office off.
func (api *API) officeAnswers(ctx context.Context, userID string) (bool, error) {
	if api.hasEditors == nil {
		return false, nil
	}
	return api.hasEditors(ctx, userID, "office")
}

func (api *API) appList(ctx context.Context, person member) ([]map[string]any, error) {
	list := []map[string]any{}
	app := func(id, name string, more map[string]any) {
		one := map[string]any{"kind": "drive#app", "id": id, "name": name, "installed": true, "authorized": true, "hasDriveWideScope": false,
			"supportsCreate": false, "supportsImport": false, "supportsMultiOpen": false, "supportsOfflineCreate": false, "useByDefault": false,
			"primaryMimeTypes": []any{}, "secondaryMimeTypes": []any{}, "primaryFileExtensions": []any{}, "secondaryFileExtensions": []any{}, "icons": []any{}}
		for field, value := range more {
			one[field] = value
		}
		list = append(list, one)
	}
	for _, editor := range editorApps {
		if api.hasEditors == nil {
			break
		}
		has, err := api.hasEditors(ctx, person.UserID, editor.pack)
		if err != nil {
			return nil, err
		}
		if !has {
			continue
		}
		app("leafen-"+editor.kind, editor.name, map[string]any{"objectType": editor.object, "useByDefault": true,
			"openUrlTemplate":  person.origin + "/office/" + editor.kind + "/d/{ids}/edit",
			"productUrl":       person.origin + "/office/" + editor.kind,
			"primaryMimeTypes": texts(editor.types), "primaryFileExtensions": texts(editor.endings)})
	}
	// The editors outside Leafen open under the office's path too: they are
	// there while the office's own are, which a server turns off with it.
	outside := []outsideEditor{}
	if office, err := api.officeAnswers(ctx, person.UserID); err != nil {
		return nil, err
	} else if office {
		if outside, err = api.outsideEditors(ctx, api.store.DB()); err != nil {
			return nil, err
		}
	}
	for _, one := range outside {
		found, _ := api.discovery(ctx, one.Address, false)
		app("outside-"+one.ID, one.Name, map[string]any{"secondaryFileExtensions": texts(one.opens(found)),
			"openUrlTemplate": person.origin + "/office/outside/" + url.PathEscape(one.ID) + "/d/{ids}/edit"})
	}
	// The apps installed on the server that the person may use and their
	// unit lets reach the drive: authorized once they let one use it.
	installed, err := api.installedFor(ctx, person.UserID)
	if err != nil || len(installed) == 0 {
		return list, err
	}
	defaults, err := api.defaultAppsOf(ctx, api.store.DB(), person.UserID)
	if err != nil {
		return nil, err
	}
	for _, one := range installed {
		list = append(list, installedResource(person.origin, person.UserID, one, one.Allowed && slices.Contains(defaults, one.ID)))
	}
	return list, nil
}

func texts(list []string) []any {
	all := make([]any, len(list))
	for at, text := range list {
		all[at] = text
	}
	return all
}

// listApps answers apps.list: those that open the types or endings asked of,
// or all.
func (api *API) listApps(response http.ResponseWriter, request *http.Request, person member) {
	all, err := api.appList(request.Context(), person)
	if err != nil {
		writeBackendError(response)
		return
	}
	values := request.URL.Query()
	asked := func(name string) []string {
		return strings.FieldsFunc(strings.ToLower(values.Get(name)), func(letter rune) bool { return letter == ',' || letter == ' ' })
	}
	types, endings := asked("appFilterMimeTypes"), asked("appFilterExtensions")
	opens := func(one map[string]any, field string, wanted []string) bool {
		for _, kind := range []string{"primary", "secondary"} {
			list, _ := one[kind+field].([]any)
			if slices.ContainsFunc(list, func(value any) bool { return slices.Contains(wanted, strings.ToLower(value.(string))) }) {
				return true
			}
		}
		return false
	}
	items, defaults := []any{}, []any{}
	for _, one := range all {
		if len(types)+len(endings) > 0 && !opens(one, "MimeTypes", types) && !opens(one, "FileExtensions", endings) {
			continue
		}
		items = append(items, one)
		if one["useByDefault"] == true {
			defaults = append(defaults, one["id"])
		}
	}
	fields := values.Get("fields")
	if fields == "" {
		fields = "*"
	}
	writeFields(response, fields, map[string]any{"kind": "drive#appList", "selfLink": person.origin + Root + "apps", "items": items, "defaultAppIds": defaults})
}

// getApp answers apps.get.
func (api *API) getApp(response http.ResponseWriter, request *http.Request, person member) {
	all, err := api.appList(request.Context(), person)
	if err != nil {
		writeBackendError(response)
		return
	}
	id := request.PathValue("appId")
	for _, one := range all {
		if one["id"] == id {
			fields := request.URL.Query().Get("fields")
			if fields == "" {
				fields = "*"
			}
			writeFields(response, fields, one)
			return
		}
	}
	writeError(response, http.StatusNotFound, "notFound", "App not found: "+id)
}
