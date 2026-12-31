package app

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// What a key's call is answered with leaves out what a person's screen shows
// them and an agent has no use for, which in the wrong hands reaches further
// or finds a person: a session's ID, by
// which it is ended — a handle stands for it, made for that key alone, and
// ending a session takes the handle —, an IP address and its country, a
// browser's own string, the server's public IP, and the change tokens the
// web app follows a workspace by. The answers that carry such values are
// all listed here, by the routes a key reaches them at; the person, signed
// in, reads them whole. A session left without its browser's string keeps
// what the screen names it by — its system and browser ("macOS · Chrome",
// userAgentSummary) as device — so an agent ending one of an account's
// devices tells them apart as the screen does, never by guessing.

const userKeySessionHandlePrefix = "lsh_"

// userKeyAnswerSecrets are the values each route's answer leaves out for a
// key: in each object found at a path ("" the answer itself, "[]" each item
// of a list), the fields named, and "id" made a session's handle.
type userKeyAnswerSecrets struct {
	at       string
	drop     []string
	sessions bool
}

var userKeyAnsweredSecrets = map[string]userKeyAnswerSecrets{
	"GET /account/sessions":                       {at: "[]", drop: []string{"ip", "country", "userAgent"}, sessions: true},
	"GET /admin/accounts/{accountId}/devices":     {at: "devices.[]", drop: []string{"ip", "country", "userAgent"}, sessions: true},
	"GET /account/auth-audit":                     {at: "events.[]", drop: []string{"ip", "userAgent"}},
	"GET /admin/audit":                            {at: "items.[]", drop: []string{"ip", "userAgent"}},
	"GET /view-links/{viewLinkId}/opens":          {at: "opens.[]", drop: []string{"ip", "userAgent"}},
	"GET /admin/tunnel/reach":                     {drop: []string{"publicIPv4"}},
	"GET /workspaces/{workspaceId}/activities":    {drop: []string{"refreshToken"}},
	"GET /bootstrap":                              {drop: []string{"workspaceRefreshTokens"}},
	"POST /workspaces/{workspaceId}/change-probe": {drop: []string{"workspaceRefreshToken"}},
}

// What lets whoever holds it into a workspace or a page, or sends to an
// address outside, is read by the scope that makes it: a key with a narrower
// one, and an installed app with any, reads that it is there without it. The
// fields left out are named in "withheld" beside what is left of the answer.
// What such a value is alone of an answer needs that scope of the route
// itself (user_key_write_routes.go); a step of a button or an automation
// says so by itself (settings_sending_steps.go).

const userKeyWithheldKey = "withheld"

// userKeyAnswerOpeners are the values of a route's answer that open something:
// in each object found at a path (userKeyAnswerSecrets.at), the fields named,
// and the scope that makes them.
type userKeyAnswerOpeners struct {
	at     string
	fields []string
	made   userKeyScope
}

var userKeyAnsweredOpeners = map[string][]userKeyAnswerOpeners{
	// An invitation by email, as POST .../members makes it.
	"GET /workspaces/{workspaceId}/members": {{at: "invitations.[]", fields: []string{"signupToken", "url"}, made: userKeyScopeAdmin}},
	// A guest's invitation to a page and its link on the web, as its shares are changed.
	"GET /pages/{pageId}/public-mutations": {
		{at: "state.permissions.[]", fields: []string{"signupToken", "invitationUrl"}, made: userKeyScopeStructure},
		{at: "state.shareLink", fields: []string{"token"}, made: userKeyScopeStructure},
	},
	// The address of a link other Leafens take something by, which gives it to whoever has it.
	"GET /take-links":          {{at: "links.[]", fields: []string{"address"}, made: userKeyScopeAdmin}},
	"GET /take-links/{linkId}": {{fields: []string{"address"}, made: userKeyScopeAdmin}},
	// The code another server moves a workspace here by.
	"GET /workspaces/{workspaceId}/move-in": {{fields: []string{"code"}, made: userKeyScopeAdmin}},
	// Addresses outside, which may hold a key of the service there.
	"GET /workspaces/{workspaceId}/webhooks":                                     {{at: "webhooks.[]", fields: []string{"url"}, made: userKeyScopeStructure}},
	"GET /workspaces/{workspaceId}/internal-connections/{connectionId}/webhooks": {{at: "items.[]", fields: []string{"url"}, made: userKeyScopeAdmin}},
	"GET /mcp-services":                   {{at: "services.[]", fields: []string{"url"}, made: userKeyScopeAdmin}},
	"GET /mcp-services/{serviceId}":       {{at: "service", fields: []string{"url"}, made: userKeyScopeAdmin}},
	"GET /mcp-services/tools/{serviceId}": {{at: "service", fields: []string{"url"}, made: userKeyScopeAdmin}},
}

