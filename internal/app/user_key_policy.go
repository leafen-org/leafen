package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"

	"leafen.org/leafen/internal/countwords"
)

const (
	errorCodeUserKeyConfirmationRequired    = "LEAFEN_USER_KEY_CONFIRMATION_REQUIRED"
	errorCodeOrganizationUserKeyPolicyInput = "LEAFEN_ORGANIZATION_USER_KEY_POLICY_INVALID"
	userKeyConfirmationHeader               = "Leafen-Confirmation"
	userKeyConfirmationLifetime             = 5 * time.Minute
	maxUserKeyDays                          = 3650
)

// userKeyPolicyError is an organization's refusal of a key being made.
type userKeyPolicyError struct{ reason string }

func (err userKeyPolicyError) Error() string { return err.reason }

var defaultOrganizationUserKeyPolicy = organizationUserKeyPolicy{KeysAllowed: true, MaxScope: "admin", MaxDays: 0, GuestAgents: true}

func loadOrganizationUserKeyPolicy(app core.App, organizationID string) (organizationUserKeyPolicy, error) {
	stored := struct {
		KeysAllowed int    `db:"keys_allowed"`
		MaxScope    string `db:"max_scope"`
		MaxDays     int    `db:"max_days"`
		GuestAgents int    `db:"guest_agents"`
	}{}
	err := app.DB().NewQuery(`SELECT [[keys_allowed]], [[max_scope]], [[max_days]], [[guest_agents]]
		FROM {{leafen_organization_user_key_policies}} WHERE [[organization_id]] = {:id}`).
		Bind(dbx.Params{"id": organizationID}).One(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return defaultOrganizationUserKeyPolicy, nil
	}
	if err != nil {
		return organizationUserKeyPolicy{}, err
	}
	return organizationUserKeyPolicy{KeysAllowed: stored.KeysAllowed == 1, MaxScope: stored.MaxScope, MaxDays: stored.MaxDays,
		GuestAgents: stored.GuestAgents == 1}, nil
}

// userKeyPolicyDenial says why the organizations of the workspaces a call
// acts in refuse this key now, or nothing: keys may be turned off or held
// to a shorter life after a key was made, its life counted from when it
// was last made (organization_key_policy_reach.go). A lower scope doesn't
// refuse the key; it holds what the key does (userKeyPolicyCap).
func userKeyPolicyDenial(app core.App, key userKeyAuthority, required userKeyScope, workspaceIDs []string) (string, error) {
	// An organization decides on page plugins through their grants, not its key policy.
	if key.pagePlugin() || len(workspaceIDs) == 0 {
		return "", nil
	}
	madeAt, endsAt, err := userKeyLife(app, key)
	if err != nil {
		return "", err
	}
	return organizationKeyDenialOf(app, workspaceIDs, madeAt, endsAt)
}

// organizationKeySubject opens every denial of an organization's: whose it
// is, for a call in one of its workspaces; one in none names the workspace
// instead (service_key_policy.go).
const organizationKeySubject = "This workspace's organization"

// organizationKeysOffDenial is the denial of an organization that allows no keys.
const organizationKeysOffDenial = organizationKeySubject + " doesn't allow keys."

func organizationUserKeyDenial(policy organizationUserKeyPolicy, created int64, expiresAt int64) string {
	if !policy.KeysAllowed {
		return organizationKeysOffDenial
	}
	if policy.MaxDays > 0 && (expiresAt == 0 || expiresAt-created > int64(policy.MaxDays)*24*int64(time.Hour/time.Millisecond)) {
		return organizationKeyDaysDenial(policy.MaxDays)
	}
	return ""
}

// organizationKeyDaysDenial is the denial of an organization that holds keys to days.
func organizationKeyDaysDenial(days int) string {
	return countwords.Sprintf("%s requires keys to expire within %d days.", organizationKeySubject, days)
}

func registerOrganizationUserKeyPolicyRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+organizationUserKeyPolicyReadPath, readOrganizationUserKeyPolicy)
	event.Router.PUT(apiRoot+organizationUserKeyPolicyUpdatePath, saveOrganizationUserKeyPolicy)
}

