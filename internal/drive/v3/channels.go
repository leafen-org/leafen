package v3

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Google's push notifications: a client gives an address of its own, a
// channel, and is told there as a file it watches changes (files.watch), or
// anything it may see does (changes.watch), until the channel ends or it
// stops it (channels.stop) — or until the sign-in or the connection it was
// made by ends: what is taken back tells no one more. A message says only that something changed, and
// for a file what kind of thing: the client reads the rest through the API,
// with its own key. Which messages go when is in channels_tell.go.

// channelMost and channelUsual are how long a channel of each kind lasts at
// most and when the client doesn't say, as Google's.
const (
	channelUsual       = time.Hour
	channelMostFile    = 24 * time.Hour
	channelMostChanges = 7 * 24 * time.Hour
	// channelChanges is the resource of a channel for changes.
	channelChanges = "changes"
	// channelsMost is how many channels a person has open at once. Google
	// names no number; each is looked at after every change to the drive.
	channelsMost = 1000
)

// channelName is an ID a client gives a channel: a UUID, or the like.
var channelName = regexp.MustCompile(`^[A-Za-z0-9_+/=.~-]{1,64}$`)

// channelInput is a channel as a client writes it.
type channelInput struct {
	ID         string            `json:"id"`
	Type       string            `json:"type"`
	Address    string            `json:"address"`
	Token      string            `json:"token"`
	Expiration json.RawMessage   `json:"expiration"`
	ResourceID string            `json:"resourceId"`
	Params     map[string]string `json:"params"`
}