// userKeyOpenersWithheld are the values of a route's answer a key isn't told.
func userKeyOpenersWithheld(route string, key userKeyAuthority) []userKeyAnswerOpeners {
	withheld := []userKeyAnswerOpeners{}
	for _, openers := range userKeyAnsweredOpeners[route] {
		if key.grade < openers.made || key.AppInstallID != "" {
			withheld = append(withheld, openers)
		}
	}
	return withheld
}

// sayWithheld names, beside what is left of an object, the fields left out,
// with those left out of it before.
func sayWithheld(item map[string]any, names []string) {
	if len(names) == 0 {
		return
	}
	before, _ := item[userKeyWithheldKey].([]any)
	for _, name := range before {
		if name, ok := name.(string); ok && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	item[userKeyWithheldKey] = names
}

// withholdUserKeyOpeners takes from an answer what a key isn't told.
func withholdUserKeyOpeners(answer any, withheld []userKeyAnswerOpeners) {
	for _, openers := range withheld {
		for _, item := range userKeyAnswerObjects(answer, openers.at) {
			names := []string{}
			for _, field := range openers.fields {
				if value, _ := item[field].(string); value != "" {
					names = append(names, field)
				}
				delete(item, field)
			}
			sayWithheld(item, names)
		}
	}
}

// The routes that end a session by its ID take a key's handle instead, the
// account they end it for named by the path value given, "" for the key's
// own person.
var userKeySessionHandleRoutes = map[string]string{
	"DELETE /account/sessions/{sessionId}":                         "",
	"POST /admin/accounts/{accountId}/sessions/{sessionId}/revoke": "accountId",
}

// userKeySecretPatterns are the listed routes' own patterns, so a call a
// broad rule admits is still found by its route.
var userKeySecretPatterns = func() map[string]userKeyPath {
	patterns := map[string]userKeyPath{}
	for _, route := range slices.Concat(slices.Collect(maps.Keys(userKeyAnsweredSecrets)), slices.Collect(maps.Keys(userKeyAnsweredOpeners)),
		slices.Collect(maps.Keys(userKeySessionHandleRoutes))) {
		method, path, _ := strings.Cut(route, " ")
		patterns[route] = userKeyRoute(method, path, userKeyScopeRead, userKeyPlacePerson, "").pattern
	}
	return patterns
}()

// userKeySecretRoute is the listed route a call's method and path (below
// apiRoot) are, or "".
func userKeySecretRoute(method, path string) string {
	for route, pattern := range userKeySecretPatterns {
		if strings.HasPrefix(route, method+" ") && pattern.MatchString(path) {
			return route
		}
	}
	return ""
}

// registerUserKeyAuthentication lets a connection's key act on the native
// API as its owner, after the session loader has found no session in the
// call. What its answer leaves out is left out by a step of its own, nearer
// the answer (userKeySecretsPriority).
func registerUserKeyAuthentication(event *core.ServeEvent) {
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id: "leafenUserKey", Priority: apis.DefaultLoadAuthTokenMiddlewarePriority + 1, Func: authenticateUserKey,
	})
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id: "leafenUserKeySecrets", Priority: userKeySecretsPriority, Func: keepUserKeySecrets,
	})
}

// userKeySecretsPriority runs inside the answer's compression
// (response_compression.go), so an answer is read as written. Read as it went
// out, one of a few kilobytes or more was gzip to whoever takes it, and went
// whole.
const userKeySecretsPriority = 11

func keepUserKeySecrets(event *core.RequestEvent) error {
	key, keyed := userKeyOf(event)
	if !keyed {
		return event.Next()
	}
	return nextKeepingUserKeySecrets(event, key)
}