func authorizeUserKeyPolicyManagement(event *core.RequestEvent) (organizationAuthorization, bool) {
	user, ok := authenticatedUser(event)
	if !ok {
		_ = apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
		return organizationAuthorization{}, false
	}
	organizationID := strings.TrimSpace(event.Request.PathValue("organizationId"))
	authorization, err := authorizeOrganization(event.App, user.Id, organizationID, permissionOrganizationSecurityAdmin)
	if isPermissionDenied(err) {
		_ = organizationRefused(event, err)
		return organizationAuthorization{}, false
	}
	if err != nil {
		_ = apiErrorFrom(event, http.StatusInternalServerError, errorCodeOrganizationAuthorityInvalid, "Couldn't check organization permission.", err)
		return organizationAuthorization{}, false
	}
	return authorization, true
}

func readOrganizationUserKeyPolicy(event *core.RequestEvent) error {
	authorization, ok := authorizeUserKeyPolicyManagement(event)
	if !ok {
		return nil
	}
	policy, err := loadOrganizationUserKeyPolicy(event.App, authorization.OrganizationID)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeUserKeyFailed, "Couldn't read the key policy.", err)
	}
	return event.JSON(http.StatusOK, policy)
}

func saveOrganizationUserKeyPolicy(event *core.RequestEvent) error {
	authorization, ok := authorizeUserKeyPolicyManagement(event)
	if !ok {
		return nil
	}
	var input organizationUserKeyPolicy
	// Guests' agents stay as they were when a change leaves them out, as one
	// written before guests could connect them does.
	current, err := loadOrganizationUserKeyPolicy(event.App, authorization.OrganizationID)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeUserKeyFailed, "Couldn't read the key policy.", err)
	}
	input.GuestAgents = current.GuestAgents
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeOrganizationUserKeyPolicyInput, refusalMessage("Check the key policy.", bodyRefusalReason("key policy", err)))
	}
	if _, known := parseUserKeyScope(input.MaxScope); !known || input.MaxDays < 0 || input.MaxDays > maxUserKeyDays {
		return apiError(event, http.StatusBadRequest, errorCodeOrganizationUserKeyPolicyInput, refusalMessage("Check the key policy.",
			fmt.Sprintf("maxScope is %s, %s, %s or %s, and maxDays 0 to %d", userKeyScopeNames[userKeyScopeRead], userKeyScopeNames[userKeyScopeContent],
				userKeyScopeNames[userKeyScopeStructure], userKeyScopeNames[userKeyScopeAdmin], maxUserKeyDays)))
	}
	// A key's call asks its person once the policy reads (user_key_acting_ask.go).
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	allowed, guestAgents := 0, 0
	if input.KeysAllowed {
		allowed = 1
	}
	if input.GuestAgents {
		guestAgents = 1
	}
	if _, err := event.App.DB().NewQuery(`
		INSERT INTO {{leafen_organization_user_key_policies}}
			([[organization_id]], [[keys_allowed]], [[max_scope]], [[max_days]], [[guest_agents]], [[updated_at]], [[updated_by]])
		VALUES ({:organization}, {:allowed}, {:scope}, {:days}, {:guestAgents}, {:now}, {:by})
		ON CONFLICT ([[organization_id]]) DO UPDATE SET [[keys_allowed]] = excluded.[[keys_allowed]],
			[[max_scope]] = excluded.[[max_scope]], [[max_days]] = excluded.[[max_days]], [[guest_agents]] = excluded.[[guest_agents]],
			[[updated_at]] = excluded.[[updated_at]], [[updated_by]] = excluded.[[updated_by]]
	`).Bind(dbx.Params{
		"organization": authorization.OrganizationID, "allowed": allowed, "scope": input.MaxScope,
		"days": input.MaxDays, "guestAgents": guestAgents, "now": time.Now().UnixMilli(), "by": authorization.PrincipalID,
	}).Execute(); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeUserKeyFailed, "Couldn't save the key policy.", err)
	}
	if err := insertOrganizationAuditEvent(event.App, organizationAuditEvent{
		OrganizationID: authorization.OrganizationID, ActorID: authorization.PrincipalID,
		Action: "user_key_policy.update", TargetType: "organization", TargetID: authorization.OrganizationID,
		Metadata: map[string]any{"keysAllowed": input.KeysAllowed, "maxScope": input.MaxScope, "maxDays": input.MaxDays, "guestAgents": input.GuestAgents},
	}); err != nil {
		event.App.Logger().Warn("leafen key policy audit failed", "error", err)
	}
	tellOrganizationKeysChanged(event.App, authorization.OrganizationID)
	return event.JSON(http.StatusOK, input)
}

