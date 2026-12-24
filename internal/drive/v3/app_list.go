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

func (api *API) appList(ctx context.Context, person member) ([]appWire, error) {
	list := []appWire{}
	app := func(id, name string, more func(*appWire)) {
		one := appWire{Kind: "drive#app", ID: id, Name: name, Installed: true, Authorized: true,
			PrimaryMimeTypes: []string{}, SecondaryMimeTypes: []string{}, PrimaryFileExtensions: []string{}, SecondaryFileExtensions: []string{}, Icons: []appIconWire{}}
		more(&one)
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
		app("leafen-"+editor.kind, editor.name, func(one *appWire) {
			one.ObjectType, one.UseByDefault = editor.object, true
			one.OpenURLTemplate = person.origin + "/office/" + editor.kind + "/d/{ids}/edit"
			one.ProductURL = person.origin + "/office/" + editor.kind
			one.PrimaryMimeTypes, one.PrimaryFileExtensions = texts(editor.types), texts(editor.endings)
		})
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
		app("outside-"+one.ID, one.Name, func(app *appWire) {
			app.SecondaryFileExtensions = texts(one.opens(found))
			app.OpenURLTemplate = person.origin + "/office/outside/" + url.PathEscape(one.ID) + "/d/{ids}/edit"
		})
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

// texts is a list as an answer writes it: [] where there is none.
func texts(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// listApps answers apps.list: those that open the types or endings asked of,
// or all.
func (api *API) listApps(response http.ResponseWriter, request *http.Request, person member) {
	all, err := api.appList(request.Context(), person)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	values := request.URL.Query()
	asked := func(name string) []string {
		return strings.FieldsFunc(strings.ToLower(values.Get(name)), func(letter rune) bool { return letter == ',' || letter == ' ' })
	}
	types, endings := asked("appFilterMimeTypes"), asked("appFilterExtensions")
	opens := func(wanted []string, lists ...[]string) bool {
		for _, list := range lists {
			if slices.ContainsFunc(list, func(value string) bool { return slices.Contains(wanted, strings.ToLower(value)) }) {
				return true
			}
		}
		return false
	}
	items, defaults := []appWire{}, []string{}
	for _, one := range all {
		if len(types)+len(endings) > 0 && !opens(types, one.PrimaryMimeTypes, one.SecondaryMimeTypes) &&
			!opens(endings, one.PrimaryFileExtensions, one.SecondaryFileExtensions) {
			continue
		}
		items = append(items, one)
		if one.UseByDefault {
			defaults = append(defaults, one.ID)
		}
	}
	fields := values.Get("fields")
	if fields == "" {
		fields = "*"
	}
	writeFields(response, fields, appListWire{Kind: "drive#appList", SelfLink: person.origin + Root + "apps", Items: items, DefaultAppIDs: defaults})
}

// getApp answers apps.get.
func (api *API) getApp(response http.ResponseWriter, request *http.Request, person member) {
	all, err := api.appList(request.Context(), person)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	id := request.PathValue("appId")
	for _, one := range all {
		if one.ID == id {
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