// nextKeepingUserKeySecrets runs a key's call: a session handle in its path
// is made the session's ID again, and its answer leaves out what
// userKeyAnsweredSecrets and, for one that doesn't make it,
// userKeyAnsweredOpeners list, and for an app anyone's email
// (app_people_mail.go).
func nextKeepingUserKeySecrets(event *core.RequestEvent, key userKeyAuthority) error {
	route := userKeySecretRoute(event.Request.Method, strings.TrimPrefix(event.Request.URL.Path, apiRoot))
	if account, ends := userKeySessionHandleRoutes[route]; ends {
		owner := key.OwnerID
		if account != "" {
			owner = event.Request.PathValue(account)
		}
		// A refusal names the handle sent, never the ID it stands for
		// (api_error_target.go).
		apiKeepSentPathValue(event, "sessionId")
		event.Request.SetPathValue("sessionId", userKeySessionOfHandle(event.App, key, owner, event.Request.PathValue("sessionId")))
	}
	secrets, kept := userKeyAnsweredSecrets[route]
	withheld := userKeyOpenersWithheld(route, key)
	next := event.Next
	if key.AppInstallID != "" {
		next = func() error { return nextWithoutPeopleMail(event) }
	}
	if !kept && len(withheld) == 0 {
		return next()
	}
	writer := &userKeySecretsWriter{ResponseWriter: event.Response}
	event.Response = writer
	err := next()
	event.Response = writer.ResponseWriter
	writer.finish(event.App, key, secrets, withheld)
	return err
}

// userKeySessionHandle is what a key reads in place of a session's ID: the
// same session reads the same to that key, and to no other.
func userKeySessionHandle(app core.App, key userKeyAuthority, sessionID string) string {
	secret, err := mcpOAuthSecret(app)
	if err != nil || sessionID == "" {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("leafen-key-session-handle\x00" + key.ConnectionID + "\x00" + sessionID))
	return userKeySessionHandlePrefix + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:18])
}

// userKeySessionOfHandle is the account's session a key's handle stands
// for, or the handle itself — which names no session — when none does: a
// key ends a session only by the handle it was given, never by an ID.
func userKeySessionOfHandle(app core.App, key userKeyAuthority, ownerID, handle string) string {
	if !strings.HasPrefix(handle, userKeySessionHandlePrefix) || ownerID == "" {
		return userKeySessionHandlePrefix
	}
	ids := []string{}
	// dropped read: unread, the handle is kept as given in the answer
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_auth_sessions}} WHERE [[owner_id]] = {:owner} AND [[revoked_at]] = 0`).
		Bind(dbx.Params{"owner": ownerID}).Column(&ids); err != nil {
		return handle
	}
	for _, id := range ids {
		if hmac.Equal([]byte(userKeySessionHandle(app, key, id)), []byte(handle)) {
			return id
		}
	}
	return handle
}

// userKeySecretsWriter holds a listed answer until its values are left out.
type userKeySecretsWriter struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (writer *userKeySecretsWriter) WriteHeader(status int) {
	if writer.status == 0 {
		writer.status = status
	}
}

func (writer *userKeySecretsWriter) Write(data []byte) (int, error) {
	if writer.status == 0 {
		writer.status = http.StatusOK
	}
	return writer.body.Write(data)
}

func (writer *userKeySecretsWriter) Status() int   { return writer.status }
func (writer *userKeySecretsWriter) Written() bool { return writer.status != 0 }

func (writer *userKeySecretsWriter) finish(app core.App, key userKeyAuthority, secrets userKeyAnswerSecrets, withheld []userKeyAnswerOpeners) {
	if writer.status == 0 {
		return
	}
	body := writer.body.Bytes()
	if writer.status < http.StatusBadRequest && strings.HasPrefix(writer.Header().Get("Content-Type"), "application/json") {
		var answer any
		if json.Unmarshal(body, &answer) == nil {
			for _, item := range userKeyAnswerObjects(answer, secrets.at) {
				if agent, ok := item["userAgent"].(string); ok && secrets.sessions {
					item["device"] = userAgentSummary(agent)
				}
				for _, field := range secrets.drop {
					delete(item, field)
				}
				if id, ok := item["id"].(string); ok && secrets.sessions {
					item["id"] = userKeySessionHandle(app, key, id)
				}
			}
			withholdUserKeyOpeners(answer, withheld)
			if encoded, err := json.Marshal(answer); err == nil {
				body = encoded
			}
		}
	}
	writer.Header().Del("Content-Length")
	writer.ResponseWriter.WriteHeader(writer.status)
	_, _ = writer.ResponseWriter.Write(body)
}

// userKeyAnswerObjects are the objects at a path in an answer: "" the
// answer, "name" a field's value, "[]" each item of a list.
func userKeyAnswerObjects(value any, path string) []map[string]any {
	if path == "" {
		if object, ok := value.(map[string]any); ok {
			return []map[string]any{object}
		}
		return nil
	}
	step, rest, _ := strings.Cut(path, ".")
	if step == "[]" {
		list, _ := value.([]any)
		found := []map[string]any{}
		for _, item := range list {
			found = append(found, userKeyAnswerObjects(item, rest)...)
		}
		return found
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	return userKeyAnswerObjects(object[step], rest)
}
