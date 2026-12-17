package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/drive/wopi"
)

// Editors outside Leafen that a person opens a file in: the server of one —
// Collabora Online and others that speak WOPI —, which the company runs and
// an administrator adds here, for the kinds of files they choose. Files open
// in Leafen's own editors all the same; these are offered beside them, under
// Open with. The outside server reaches a file as any WOPI editor does
// (wopi.Files), with a token for that file and that person.

// outsideKinds are the endings of each kind of file an outside editor is given.
var outsideKinds = map[string][]string{
	"document":     {"docx", "doc", "odt", "rtf", "docm", "dotx"},
	"spreadsheets": {"xlsx", "xls", "ods", "csv", "xlsm", "xltx"},
	"presentation": {"pptx", "ppt", "odp", "pptm", "potx", "ppsx"},
	"hwp":          {"hwpx", "hwp"},
}

// discoveryKept is how long what an editor's server said it opens is gone
// by; asked again before that when it couldn't be read.
const (
	discoveryKept  = time.Hour
	discoveryAgain = time.Minute
	// discoveryAtOpening is how long a person opening a file waits for it.
	discoveryAtOpening = 5 * time.Second
)

type outsideEditor struct {
	ID, Name, Address, ServerAddress string
	Kinds                            []string
}

type discovered struct {
	found *wopi.Discovery
	err   error
	at    time.Time
}

// discoveries is what each editor's server said last, by its address.
type discoveries struct {
	mutex sync.Mutex
	kept  map[string]discovered
}

func (api *API) discovery(ctx context.Context, address string, anew bool) (*wopi.Discovery, error) {
	api.outside.mutex.Lock()
	last, there := api.outside.kept[address]
	api.outside.mutex.Unlock()
	life := discoveryKept
	if last.err != nil {
		life = discoveryAgain
	}
	if there && !anew && time.Since(last.at) < life {
		return last.found, last.err
	}
	found, err := wopi.Discover(ctx, address)
	if err != nil && last.found != nil {
		// Away a moment, it opens what it opened.
		found = last.found
	}
	api.outside.mutex.Lock()
	if api.outside.kept == nil {
		api.outside.kept = map[string]discovered{}
	}
	api.outside.kept[address] = discovered{found, err, time.Now()}
	api.outside.mutex.Unlock()
	if found != nil && !anew {
		return found, nil
	}
	return found, err
}

func (api *API) outsideEditors(ctx context.Context, q querier) ([]outsideEditor, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, name, address, server_address, kinds FROM outside_editors ORDER BY created_time, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []outsideEditor
	for rows.Next() {
		var one outsideEditor
		var kinds string
		if err := rows.Scan(&one.ID, &one.Name, &one.Address, &one.ServerAddress, &kinds); err != nil {
			return nil, err
		}
		one.Kinds = strings.Split(kinds, ",")
		list = append(list, one)
	}
	return list, rows.Err()
}

// opens is the endings an editor is offered for: those of its kinds its server has a page for.
func (one outsideEditor) opens(found *wopi.Discovery) []string {
	endings := []string{}
	if found == nil {
		return endings
	}
	for _, kind := range one.Kinds {
		for _, ending := range outsideKinds[kind] {
			if found.Opens(ending) {
				endings = append(endings, ending)
			}
		}
	}
	return endings
}

func (api *API) outsideResource(ctx context.Context, one outsideEditor, administrator, anew bool) map[string]any {
	found, err := api.discovery(ctx, one.Address, anew)
	answer := map[string]any{"kind": "drive#outsideEditor", "id": one.ID, "name": one.Name, "fileExtensions": one.opens(found)}
	if administrator {
		answer["address"], answer["serverAddress"], answer["kinds"], answer["reachable"] = one.Address, one.ServerAddress, one.Kinds, err == nil
		if err != nil {
			answer["problem"] = err.Error()
		}
	}
	return answer
}

