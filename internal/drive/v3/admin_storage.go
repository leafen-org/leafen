package v3

import (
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
const StoragePath = "/drive/admin/leafen/v1/storage"

func (api *API) adminStorageRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle("GET "+StoragePath, api.admin(api.getStorage))
	handle("GET "+StoragePath+"/users", api.admin(api.listStorageUsers))
}

// getStorage answers what all files take, people's and the shared drives'.
func (api *API) getStorage(response http.ResponseWriter, request *http.Request, _ member) {
	var mine, shared int64
	if err := api.store.DB().QueryRowContext(request.Context(), `SELECT COALESCE(SUM(CASE WHEN drive_id = '' THEN bytes END), 0),
		COALESCE(SUM(CASE WHEN drive_id <> '' THEN bytes END), 0) FROM usage`).Scan(&mine, &shared); err != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"usageBytes": mine + shared, "userBytes": mine, "sharedDriveBytes": shared})
}

// userStorage is what one person's My Drive takes.
type userStorage struct {
	UserID string `json:"userId"`
	Name   string `json:"displayName"`
	Email  string `json:"emailAddress"`
	Photo  string `json:"photoLink,omitempty"`
	Usage  int64  `json:"usageBytes"`
	Items  int64  `json:"itemCount"`
	Limit  *int64 `json:"limitBytes,omitempty"`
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
	answer := map[string]any{}
	var users []userStorage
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
			answer["nextPageToken"] = base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(last.Usage, 10) + " " + last.UserID))
		}
	}
	if err == nil {
		err = api.fillStorageUsers(ctx, users)
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	answer["users"] = append([]userStorage{}, users...)
	writeJSON(response, http.StatusOK, answer)
}

// readStorageToken is the last row of the page before, nil for the first page.
func readStorageToken(token string) (*userStorage, bool) {
	if token == "" {
		return nil, true
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return nil, false
	}
	used, user, cut := strings.Cut(string(decoded), " ")
	bytes, err := strconv.ParseInt(used, 10, 64)
	return &userStorage{UserID: user, Usage: bytes}, cut && err == nil && user != ""
}

func (api *API) busiestUsers(ctx context.Context, after *userStorage, most int) ([]userStorage, error) {
	where, args := ``, []any{}
	if after != nil {
		where, args = ` AND (bytes < ? OR (bytes = ? AND owner_id > ?))`, []any{after.Usage, after.Usage, after.UserID}
	}
	return api.readStorage(ctx, `drive_id = '' AND owner_id <> '' AND bytes > 0`+where+` ORDER BY bytes DESC, owner_id LIMIT ?`, append(args, most))
}

func (api *API) storageOf(ctx context.Context, people []string) ([]userStorage, error) {
	args := []any{}
	for _, person := range people {
		args = append(args, person)
	}
	found, err := api.readStorage(ctx, `drive_id = '' AND owner_id IN (?`+strings.Repeat(", ?", len(people)-1)+`)`, args)
	if err != nil {
		return nil, err
	}
	users := []userStorage{}
	for _, person := range people {
		row := userStorage{UserID: person}
		if at := slices.IndexFunc(found, func(each userStorage) bool { return each.UserID == person }); at >= 0 {
			row = found[at]
		}
		users = append(users, row)
	}
	return users, nil
}

func (api *API) readStorage(ctx context.Context, where string, args []any) ([]userStorage, error) {
	rows, err := api.store.DB().QueryContext(ctx, `SELECT owner_id, bytes, items FROM usage WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []userStorage{}
	for rows.Next() {
		row := userStorage{}
		if err := rows.Scan(&row.UserID, &row.Usage, &row.Items); err != nil {
			return nil, err
		}
		users = append(users, row)
	}
	return users, rows.Err()
}

// fillStorageUsers writes who each is and the limit they go by.
func (api *API) fillStorageUsers(ctx context.Context, users []userStorage) error {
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
