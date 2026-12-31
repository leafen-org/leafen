package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/mail"
	"regexp"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An app that reads as a person learns whom they work with by name and ID,
// never by email, wherever Leafen answers who someone is: GET /app-people says
// so of itself, and the workspace's own lists of people — its members, guests
// and directory, a page's shares, a profile — told every address to whatever
// plugin could read. The field is there, empty, and named in "withheld"; the
// person's own address stays. A key its person made, and an agent, read them
// as before.
//
// Only those places are read for it (peopleToldAt). What people or an app
// wrote is told as it is, whatever its own names are — a file's content, a
// block's, a database's cells and settings, a button's steps: an app sends
// back what it read, and an address emptied there would be lost.

// peopleToldAt are, by route, where an answer says who someone is
// (userKeyAnswerObjects).
var peopleToldAt = func() map[string][]string {
	shares := []string{"state.permissions.[]", "state.principalOptions.[]", "state.accessOwner", "state.workspacePermission"}
	waits, answered := []string{"waits.[]", "left.[]"}, []string{""}
	return map[string][]string{
		"GET /workspaces/{workspaceId}/members":                                    {"currentMember", "members.[]", "invitations.[]"},
		"GET /workspaces/{workspaceId}/invitations":                                {"invitations.[]"},
		"GET /workspaces/{workspaceId}/guests":                                     {"guests.[]"},
		"GET /workspaces/{workspaceId}/member-candidates":                          {"candidates.[]"},
		"GET /workspaces/{workspaceId}/people/directory":                           {"people.[]"},
		"GET /workspaces/{workspaceId}/people/{userId}/card":                       answered,
		"GET /workspaces/{workspaceId}/people/{userId}/profile":                    answered,
		"GET /workspaces/{workspaceId}/teamspaces/{teamspaceId}":                   {"members.[]", "principalOptions.[]", "listedPrincipals.[]"},
		"GET /workspaces/{workspaceId}/analytics":                                  {"members.[]"},
		"GET /workspaces/{workspaceId}/content/storage":                            {"items.[]"},
		"GET /workspaces/{workspaceId}/read-log":                                   {"events.[]"},
		"PUT /workspaces/{workspaceId}/read-log/readers":                           {"events.[]"},
		"GET /workspaces/{workspaceId}/server-admin-log":                           {"items.[]"},
		"GET /workspaces/{workspaceId}/move-in":                                    {"moved.people.[]"},
		"POST /workspaces/{workspaceId}/move-in":                                   {"moved.people.[]"},
		"DELETE /workspaces/{workspaceId}/move-in":                                 {"moved.people.[]"},
		"POST /workspaces/{workspaceId}/move-out/check":                            {"people.[]", "accounts.[]", "stays.[]"},
		"POST /workspaces/{workspaceId}/imported-people/scan":                      {"people.[]", "members.[]"},
		"POST /workspaces/{workspaceId}/imported-people/openings":                  {"openings.[]"},
		"GET /workspaces/{workspaceId}/imported-people/waits":                      waits,
		"POST /workspaces/{workspaceId}/imported-people/waits":                     waits,
		"POST /workspaces/{workspaceId}/left-people/pages":                         waits,
		"GET /workspaces/{workspaceId}/access-requests":                            {"requests.[]"},
		"POST /workspaces/{workspaceId}/member-requests":                           answered,
		"POST /workspaces/{workspaceId}/membership-requests":                       answered,
		"POST /access-requests/{requestId}/approve":                                answered,
		"POST /access-requests/{requestId}/decline":                                answered,
		"POST /pages/{pageId}/access-requests":                                     answered,
		"POST /pages/{pageId}/guest-requests":                                      answered,
		"GET /pages/{pageId}/inherited-shares":                                     {"people.[]"},
		"GET /pages/{pageId}/public-mutations":                                     shares,
		"POST /pages/{pageId}/public-mutations":                                    shares,
		"POST /pages/{pageId}/share-inheritance":                                   shares,
		"POST /pages/{pageId}/agent-grant-scope":                                   shares,
		"GET /pages/{pageId}/verification":                                         {"owners.[]"},
		"PUT /pages/{pageId}/verification":                                         {"owners.[]"},
		"GET /pages/{pageId}/databases/{blockId}/verification":                     {"owners.[]"},
		"PUT /pages/{pageId}/databases/{blockId}/verification":                     {"owners.[]"},
		"GET /database-rows/{rowId}/page/permissions":                              {"permissions.[]", "principalOptions.[]"},
		"POST /database-rows/{rowId}/page/permissions":                             {"permissions.[]", "principalOptions.[]"},
		"GET /pages/{pageId}/blocks/last-edit":                                     answered,
		"POST /workspaces/{workspaceId}/library-pages":                             {"pages.[]"},
		"GET /workspaces/{workspaceId}/custom-emojis":                              {"items.[]"},
		"POST /workspaces/{workspaceId}/custom-emojis":                             answered,
		"GET /workspaces/{workspaceId}/custom-emojis/{emojiId}":                    answered,
		"PATCH /workspaces/{workspaceId}/custom-emojis/{emojiId}":                  answered,
		"GET /custom-emojis/{emojiId}":                                             answered,
		"GET /workspaces/{workspaceId}/notion-migrations/{migrationId}/scan-items": {"people.[]"},
	}
}()

// peopleToldAnywhere are where any answer names the people in it.
var peopleToldAnywhere = []string{"actorProfiles.[]", "actors.[]"}

// peopleDatabaseRoute answers the database of the workspace's people, which
// has their addresses in its cells.
const peopleDatabaseRoute = "GET /workspaces/{workspaceId}/people/database"