// listOutsideEditors answers the outside editors: to anyone, what each is
// called and which files it opens; to an administrator, its server and
// whether it answers too.
func (api *API) listOutsideEditors(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	list, err := api.outsideEditors(ctx, api.store.DB())
	if err != nil {
		writeBackendError(response)
		return
	}
	administrator := false
	if api.checks.Administrator != nil {
		if administrator, err = api.checks.Administrator(ctx, person.UserID); err != nil {
			writeBackendError(response)
			return
		}
	}
	anew := administrator && request.URL.Query().Get("check") == "true"
	answers := make([]any, len(list))
	var asked sync.WaitGroup
	for at, one := range list {
		asked.Go(func() { answers[at] = api.outsideResource(ctx, one, administrator, anew) })
	}
	asked.Wait()
	writeFields(response, "*", map[string]any{"kind": "drive#outsideEditorList", "outsideEditors": answers})
}

type outsideInput struct {
	Name          *string   `json:"name"`
	Address       *string   `json:"address"`
	ServerAddress *string   `json:"serverAddress"`
	Kinds         *[]string `json:"kinds"`
}

// take reads what an administrator gives of an editor into it.
func (wanted outsideInput) take(one *outsideEditor) error {
	if wanted.Name != nil {
		one.Name = strings.TrimSpace(*wanted.Name)
	}
	if wanted.Kinds != nil {
		one.Kinds = *wanted.Kinds
	}
	var err error
	if wanted.Address != nil {
		if one.Address, err = wopi.EditorAddress(*wanted.Address); err != nil {
			return invalid("Invalid value for address: " + err.Error() + ".")
		}
	}
	if wanted.ServerAddress != nil {
		one.ServerAddress = ""
		if strings.TrimSpace(*wanted.ServerAddress) != "" {
			if one.ServerAddress, err = wopi.EditorAddress(*wanted.ServerAddress); err != nil {
				return invalid("Invalid value for serverAddress: it is this server's address as the editor's server reaches it, such as https://leafen.example.com.")
			}
		}
	}
	if one.Name == "" || len([]rune(one.Name)) > 100 {
		return invalid("An editor needs a name of up to 100 characters.")
	}
	if len(one.Kinds) == 0 || slices.ContainsFunc(one.Kinds, func(kind string) bool { return outsideKinds[kind] == nil }) {
		return invalid("An editor needs the kinds of files it opens: document, spreadsheets, presentation or hwp.")
	}
	if one.Address == "" {
		return invalid("An editor needs its server's address.")
	}
	return nil
}

// createOutsideEditor and updateOutsideEditor keep an editor only once its
// server has said what it opens.
func (api *API) createOutsideEditor(response http.ResponseWriter, request *http.Request, _ member) {
	one := outsideEditor{ID: NewID()}
	api.keepOutsideEditor(response, request, one, "CREATE_OUTSIDE_EDITOR", `INSERT INTO outside_editors (name, address, server_address, kinds, id, created_time) VALUES (?, ?, ?, ?, ?, ?)`, Now())
}

func (api *API) updateOutsideEditor(response http.ResponseWriter, request *http.Request, _ member) {
	one, err := api.outsideEditor(request.Context(), request.PathValue("editorId"))
	if err != nil {
		writeFailure(response, err)
		return
	}
	api.keepOutsideEditor(response, request, one, "CHANGE_OUTSIDE_EDITOR", `UPDATE outside_editors SET name = ?, address = ?, server_address = ?, kinds = ? WHERE id = ?`)
}

func (api *API) keepOutsideEditor(response http.ResponseWriter, request *http.Request, one outsideEditor, act, statement string, more ...any) {
	var wanted outsideInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if err := wanted.take(&one); err != nil {
		writeFailure(response, err)
		return
	}
	ctx := request.Context()
	if _, err := api.discovery(ctx, one.Address, true); err != nil {
		writeFailure(response, invalid("The editor's server didn't say what it opens at "+one.Address+"/hosting/discovery: "+err.Error()+"."))
		return
	}
	values := append([]any{one.Name, one.Address, one.ServerAddress, strings.Join(one.Kinds, ","), one.ID}, more...)
	if _, err := api.store.DB().ExecContext(ctx, statement, values...); err != nil {
		writeBackendError(response)
		return
	}
	api.tellLog(ctx, act, "EDITOR_NAME", one.Name, "NEW_VALUE", one.Address)
	writeFields(response, "*", api.outsideResource(ctx, one, true, false))
}

