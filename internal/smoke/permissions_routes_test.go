package smoke

import (
	"context"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestRouteClasses holds the API to the boundary every call meets before
// its handler: each route is for anyone, for a signed-in person, for a
// person in the workspace or organization it names, or for the server's
// administrator, and a call its class doesn't admit is refused, whatever
// the handler would go on to do. It checks each class by a few of its
// routes as each kind of person calls them; then every operation the API
// lists, called with no sign-in, succeeds only where it is for anyone by
// design, and every one of the administration, called by a signed-in person
// who isn't the administrator, never does; and the server, as it starts,
// names no route it would refuse for having no class.
func TestRouteClasses(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	// The sweep calls every operation once, more than the request limits
	// let one address call in a minute.
	s := startAccessSite(t, program(t), "LEAFEN_RATE_LIMIT_PROFILE=test")
	administrator := s.claimFirstAdministrator(t, "Administrator Person", "")
	workspace := s.firstWorkspace(t, administrator)
	member := s.account(t, administrator, "Member Person")
	outsider := s.account(t, administrator, "Outside Person")
	s.call(t, administrator.token, http.MethodPut, "/workspaces/"+workspace+"/members/"+member.id, map[string]any{"role": "member"}).
		want(t, "adding the member", "", http.StatusCreated)
	var start struct {
		Workspaces []struct {
			OrganizationID string `json:"organizationId"`
		} `json:"workspaces"`
	}
	s.call(t, administrator.token, http.MethodGet, "/bootstrap", nil).want(t, "the start", "", http.StatusOK).into(t, &start)
	organization := start.Workspaces[0].OrganizationID

	t.Run("Public", func(t *testing.T) {
		for _, path := range []string{"/health", "/setup/status", "/runtime-config", "/auth/providers"} {
			s.call(t, "", http.MethodGet, path, nil).want(t, "GET "+path+" signed out", "", http.StatusOK)
		}
	})
	t.Run("SignedIn", func(t *testing.T) {
		for _, path := range []string{"/bootstrap", "/account/sessions", "/mcp/connections"} {
			for _, token := range []string{"", "made-up-token"} {
				s.call(t, token, http.MethodGet, path, nil).want(t, "GET "+path+" without a sign-in", "", http.StatusUnauthorized)
			}
			s.call(t, outsider.token, http.MethodGet, path, nil).want(t, "GET "+path+" signed in", "", http.StatusOK)
		}
	})
	t.Run("Workspace", func(t *testing.T) {
		for _, path := range []string{"/workspaces/" + workspace + "/members", "/workspaces/" + workspace + "/teamspaces"} {
			s.call(t, "", http.MethodGet, path, nil).want(t, "GET "+path+" signed out", "LEAFEN_UNAUTHORIZED", http.StatusUnauthorized)
			s.call(t, outsider.token, http.MethodGet, path, nil).want(t, "GET "+path+" by someone outside it", "", http.StatusNotFound)
			s.call(t, member.token, http.MethodGet, path, nil).want(t, "GET "+path+" by its member", "", http.StatusOK)
		}
	})
	t.Run("Organization", func(t *testing.T) {
		for _, path := range []string{"/organizations/" + organization + "/user-key-policy", "/organizations/" + organization + "/guest-mfa"} {
			s.call(t, "", http.MethodGet, path, nil).want(t, "GET "+path+" signed out", "LEAFEN_UNAUTHORIZED", http.StatusUnauthorized)
			if answer := s.call(t, outsider.token, http.MethodGet, path, nil); answer.ok() {
				t.Fatalf("GET %s by someone outside the organization answered %s", path, answer)
			}
			s.call(t, administrator.token, http.MethodGet, path, nil).want(t, "GET "+path+" by its owner", "", http.StatusOK)
		}
	})
	t.Run("Administrator", func(t *testing.T) {
		for _, path := range []string{"/admin/accounts", "/admin/settings", "/admin/server-version"} {
			s.call(t, "", http.MethodGet, path, nil).want(t, "GET "+path+" signed out", "LEAFEN_UNAUTHORIZED", http.StatusUnauthorized)
			for _, person := range []accessPerson{member, outsider} {
				s.call(t, person.token, http.MethodGet, path, nil).
					want(t, "GET "+path+" by "+person.name, "LEAFEN_ADMINISTRATOR_NOT_FOUND", http.StatusNotFound)
			}
			s.call(t, administrator.token, http.MethodGet, path, nil).want(t, "GET "+path+" by the administrator", "", http.StatusOK)
		}
	})

	operations := listedOperations(t, s, administrator)
	t.Run("NoSuccessWithoutSignIn", func(t *testing.T) {
		for _, operation := range operations {
			if slices.Contains(forAnyoneByDesign, operation) {
				continue
			}
			if status := sweepCall(t, s, "", operation); status >= 200 && status < 300 {
				t.Errorf("%s answered %d to a call with no sign-in", operation, status)
			}
		}
	})
	t.Run("AdministrationRefusesOthers", func(t *testing.T) {
		called := 0
		for _, operation := range operations {
			if _, path, _ := strings.Cut(operation, " "); !strings.HasPrefix(path, "/admin/") {
				continue
			}
			called++
			if status := sweepCall(t, s, member.token, operation); status >= 200 && status < 300 {
				t.Errorf("%s answered %d to a signed-in person who isn't the administrator", operation, status)
			}
		}
		if called < 50 {
			t.Fatalf("the API lists %d operations of the administration, fewer than it has", called)
		}
	})
	t.Run("EveryRouteHasAClass", func(t *testing.T) {
		raw, err := os.ReadFile(s.server.log)
		if err != nil {
			t.Fatal(err)
		}
		if line := regexp.MustCompile(`(?m)^.*native routes? (have|has) no class.*$`).Find(raw); line != nil {
			t.Fatalf("the server named routes it refuses for having no class as it started: %s", line)
		}
	})
}

// forAnyoneByDesign are the listed operations that do what they are asked
// for with no sign-in at all, as they are meant to: the ways to sign in or
// to ask for a sign-in, what a sign-in or setup screen reads first, the
// setup's answers to a screen still waiting on it, the documents Leafen
// publishes for other programs, and where a tab a screen opened ahead goes
// (opened_tabs.go), which a sign-in's screen opens too and the browser that
// opened it alone is sent by. A route is added here only on purpose, as a
// route open to anyone is a choice.
var forAnyoneByDesign = []string{
	"GET /auth/address-handoff/arrive",
	"POST /auth/administrator-code",
	"POST /auth/agent-sign-in",
	"POST /auth/agent-sign-in/cancel",
	"GET /auth/passkeys",
	"GET /auth/providers",
	"GET /auth/providers/{provider}/callback",
	"POST /auth/providers/{provider}/callback",
	"GET /auth/providers/{provider}/start",
	"GET /auth/reauth/start",
	"POST /auth/saml/acs",
	"GET /auth/saml/{providerId}/start",
	"POST /auth/signup-invitation",
	"GET /setup/status",
	"POST /setup/agent-start",
	"POST /setup/restore/agent/status",
	"GET /mcp-services/oauth/client-metadata",
	"GET /notion-migration-formats/progress",
	"GET /notion-migration-formats/reading",
	"OPTIONS /server-move/in/{id}/dav/{path...}",
	"POST /opened-tabs/{tab}",
}

// listedOperations are the operations the API lists, each "METHOD /path".
func listedOperations(t *testing.T, s *accessSite, person accessPerson) []string {
	t.Helper()
	var list struct {
		Operations []struct {
			ID string `json:"id"`
		} `json:"operations"`
	}
	s.call(t, person.token, http.MethodGet, "/operations?detail=list", nil).want(t, "listing the operations", "", http.StatusOK).into(t, &list)
	operations := []string{}
	for _, operation := range list.Operations {
		operations = append(operations, operation.ID)
	}
	if len(operations) < 500 {
		t.Fatalf("the API lists %d operations, fewer than it has", len(operations))
	}
	return operations
}

var pathValue = regexp.MustCompile(`\{[^}]+\}`)

// sweepCall calls an operation with made-up values in its path and an empty
// body, as the token's person (none when ""), and answers its status; one
// that doesn't answer in time fails the check.
func sweepCall(t *testing.T, s *accessSite, token, operation string) int {
	t.Helper()
	method, path, _ := strings.Cut(operation, " ")
	path = pathValue.ReplaceAllString(path, "made-up")
	var body io.Reader
	if method != http.MethodGet && method != http.MethodHead && method != http.MethodDelete && method != http.MethodOptions {
		body = strings.NewReader("{}")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, s.origin+apiPath+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Errorf("%s: %v", operation, err)
		return 0
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20))
	return response.StatusCode
}
