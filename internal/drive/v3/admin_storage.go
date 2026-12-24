package v3

import (
	"cmp"
	"context"
	"encoding/base64"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/account"
)

// The admin console's storage: what the organization's files take, and how
// much of it each person's My Drive does, the most first, with the limit
// each goes by. A shared drive's is in the shared drives' own table
// (admin_drives.go).

// StoragePath is where the console reads what the organization's files take.
const StoragePath = storageGetPath

func (api *API) adminStorageRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle(storageGetHTTPMethod+" "+storageGetPath, api.admin(api.getStorage))
	handle(storageUsersHTTPMethod+" "+storageUsersPath, api.admin(api.listStorageUsers))
}

// getStorage answers what all files take, people's and the shared drives', and
// beside them what each installed app's do.
func (api *API) getStorage(response http.ResponseWriter, request *http.Request, person member) {
	var mine, shared int64
	ctx := request.Context()
	if err := api.store.DB().QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN drive_id = '' THEN bytes END), 0),
		COALESCE(SUM(CASE WHEN drive_id <> '' THEN bytes END), 0) FROM usage
		WHERE drive_id NOT IN (SELECT id FROM drives WHERE app_id IS NOT NULL)`).Scan(&mine, &shared); err != nil {
		writeBackendError(response, err)
		return
	}
	apps, all, err := api.appsStorage(ctx, person.UserID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, written(storageUseWire{UsageBytes: mine + shared, UserBytes: mine, SharedDriveBytes: shared, AppBytes: all, Apps: apps}))
}

// appsStorage is what each app keeps in the drive, the most first, by its name
// for a reader, and all of them together. An amount tells nothing of what is
// in it, so an app someone else manages is there as any other (place_handed.go).
func (api *API) appsStorage(ctx context.Context, reader string) (apps []storageAppWire, all int64, err error) {
	uses, err := api.PlaceUses(ctx)
	if err != nil || len(uses) == 0 {
		return nil, 0, err
	}
	rows, err := api.store.DB().QueryContext(ctx, `SELECT app_id, name FROM drives WHERE app_id IS NOT NULL`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var handed map[string]string
	if api.appPeople.Handed != nil {
		// dropped read: the names only
		handed, _ = api.appPeople.Handed(ctx, reader)
	}
	for rows.Next() {
		var app storageAppWire
		if err := rows.Scan(&app.AppID, &app.Name); err != nil {
			return nil, 0, err
		}
		use := uses[app.AppID]
		if app.Usage = use.Bytes + use.TrashBytes; app.Usage == 0 {
			continue
		}
		about := AppAbout{}
		if api.appPeople.About != nil {
			about = api.appPeople.About(ctx, app.AppID, reader)
		}
		// One that is removed goes by what the server calls one passed on, or by the name its place has.
		app.Name = cmp.Or(about.Name, handed[app.AppID], app.Name)
		apps, all = append(apps, app), all+app.Usage
	}
	slices.SortFunc(apps, func(one, other storageAppWire) int {
		return cmp.Or(cmp.Compare(other.Usage, one.Usage), strings.Compare(one.Name, other.Name))
	})
	return apps, all, rows.Err()
}

// most people a page of the list holds, and what it holds when none is asked.
const (
	mostStorageUsers  = 200
	usualStorageUsers = 50
)

// listStorageUsers answers people by what their files take, the most first,
// as many as maxResults at a time; or only the people each userId names, in
// the order asked, one who keeps no files with nothing used.
func (api *API) listStorageUsers(response http.ResponseWriter, request *http.Request, _ member) {
	ctx, query := request.Context(), request.URL.Query()
	answer := storageUserListWire{}
	var users []storageUserWire
	var err error
	if named := query["userId"]; len(named) > 0 {
		if len(named) > mostStorageUsers {
			writeInvalid(response, "No more than "+strconv.Itoa(mostStorageUsers)+" people at a time.")
			return
		}
		users, err = api.storageOf(ctx, named)
	} else {
		size := usualStorageUsers
		if given := query.Get("maxResults"); given != "" {
			if size, err = strconv.Atoi(given); err != nil || size < 1 {
				writeInvalid(response, "Invalid value for maxResults: "+given)
				return
			}
			size = min(size, mostStorageUsers)
		}
		after, read := readStorageToken(query.Get("pageToken"))
		if !read {
			writeInvalid(response, "Invalid Input: pageToken")
			return
		}
		users, err = api.busiestUsers(ctx, after, size+1)
		if len(users) > size {
			users = users[:size]
			last := users[size-1]
			answer.NextPageToken = base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(last.Usage, 10) + " " + last.UserID))
		}
	}
	if err == nil {
		err = api.fillStorageUsers(ctx, users)
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	answer.Users = append([]storageUserWire{}, users...)
	// Written field by field in the records' order, as it always was.
	writeJSON(response, http.StatusOK, answer)
}

// readStorageToken is the last row of the page before, nil for the first page.
func readStorageToken(token string) (*storageUserWire, bool) {
	if token == "" {
		return nil, true
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return nil, false
	}
	used, user, cut := strings.Cut(string(decoded), " ")
	bytes, err := strconv.ParseInt(used, 10, 64)
	return &storageUserWire{UserID: user, Usage: bytes}, cut && err == nil && user != ""
}

func (api *API) busiestUsers(ctx context.Context, after *storageUserWire, most int) ([]storageUserWire, error) {
	where, args := ``, []any{}
	if after != nil {
		where, args = ` AND (bytes < ? OR (bytes = ? AND owner_id > ?))`, []any{after.Usage, after.Usage, after.UserID}
	}
	return api.readStorage(ctx, `drive_id = '' AND owner_id <> '' AND bytes > 0`+where+` ORDER BY bytes DESC, owner_id LIMIT ?`, append(args, most))
}

func (api *API) storageOf(ctx context.Context, people []string) ([]storageUserWire, error) {
	args := []any{}
	for _, person := range people {
		args = append(args, person)
	}
	found, err := api.readStorage(ctx, `drive_id = '' AND owner_id IN (?`+strings.Repeat(", ?", len(people)-1)+`)`, args)
	if err != nil {
		return nil, err
	}
	users := []storageUserWire{}
	for _, person := range people {
		row := storageUserWire{UserID: person}
		if at := slices.IndexFunc(found, func(each storageUserWire) bool { return each.UserID == person }); at >= 0 {
			row = found[at]
		}
		users = append(users, row)
	}
	return users, nil
}

func (api *API) readStorage(ctx context.Context, where string, args []any) ([]storageUserWire, error) {
	rows, err := api.store.DB().QueryContext(ctx, `SELECT owner_id, bytes, items FROM usage WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []storageUserWire{}
	for rows.Next() {
		row := storageUserWire{}
		if err := rows.Scan(&row.UserID, &row.Usage, &row.Items); err != nil {
			return nil, err
		}
		users = append(users, row)
	}
	return users, rows.Err()
}

// fillStorageUsers writes who each is and the limit they go by.
func (api *API) fillStorageUsers(ctx context.Context, users []storageUserWire) error {
	if len(users) == 0 {
		return nil
	}
	ids := []string{}
	for _, user := range users {
		ids = append(ids, user.UserID)
	}
	known := map[string]account.Account{}
	if api.checks.Accounts != nil {
		people, err := api.checks.Accounts(ctx, account.AccountsWanted{IDs: ids, Most: len(ids)})
		if err != nil {
			return err
		}
		for _, person := range people {
			known[person.UserID] = person
		}
	}
	for at := range users {
		person := known[users[at].UserID]
		users[at].Name, users[at].Email, users[at].Photo = person.Name, person.Email, person.Photo
		values, err := api.directory.SettingFor(ctx, users[at].UserID, userStorageLimit)
		if err != nil {
			return err
		}
		if values.Flag("limitEnabled") {
			limit := int64(values.Number("limitBytes"))
			users[at].Limit = &limit
		}
	}
	return nil
}