// deleteOutsideEditor takes an editor away, and with it the way its server
// had to the files open in it.
func (api *API) deleteOutsideEditor(response http.ResponseWriter, request *http.Request, _ member) {
	ctx, id := request.Context(), request.PathValue("editorId")
	one, err := api.outsideEditor(ctx, id)
	if err != nil {
		writeFailure(response, err)
		return
	}
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response)
		return
	}
	defer tx.Rollback()
	for _, statement := range []string{`DELETE FROM outside_editors WHERE id = ?`, `DELETE FROM editor_tokens WHERE outside = ?`, `DELETE FROM editor_locks WHERE outside = ?`} {
		if _, err := tx.ExecContext(ctx, statement, id); err != nil {
			writeBackendError(response)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response)
		return
	}
	api.tellLog(ctx, "DELETE_OUTSIDE_EDITOR", "EDITOR_NAME", one.Name)
	response.WriteHeader(http.StatusNoContent)
}

func (api *API) outsideEditor(ctx context.Context, id string) (outsideEditor, error) {
	list, err := api.outsideEditors(ctx, api.store.DB())
	if err != nil {
		return outsideEditor{}, err
	}
	for _, one := range list {
		if one.ID == id {
			return one, nil
		}
	}
	return outsideEditor{}, &apiError{status: http.StatusNotFound, reason: "notFound", message: "There is no outside editor " + id + "."}
}

// outsidePage is the page of an outside editor a file opens at. The editor's
// server is asked anew what it opens: one that is away says so here, not as
// an empty page.
func (api *API) outsidePage(ctx context.Context, id string, item *file, write bool, origin, language string) (string, error) {
	one, err := api.outsideEditor(ctx, id)
	if err != nil {
		return "", err
	}
	asked, stop := context.WithTimeout(ctx, discoveryAtOpening)
	defer stop()
	found, err := api.discovery(asked, one.Address, true)
	if err != nil {
		return "", &apiError{status: http.StatusBadGateway, reason: "backendError", message: one.Name + " doesn't answer at " + one.Address + "."}
	}
	ending := strings.ToLower(strings.TrimPrefix(path.Ext(item.Name), "."))
	if slices.Contains(one.opens(found), ending) {
		if page, ok := found.Page(ending, write, one.reaches(origin)+wopi.Root+"files/"+item.ID, language); ok {
			return page, nil
		}
	}
	return "", forbidden("fileNotEditable", one.Name+" doesn't open this kind of file.")
}

// reaches is the address the editor's server has this one at: its own, where
// the administrator gave one, else the people's.
func (one outsideEditor) reaches(origin string) string {
	if one.ServerAddress != "" {
		return one.ServerAddress
	}
	return origin
}

// outsideSource is the address the server of the outside editor a token was given to has this one at.
func (api *API) outsideSource(ctx context.Context, of tokenOf) (string, error) {
	one, err := api.outsideEditor(ctx, of.outside)
	if err != nil {
		return "", err
	}
	return one.reaches(of.origin), nil
}

// outsideEditorPage is the page a file is open at in an outside editor.
func outsideEditorPage(editorID, fileID string) string {
	return "/office/outside/" + editorID + "/d/" + fileID + "/edit"
}

// tokenGivenTo is whom an editor's token was given to.
func (api *API) tokenGivenTo(ctx context.Context, q querier, token string) (tokenOf, error) {
	var of tokenOf
	err := q.QueryRowContext(ctx, `SELECT outside, origin, sign_in FROM editor_tokens WHERE token_hash = ?`, hashToken(token)).Scan(&of.outside, &of.origin, &of.signIn)
	if errors.Is(err, sql.ErrNoRows) {
		return tokenOf{}, wopi.ErrToken
	}
	return of, err
}
