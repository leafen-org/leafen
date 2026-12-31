package smoke

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// TestOnlyTheCompanyLetsSomeoneIn holds Leafen to who it takes for one of the
// organization's people: whoever the organization itself let in. Someone from
// outside, here for a page shared with them, may start a workspace and add
// others to it, invite new people to it or administer its organization, and
// none of that opens to anyone what is open to the whole organization, nor
// closes it to one of its people. One of its people adding them does.
//
// The organization making one of its people a guest closes it to them, though
// they have a workspace of their own, until it makes them a member again; one
// of its people doing so in an organization they started closes nothing.
func TestOnlyTheCompanyLetsSomeoneIn(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t), everyService, "LEAFEN_RATE_LIMIT_PROFILE=test")
	administrator := s.claimFirstAdministrator(t, "Company Administrator", "")
	colleague := s.account(t, administrator, "Colleague")
	company := s.firstWorkspace(t, administrator)

	// A folder of the drive's, open to the whole organization.
	drive := func(person accessPerson, method, path string, body, into any) int {
		t.Helper()
		status, err := request(method, s.origin+"/drive/v3/files"+path, person.token, body, into)
		if err != nil && status == 0 {
			t.Fatal(err)
		}
		return status
	}
	var folder struct {
		ID string `json:"id"`
	}
	if status := drive(administrator, http.MethodPost, "?fields=id",
		map[string]any{"name": "Open to all", "mimeType": "application/vnd.google-apps.folder"}, &folder); status != http.StatusOK {
		t.Fatalf("the folder answered %d", status)
	}
	if status := drive(administrator, http.MethodPost, "/"+folder.ID+"/permissions",
		map[string]any{"type": "domain", "role": "reader"}, nil); status != http.StatusOK {
		t.Fatalf("opening the folder to the organization answered %d", status)
	}
	// Who opens it, once the drive has read who the accounts are again.
	opens := func(what string, person accessPerson, want bool) {
		t.Helper()
		wanted := http.StatusNotFound
		if want {
			wanted = http.StatusOK
		}
		var status int
		for until := time.Now().Add(15 * time.Second); time.Now().Before(until); time.Sleep(300 * time.Millisecond) {
			if status = drive(person, http.MethodGet, "/"+folder.ID, nil, nil); status == wanted {
				return
			}
		}
		t.Errorf("%s: what is open to the organization answered %d, want %d", what, status, wanted)
	}
	// Still so after the drive has read them again.
	keeps := func(what string, person accessPerson, want bool) {
		t.Helper()
		time.Sleep(3 * time.Second)
		opens(what, person, want)
	}

	outsider := func(name string) accessPerson {
		t.Helper()
		var page struct {
			ID   string `json:"id"`
			Page struct {
				ID string `json:"id"`
			} `json:"page"`
		}
		s.call(t, administrator.token, http.MethodPost, "/pages", map[string]any{
			"requestId": accessRequestID("page"), "workspaceId": company, "title": "Shared with " + name, "parentId": "",
		}).want(t, "a page to share", "", http.StatusOK, http.StatusCreated).into(t, &page)
		if page.ID == "" {
			page.ID = page.Page.ID
		}
		var link struct {
			URL string `json:"url"`
		}
		s.call(t, administrator.token, http.MethodPost, "/workspaces/"+company+"/page-guest-links",
			map[string]any{"pageIds": []string{page.ID}, "role": "view"}).want(t, "a guest's link", "", http.StatusOK, http.StatusCreated).into(t, &link)
		return s.comesByInvitation(t, link.URL, name)
	}
	starts := func(person accessPerson, name string) string {
		t.Helper()
		var made struct {
			ID string `json:"id"`
		}
		s.call(t, person.token, http.MethodPost, "/workspaces", map[string]any{"requestId": accessRequestID("workspace"), "name": name, "skipDefaultPages": true}).
			want(t, name, "", http.StatusOK, http.StatusCreated).into(t, &made)
		return made.ID
	}
	adds := func(person accessPerson, workspace string, whom accessPerson) {
		t.Helper()
		s.call(t, person.token, http.MethodPut, fmt.Sprintf("/workspaces/%s/members/%s", workspace, whom.id), map[string]any{"role": "member"}).
			want(t, person.name+" adding "+whom.name, "", http.StatusOK, http.StatusCreated)
	}

	first, second, third := outsider("First outsider"), outsider("Second outsider"), outsider("Third outsider")
	opens("the administrator's colleague", colleague, true)
	opens("someone a page was shared with", second, false)

	firsts := starts(first, "First's")
	adds(first, firsts, second)
	adds(second, starts(second, "Second's"), third)
	adds(first, firsts, colleague)
	var invited struct {
		URL string `json:"url"`
	}
	s.call(t, first.token, http.MethodPost, "/workspaces/"+firsts+"/name-invitations", map[string]any{"name": "Newcomer"}).
		want(t, "an outsider's invitation", "", http.StatusOK, http.StatusCreated).into(t, &invited)
	newcomer := s.comesByInvitation(t, invited.URL, "Newcomer")
	keeps("someone from outside added by another", second, false)
	keeps("whom that one added", third, false)
	keeps("someone new an outsider invited", newcomer, false)
	keeps("a colleague an outsider added", colleague, true)

	adds(colleague, starts(colleague, "Colleague's"), second)
	opens("someone from outside a colleague added", second, true)
	opens("whom that one had added", third, true)
	keeps("whoever no one of the organization added", first, false)

	// role makes someone a member or a guest of a workspace's organization.
	role := func(person accessPerson, workspace string, whom accessPerson, role string) {
		t.Helper()
		organization := s.kept(t, "SELECT organization FROM leafen_workspaces WHERE id = ?", workspace)
		var now struct {
			Organization struct {
				Revision int64 `json:"revision"`
			} `json:"organization"`
		}
		s.call(t, person.token, http.MethodGet, "/organizations/"+organization+"/settings-snapshot", nil).
			want(t, "the organization's settings", "", http.StatusOK).into(t, &now)
		s.call(t, person.token, http.MethodPost, "/organizations/"+organization+"/settings-mutations", map[string]any{
			"requestId": accessRequestID("role"), "expectedRevision": now.Organization.Revision, "action": "member_role", "value": role,
			"targetId": s.kept(t, "SELECT id FROM leafen_organization_memberships WHERE organization = '"+organization+"' AND user = ?", whom.id),
		}).want(t, person.name+" making "+whom.name+" a "+role, "", http.StatusOK)
	}
	leaver, bystander := s.account(t, administrator, "Leaver"), s.account(t, administrator, "Bystander")
	starts(leaver, "Leaver's")
	adds(administrator, company, leaver)
	opens("a colleague with a workspace of their own", leaver, true)
	role(administrator, company, leaver, "guest")
	opens("whom the organization made a guest", leaver, false)
	role(administrator, company, leaver, "member")
	opens("whom the organization made a member again", leaver, true)

	bystanders := starts(colleague, "Colleague's second")
	adds(colleague, bystanders, bystander)
	role(colleague, bystanders, bystander, "guest")
	keeps("whom a colleague made a guest of an organization of theirs", bystander, true)
}

// comesByInvitation makes an account by an invitation's link, with a name
// alone.
func (s *accessSite) comesByInvitation(t *testing.T, link, name string) accessPerson {
	t.Helper()
	_, code, _ := strings.Cut(link, "#invitation=")
	code, err := url.QueryUnescape(code)
	if err != nil || code == "" {
		t.Fatalf("%s: the invitation %q carries no code: %v", name, link, err)
	}
	var came struct {
		Token string `json:"token"`
		User  struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	s.call(t, "", http.MethodPost, "/auth/invitation/join", map[string]any{"invitation": code, "name": name}).
		want(t, name+" coming by an invitation", "", http.StatusOK, http.StatusCreated).into(t, &came)
	return accessPerson{name: name, id: came.User.ID, token: came.Token}
}