// peopleNames are the fields that name someone, by their address for want of
// a name.
var peopleNames = regexp.MustCompile(`^(principalId|label|name|[a-z]+Name)$`)

// appMailRefusal answers an app's request for what is a list of addresses.
func appMailRefusal(event *core.RequestEvent) error {
	return refuseUserKey(event, http.StatusForbidden, errorCodeUserKeyClosed,
		"An app doesn’t read people’s emails: GET "+apiRoot+"/app-people lists them by ID and name.")
}

// peopleToldPatterns are peopleToldAt's routes as a call's path is matched.
var peopleToldPatterns = func() map[string]userKeyPath {
	patterns := map[string]userKeyPath{}
	for route := range peopleToldAt {
		_, path, _ := strings.Cut(route, " ")
		patterns[route] = newUserKeyPath(path)
	}
	return patterns
}()

// peopleToldBy is where a call's answer says who someone is.
func peopleToldBy(method, path string) []string {
	for route, pattern := range peopleToldPatterns {
		if strings.HasPrefix(route, method+" ") && pattern.MatchString(path) {
			return slices.Concat(peopleToldAt[route], peopleToldAnywhere)
		}
	}
	return peopleToldAnywhere
}

// nextWithoutPeopleMail runs an app's call and answers it without the
// addresses of the people it tells of.
func nextWithoutPeopleMail(event *core.RequestEvent) error {
	path := strings.TrimPrefix(event.Request.URL.Path, apiRoot)
	if path == event.Request.URL.Path {
		// A service answers for itself.
		return event.Next()
	}
	own := ""
	if event.Auth != nil {
		own = event.Auth.Email()
	}
	writer := &jsonAnswerHeld{ResponseWriter: event.Response}
	event.Response = writer
	err := event.Next()
	event.Response = writer.ResponseWriter
	if writer.holding {
		cells := event.Request.Method == http.MethodGet && peopleDatabasePattern.MatchString(path)
		body := withoutPeopleMail(writer.body.Bytes(), peopleToldBy(event.Request.Method, path), own, cells)
		writer.Header().Del("Content-Length")
		writer.ResponseWriter.WriteHeader(writer.status)
		_, _ = writer.ResponseWriter.Write(body)
	}
	return err
}

var peopleDatabasePattern = func() userKeyPath {
	_, path, _ := strings.Cut(peopleDatabaseRoute, " ")
	return newUserKeyPath(path)
}()

// withoutPeopleMail is a JSON answer without anyone's address but own at some
// places; one that isn't read is answered as nothing.
func withoutPeopleMail(body []byte, places []string, own string, cells bool) []byte {
	if !bytes.ContainsRune(body, '@') {
		return body
	}
	var answer any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if decoder.Decode(&answer) != nil {
		return []byte("null")
	}
	left := false
	for _, place := range places {
		for _, person := range userKeyAnswerObjects(answer, place) {
			left = leaveMailOut(person, own, func(field string) bool {
				return strings.Contains(strings.ToLower(field), "mail") || peopleNames.MatchString(field)
			}) || left
		}
	}
	if cells {
		for _, row := range userKeyAnswerObjects(answer, "items.[].value.values") {
			for _, cell := range row {
				if cell, ok := cell.(map[string]any); ok {
					left = leaveMailOut(cell, own, func(string) bool { return true }) || left
				}
			}
		}
	}
	if !left {
		return body
	}
	encoded, err := json.Marshal(answer)
	if err != nil {
		return []byte("null")
	}
	return encoded
}

// leaveMailOut empties the fields of a person that hold an address, and says
// whether there were any.
func leaveMailOut(person map[string]any, own string, holds func(field string) bool) bool {
	withheld := []string{}
	for field, value := range person {
		if text, ok := value.(string); ok && holds(field) && othersMail(text, own) {
			person[field] = ""
			withheld = append(withheld, field)
		}
	}
	sayWithheld(person, withheld)
	return len(withheld) > 0
}

// othersMail says whether a text is an address, and not own.
func othersMail(text, own string) bool {
	if !strings.Contains(text, "@") || strings.EqualFold(text, own) {
		return false
	}
	address, err := mail.ParseAddress(text)
	return err == nil && address.Address == text
}

// jsonAnswerHeld holds an answer in JSON until it is read, and passes any
// other — a refusal, a file's bytes, which may be JSON themselves — as it
// comes.
type jsonAnswerHeld struct {
	http.ResponseWriter
	status  int
	holding bool
	body    bytes.Buffer
}

func (writer *jsonAnswerHeld) WriteHeader(status int) {
	if writer.status != 0 {
		return
	}
	writer.status = status
	header := writer.Header()
	writer.holding = status < http.StatusBadRequest && status != http.StatusPartialContent && header.Get("Content-Disposition") == "" &&
		header.Get("Accept-Ranges") == "" && strings.HasPrefix(header.Get("Content-Type"), "application/json")
	if !writer.holding {
		writer.ResponseWriter.WriteHeader(status)
	}
}

func (writer *jsonAnswerHeld) Write(data []byte) (int, error) {
	if writer.status == 0 {
		writer.WriteHeader(http.StatusOK)
	}
	if writer.holding {
		return writer.body.Write(data)
	}
	return writer.ResponseWriter.Write(data)
}

func (writer *jsonAnswerHeld) Flush() {
	if flusher, ok := writer.ResponseWriter.(http.Flusher); ok && !writer.holding {
		flusher.Flush()
	}
}

func (writer *jsonAnswerHeld) Unwrap() http.ResponseWriter { return writer.ResponseWriter }
func (writer *jsonAnswerHeld) Status() int                 { return writer.status }
func (writer *jsonAnswerHeld) Written() bool               { return writer.status != 0 }