// A call the key rules confirm runs only when sent again with the
// confirmation its first sending returned: the same key, method, path and
// body, within five minutes, once. An MCP token that asks its person waits
// for their approval instead (mcp_action_approvals.go).
type userKeyConfirmation struct {
	ConnectionID string
	Request      string
	ExpiresAt    time.Time
}

var userKeyConfirmations = struct {
	sync.Mutex
	entries map[string]userKeyConfirmation
}{entries: map[string]userKeyConfirmation{}}

// userKeyRequestHash is one for a call and the same call sent again: its
// method, address and body as its caller sent it (nativeBodyAsSent).
func userKeyRequestHash(event *core.RequestEvent, asSent []byte) string {
	digest := sha256.Sum256(append([]byte(event.Request.Method+" "+event.Request.URL.RequestURI()+"\x00"), asSent...))
	return hex.EncodeToString(digest[:])
}

func requireUserKeyConfirmation(event *core.RequestEvent, key userKeyAuthority, rule userKeyRule, body []byte) (bool, error) {
	body = nativeBodyAsSent(event, body)
	request := userKeyRequestHash(event, body)
	if key.personApp() {
		return requireMCPActionApproval(event, key, rule, request, body)
	}
	if asks, _, err := mcpConnectionAsks(event.App, key.ConnectionID, mcpAskedKind(event.Request.Method+" "+rule.path)); err != nil {
		return true, apiErrorFrom(event, http.StatusInternalServerError, errorCodeUserKeyFailed, "Couldn't check the key.", err)
	} else if asks || rule.everyTime {
		return requireMCPActionApproval(event, key, rule, request, body)
	}
	now := time.Now()
	userKeyConfirmations.Lock()
	defer userKeyConfirmations.Unlock()
	for token, entry := range userKeyConfirmations.entries {
		if !entry.ExpiresAt.After(now) {
			delete(userKeyConfirmations.entries, token)
		}
	}
	if token := strings.TrimSpace(event.Request.Header.Get(userKeyConfirmationHeader)); token != "" {
		entry, found := userKeyConfirmations.entries[token]
		if found && entry.ConnectionID == key.ConnectionID && entry.Request == request {
			delete(userKeyConfirmations.entries, token)
			return false, nil
		}
	}
	token := security.RandomString(32)
	userKeyConfirmations.entries[token] = userKeyConfirmation{
		ConnectionID: key.ConnectionID, Request: request, ExpiresAt: now.Add(userKeyConfirmationLifetime),
	}
	event.Response.Header().Set(userKeyConfirmationHeader, token)
	return true, apiError(event, http.StatusPreconditionRequired, errorCodeUserKeyConfirmationRequired,
		"This goes ahead on a second request: send the same one again within five minutes with the "+
			userKeyConfirmationHeader+" header this response carries.")
}

// userKeyPolicyCap is the highest scope the organizations of the workspaces
// allow a key: a key or agent connection does everything its person may,
// less only what an
// organization chose to hold back.
func userKeyPolicyCap(app core.App, workspaceIDs []string) (userKeyScope, error) {
	policies, err := workspaceKeyPolicies(app, workspaceIDs)
	if err != nil {
		return userKeyScopeClosed, err
	}
	capped := userKeyScopeAdmin
	for _, policy := range policies {
		if limit, ok := parseUserKeyScope(policy.MaxScope); ok && limit < capped {
			capped = limit
		}
	}
	return capped, nil
}