// watchFile answers files.watch.
func (api *API) watchFile(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	item, role, err := api.find(request.Context(), api.store.DB(), person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	held, err := api.stateOf(request.Context(), person, item, role)
	if err != nil {
		writeBackendError(response)
		return
	}
	api.watch(response, request, person, item.ID, Root+"files/"+url.PathEscape(item.ID)+"?alt=json", "", held, channelMostFile)
}

// watchChanges answers changes.watch: the same parameters as the list's.
func (api *API) watchChanges(response http.ResponseWriter, request *http.Request, person member) {
	values := request.URL.Query()
	if from, err := strconv.ParseInt(values.Get("pageToken"), 10, 64); err != nil || from < 1 {
		writeError(response, http.StatusBadRequest, "required", "Required parameter: pageToken")
		return
	}
	wanted, err := api.changesWanted(request.Context(), person, values)
	if err != nil {
		writeFailure(response, err)
		return
	}
	asked, _ := json.Marshal(wanted)
	values.Del("access_token")
	api.watch(response, request, person, channelChanges, Root+"changes?"+values.Encode(), string(asked), "", channelMostChanges)
}

func (api *API) watch(response http.ResponseWriter, request *http.Request, person member, resource, uri, query, held string, most time.Duration) {
	if api.outsideClient == nil {
		writeError(response, http.StatusServiceUnavailable, "backendError", "This server sends no notifications.")
		return
	}
	var wanted channelInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	now := time.Now()
	until, err := wanted.until(now, most)
	if err == nil {
		err = wanted.sound()
	}
	if err != nil {
		writeFailure(response, err)
		return
	}
	seen, err := api.nextChange(request.Context())
	if err != nil {
		writeBackendError(response)
		return
	}
	// The same thing watched by the same person is the same resource.
	sum := sha256.Sum256([]byte(person.UserID + "\n" + resource + "\n" + query))
	resourceID := hex.EncodeToString(sum[:15])
	origin := person.origin
	// One of the same name, ended or not, is no more than it was.
	var open int
	if err := api.store.DB().QueryRowContext(request.Context(), `SELECT COUNT(*) FROM channels WHERE user_id = ? AND id <> ? AND until > ?`,
		person.UserID, wanted.ID, now.UnixMilli()).Scan(&open); err != nil {
		writeBackendError(response)
		return
	}
	if open >= channelsMost {
		writeFailure(response, &apiError{status: http.StatusForbidden, reason: "rateLimitExceeded",
			message: fmt.Sprintf("Rate Limit Exceeded: a person has at most %d notification channels open. Stop some, or let them end.", channelsMost)})
		return
	}
	made, err := api.store.DB().ExecContext(request.Context(), `INSERT INTO channels (user_id, id, resource_id, resource, resource_uri, query, address,
		token, until, seen, held, waiting, due, created_time, sign_in) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, id) DO UPDATE SET resource_id = excluded.resource_id, resource = excluded.resource, resource_uri = excluded.resource_uri,
			query = excluded.query, address = excluded.address, token = excluded.token, until = excluded.until, seen = excluded.seen, held = excluded.held,
			number = 0, waiting = excluded.waiting, due = excluded.due, tries = 0, created_time = excluded.created_time, sign_in = excluded.sign_in
		WHERE channels.until <= ?`,
		person.UserID, wanted.ID, resourceID, resource, origin+uri, query, wanted.Address, wanted.Token, until.UnixMilli(), seen-1, held,
		channelMessage{State: "sync"}.text(), now.UnixMilli(), Now(), signInOf(person), now.UnixMilli())
	if err != nil {
		writeBackendError(response)
		return
	}
	if kept, err := made.RowsAffected(); err != nil || kept == 0 {
		writeError(response, http.StatusBadRequest, "channelIdNotUnique", "Channel id not unique")
		return
	}
	api.tellSoon()
	answer := map[string]any{"kind": "api#channel", "id": wanted.ID, "resourceId": resourceID, "resourceUri": origin + uri,
		"expiration": strconv.FormatInt(until.UnixMilli(), 10)}
	if wanted.Token != "" {
		answer["token"] = wanted.Token
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "*"
	}
	writeFields(response, fields, answer)
}

// sound refuses a channel that names no address the server may call.
func (wanted channelInput) sound() error {
	switch {
	case wanted.ID == "":
		return &apiError{status: http.StatusBadRequest, reason: "required", message: "Required"}
	case !channelName.MatchString(wanted.ID):
		return invalid("Channel id is at most 64 letters, digits and -_+/=.~.")
	case wanted.Type != "web_hook" && wanted.Type != "webhook":
		return &apiError{status: http.StatusBadRequest, reason: "channelUnknown", message: "Unknown channel type"}
	case len(wanted.Token) > 256 || strings.ContainsFunc(wanted.Token, func(letter rune) bool { return letter < ' ' || letter > '~' }):
		return invalid("Channel token is at most 256 printable characters.")
	}
	address, err := url.Parse(wanted.Address)
	if err != nil || address.Host == "" || address.User != nil || address.Fragment != "" || len(wanted.Address) > 2000 {
		return &apiError{status: http.StatusBadRequest, reason: "push.webhookUrlUnauthorized", message: "Invalid channel address: " + wanted.Address}
	}
	if address.Scheme != "https" {
		return &apiError{status: http.StatusBadRequest, reason: "push.webhookUrlNotHttps", message: "WebHook callback must be HTTPS: " + wanted.Address}
	}
	return nil
}

// until is when a channel ends: at expiration, in milliseconds, or after
// params.ttl seconds, no later than its kind lasts.
func (wanted channelInput) until(now time.Time, most time.Duration) (time.Time, error) {
	last := now.Add(most)
	if text := strings.Trim(string(wanted.Expiration), `"`); text != "" && text != "null" {
		at, err := strconv.ParseInt(text, 10, 64)
		if err != nil || at <= now.UnixMilli() {
			return now, invalid("Invalid value for expiration: it is a time to come, in milliseconds.")
		}
		return time.UnixMilli(min(at, last.UnixMilli())), nil
	}
	if text := wanted.Params["ttl"]; text != "" {
		seconds, err := strconv.ParseInt(text, 10, 64)
		if err != nil || seconds < 1 {
			return now, invalid("Invalid value for ttl.")
		}
		return now.Add(min(time.Duration(min(seconds, int64(most/time.Second)))*time.Second, most)), nil
	}
	return now.Add(min(channelUsual, most)), nil
}

// stopChannel answers channels.stop, for the person whose channel it is.
func (api *API) stopChannel(response http.ResponseWriter, request *http.Request, person member) {
	var wanted channelInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	gone, err := api.store.DB().ExecContext(request.Context(), `DELETE FROM channels WHERE user_id = ? AND id = ? AND resource_id = ? AND until > ?`,
		person.UserID, wanted.ID, wanted.ResourceID, time.Now().UnixMilli())
	if err != nil {
		writeBackendError(response)
		return
	}
	if count, err := gone.RowsAffected(); err != nil || count == 0 {
		writeError(response, http.StatusNotFound, "notFound", "Channel '"+wanted.ID+"' not found for this user")
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

// forgetChannels lets go of the channels past their end.
func (api *API) forgetChannels(ctx context.Context, now time.Time) error {
	_, err := api.store.DB().ExecContext(ctx, `DELETE FROM channels WHERE until < ?`, now.UnixMilli())
	return err
}

// watchedFile is how a watched file was when it was last looked at: each part
// Google's messages name apart (X-Goog-Changed), as a mark of it.
type watchedFile struct {
	Version     int64  `json:"version"`
	Content     string `json:"content"`
	Parents     string `json:"parents"`
	Children    string `json:"children"`
	Permissions string `json:"permissions"`
	Trashed     bool   `json:"trashed"`
}

// stateOf is how a file is now, as JSON.
func (api *API) stateOf(ctx context.Context, person member, item *file, role string) (string, error) {
	now := watchedFile{Version: item.Version, Content: item.HeadRevision.String, Parents: item.Parent.String, Trashed: item.Trashed}
	var err error
	if now.Permissions, err = markOf(ctx, api.store.DB(), `SELECT id || role || COALESCE(expiration_time, '') || allow_file_discovery FROM permissions
		WHERE file_id = ? ORDER BY id`, item.ID); err != nil {
		return "", err
	}
	now.Permissions += item.Owner.String
	if item.isFolder() {
		if now.Children, err = markOf(ctx, api.store.DB(), `SELECT id FROM files WHERE parent_id = ? AND trashed = 0 ORDER BY id`, item.ID); err != nil {
			return "", err
		}
	}
	text, err := json.Marshal(now)
	return string(text), err
}

// markOf is a short mark of what a query lists: another once it lists another.
func markOf(ctx context.Context, q querier, query string, args ...any) (string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	sum := sha256.New()
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return "", err
		}
		sum.Write([]byte(text + "\n"))
	}
	return hex.EncodeToString(sum.Sum(nil)[:12]), rows.Err()
}

// channelPerson is the person a channel is of, as a request of theirs would
// be; false for one who may act no more.
func (api *API) channelPerson(ctx context.Context, userID string) (member, bool, error) {
	person, err := api.memberOf(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return person, false, nil
	}
	if err != nil {
		return person, false, err
	}
	person.groups, person.blocks = &inGroups{}, &blocks{}
	if err := api.serviceAllows(ctx, userID, true); err != nil {
		var refused *apiError
		if errors.As(err, &refused) {
			return person, false, nil
		}
		return person, false, err
	}
	return person, true, nil
}
