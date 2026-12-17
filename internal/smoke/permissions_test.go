package smoke

import (
	"net/http"
	"slices"
	"testing"
)

// realm is what the walk through who may do what hands on: one server, its
// administrator (the owner of the first workspace), two members of that
// workspace, someone a page is shared with by email (a guest), someone with
// an account on the server and nothing shared (an outsider), and the
// workspace's pages, database and file.
type realm struct {
	site                                  *accessSite
	owner, member, colleague, guest, away accessPerson
	workspaceID                           string

	privatePage, sharedPage, guestPage string
	sourceID, titleID                  string
	fileID                             string
	teamID, teamPage                   string
	// connected is the member's agent.
	connected memberAgent
}

// TestPermissionsAndSharing holds Leafen to what its roles promise: a
// private page is its owner's alone; a page shared with someone gives them
// what its role says and no more — to read, to comment, to edit — and the
// page's comments, database and files go with it; taking a share back takes
// all of it back; a guest reaches only what was shared with them, and
// someone outside the workspace nothing; only the workspace's owners add its
// members; a page's public web link is read without an account, and gives
// the people of its organization the link's role, until it is turned off; a
// teamspace's pages are its members'; and an agent's key or MCP connection
// never reaches past the person who connected it. Each step goes on from
// what the one before it made.
func TestPermissionsAndSharing(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the walk starts the server program; skipped with -short")
	}
	r := &realm{site: startAccessSite(t, program(t))}
	steps := []struct {
		name string
		run  func(*testing.T)
	}{
		{"PeopleAndTheirWorkspace", r.peopleAndTheirWorkspace},
		{"PrivatePageStaysItsOwners", r.privatePageStaysItsOwners},
		{"ViewerReadsOnly", r.viewerReadsOnly},
		{"CommenterComments", r.commenterComments},
		{"EditorEdits", r.editorEdits},
		{"FilesGoWithTheirPage", r.filesGoWithTheirPage},
		{"TakingAShareBackTakesItAll", r.takingAShareBackTakesItAll},
		{"GuestReachesOnlyWhatIsShared", r.guestReachesOnlyWhatIsShared},
		{"OutsiderReachesNothing", r.outsiderReachesNothing},
		{"OnlyOwnersAddMembers", r.onlyOwnersAddMembers},
		{"PublicWebLinkUntilTurnedOff", r.publicWebLinkUntilTurnedOff},
		{"TeamspacePagesAreItsMembers", r.teamspacePagesAreItsMembers},
		{"AgentKeyIsItsPersons", r.agentKeyIsItsPersons},
		{"MCPConnectionIsItsPersons", r.mcpConnectionIsItsPersons},
		{"KeyLosesWhatItsPersonLoses", r.keyLosesWhatItsPersonLoses},
	}
	for _, step := range steps {
		if !t.Run(step.name, step.run) {
			t.Fatalf("the walk stopped at %s", step.name)
		}
	}
}

// The first administrator owns the first workspace; they add two of the
// accounts they make to it, and make two more that are in no workspace.
func (r *realm) peopleAndTheirWorkspace(t *testing.T) {
	s := r.site
	r.owner = s.claimFirstAdministrator(t, "Owner Person", "")
	r.workspaceID = s.firstWorkspace(t, r.owner)
	r.member = s.account(t, r.owner, "Member Person")
	r.colleague = s.account(t, r.owner, "Colleague Person")
	r.guest = s.account(t, r.owner, "Guest Person")
	r.away = s.account(t, r.owner, "Outside Person")
	for _, person := range []accessPerson{r.member, r.colleague} {
		s.call(t, r.owner.token, http.MethodPut, "/workspaces/"+r.workspaceID+"/members/"+person.id, map[string]any{"role": "member"}).
			want(t, "adding "+person.name, "", http.StatusCreated)
		if workspace := s.firstWorkspace(t, person); workspace != r.workspaceID {
			t.Fatalf("%s's start lists the workspace %s, not the one they were added to", person.name, workspace)
		}
	}
}

// A page the owner makes is theirs alone until they share it: members of
// the same workspace and an outsider are told it isn't there, and no one
// signed out is let in at all.
func (r *realm) privatePageStaysItsOwners(t *testing.T) {
	s := r.site
	r.privatePage = r.newPage(t, r.owner, "Private page", "")
	r.writeText(t, r.owner, r.privatePage, "Only the owner reads this.").want(t, "the owner writing", "", http.StatusCreated, http.StatusOK)
	s.call(t, r.owner.token, http.MethodGet, "/pages/"+r.privatePage, nil).want(t, "the owner reading", "", http.StatusOK)
	for _, person := range []accessPerson{r.member, r.colleague, r.away} {
		s.call(t, person.token, http.MethodGet, "/pages/"+r.privatePage, nil).
			want(t, person.name+" reading the private page", "LEAFEN_PAGE_NOT_FOUND", http.StatusNotFound)
		s.call(t, person.token, http.MethodGet, "/pages/"+r.privatePage+"/content-graph", nil).
			want(t, person.name+" reading its content", "", http.StatusNotFound)
		if answer := r.writeText(t, person, r.privatePage, "Written by someone else."); answer.ok() {
			t.Fatalf("%s wrote in the owner's private page: %s", person.name, answer)
		}
	}
	s.call(t, "", http.MethodGet, "/pages/"+r.privatePage, nil).
		want(t, "reading signed out", "LEAFEN_UNAUTHORIZED", http.StatusUnauthorized)
}

// Shared to view, a page is read with its database's rows, and nothing in
// it is changed: no text, no row, no comment, no share of the reader's own.
func (r *realm) viewerReadsOnly(t *testing.T) {
	s := r.site
	r.sharedPage = r.newPage(t, r.owner, "Shared page", "")
	r.writeText(t, r.owner, r.sharedPage, "Shared with a member.").want(t, "the owner writing", "", http.StatusCreated, http.StatusOK)
	r.sourceID, r.titleID = r.addDatabase(t, r.owner, r.sharedPage, "Owner's row")
	r.share(t, r.owner, r.sharedPage, map[string]any{"action": "grant_permission", "principalType": "user", "principalId": r.member.id, "role": "view"})

	s.call(t, r.member.token, http.MethodGet, "/pages/"+r.sharedPage, nil).want(t, "the viewer reading", "", http.StatusOK)
	if titles := r.rowTitles(t, r.member, r.sharedPage); !slices.Equal(titles, []string{"Owner's row"}) {
		t.Fatalf("the viewer's query answered the rows %q", titles)
	}
	r.writeText(t, r.member, r.sharedPage, "A viewer's text.").want(t, "the viewer writing", "LEAFEN_PERMISSION_DENIED", http.StatusForbidden)
	if answer := r.addRow(t, r.member, r.sharedPage, "A viewer's row"); answer.ok() {
		t.Fatalf("the viewer added a row: %s", answer)
	}
	r.comment(t, r.member, r.sharedPage, "A viewer's comment.").want(t, "the viewer commenting", "", http.StatusForbidden)
	if answer := r.shareAnswer(t, r.member, r.sharedPage, map[string]any{
		"action": "grant_permission", "principalType": "user", "principalId": r.colleague.id, "role": "view",
	}); answer.ok() {
		t.Fatalf("the viewer shared the page on: %s", answer)
	}
	s.call(t, r.colleague.token, http.MethodGet, "/pages/"+r.sharedPage, nil).
		want(t, "a member it isn't shared with reading", "LEAFEN_PAGE_NOT_FOUND", http.StatusNotFound)
}

// Shared to comment, the reader comments, and still changes nothing else.
func (r *realm) commenterComments(t *testing.T) {
	r.changeRole(t, r.sharedPage, r.member.id, "comment")
	r.comment(t, r.member, r.sharedPage, "A commenter's comment.").want(t, "the commenter commenting", "", http.StatusCreated)
	r.writeText(t, r.member, r.sharedPage, "A commenter's text.").want(t, "the commenter writing", "LEAFEN_PERMISSION_DENIED", http.StatusForbidden)
	if answer := r.addRow(t, r.member, r.sharedPage, "A commenter's row"); answer.ok() {
		t.Fatalf("the commenter added a row: %s", answer)
	}
}

// Shared to edit, the reader writes text and adds rows.
func (r *realm) editorEdits(t *testing.T) {
	r.changeRole(t, r.sharedPage, r.member.id, "edit")
	r.writeText(t, r.member, r.sharedPage, "An editor's text.").want(t, "the editor writing", "", http.StatusCreated, http.StatusOK)
	r.addRow(t, r.member, r.sharedPage, "An editor's row").want(t, "the editor adding a row", "", http.StatusCreated, http.StatusOK)
	if titles := r.rowTitles(t, r.owner, r.sharedPage); !slices.Contains(titles, "An editor's row") {
		t.Fatalf("the owner's query answered the rows %q, without the editor's", titles)
	}
}

// A file in a page is read by whoever reads the page, and by no one else.
func (r *realm) filesGoWithTheirPage(t *testing.T) {
	s := r.site
	r.fileID = r.uploadFile(t, r.owner, r.sharedPage, "notes.txt", "A file in the shared page.")
	r.placeFile(t, r.owner, r.sharedPage, r.fileID)
	if body := r.readFile(t, r.member, r.fileID).want(t, "the member reading the file", "", http.StatusOK); string(body.raw) != "A file in the shared page." {
		t.Fatalf("the member read the file as %q", body.raw)
	}
	for _, person := range []accessPerson{r.colleague, r.away} {
		r.readFile(t, person, r.fileID).want(t, person.name+" reading the file", "LEAFEN_FILE_NOT_FOUND", http.StatusNotFound)
	}
	r.readFile(t, accessPerson{}, r.fileID).want(t, "reading the file signed out", "LEAFEN_UNAUTHORIZED", http.StatusUnauthorized)
	s.call(t, r.colleague.token, http.MethodGet, "/pages/"+r.sharedPage+"/comments", nil).
		want(t, "a member it isn't shared with reading its comments", "", http.StatusNotFound, http.StatusForbidden)
}

// Taking a share back takes back the page, its content, its comments, its
// database and its files at once.
func (r *realm) takingAShareBackTakesItAll(t *testing.T) {
	s := r.site
	state := r.shareState(t, r.owner, r.sharedPage)
	permission := ""
	for _, each := range state.Permissions {
		if each.PrincipalID == r.member.id {
			permission = each.ID
		}
	}
	if permission == "" {
		t.Fatalf("the page's sharing names no share with the member: %+v", state.Permissions)
	}
	r.share(t, r.owner, r.sharedPage, map[string]any{"action": "remove_permission", "permissionId": permission})
	for _, path := range []string{"/pages/" + r.sharedPage, "/pages/" + r.sharedPage + "/content-graph", "/pages/" + r.sharedPage + "/comments"} {
		if answer := s.call(t, r.member.token, http.MethodGet, path, nil); answer.ok() {
			t.Fatalf("after the share was taken back, GET %s answered the member %s", path, answer)
		}
	}
	r.readFile(t, r.member, r.fileID).want(t, "the member reading the file after", "LEAFEN_FILE_NOT_FOUND", http.StatusNotFound)
	s.call(t, r.member.token, http.MethodPost, "/pages/"+r.sharedPage+"/database-query", r.rowQuery()).
		want(t, "the member querying the database after", "", http.StatusNotFound, http.StatusForbidden)
}

// Shared by email with someone outside the workspace, a page makes them its
// guest: they reach that page as its role says, and nothing else of the
// workspace — no other page, not its people.
func (r *realm) guestReachesOnlyWhatIsShared(t *testing.T) {
	s := r.site
	r.guestPage = r.newPage(t, r.owner, "Guest page", "")
	r.share(t, r.owner, r.guestPage, map[string]any{"action": "grant_permission", "principalType": "email", "principalId": r.guest.email, "role": "edit"})
	s.call(t, r.guest.token, http.MethodGet, "/pages/"+r.guestPage, nil).want(t, "the guest reading", "", http.StatusOK)
	r.writeText(t, r.guest, r.guestPage, "A guest's text.").want(t, "the guest writing", "", http.StatusCreated, http.StatusOK)
	var start struct {
		Workspaces []struct {
			ID    string `json:"id"`
			Guest bool   `json:"guest"`
		} `json:"workspaces"`
		Pages []struct {
			ID string `json:"id"`
		} `json:"pages"`
	}
	s.call(t, r.guest.token, http.MethodGet, "/bootstrap", nil).want(t, "the guest's start", "", http.StatusOK).into(t, &start)
	if len(start.Workspaces) != 1 || start.Workspaces[0].ID != r.workspaceID || !start.Workspaces[0].Guest {
		t.Fatalf("the guest's start lists the workspaces %+v, not the one as its guest", start.Workspaces)
	}
	for _, page := range start.Pages {
		if page.ID != r.guestPage {
			t.Fatalf("the guest's start lists the page %s, which wasn't shared with them", page.ID)
		}
	}
	for _, page := range []string{r.privatePage, r.sharedPage} {
		s.call(t, r.guest.token, http.MethodGet, "/pages/"+page, nil).
			want(t, "the guest reading another page", "LEAFEN_PAGE_NOT_FOUND", http.StatusNotFound)
	}
	s.call(t, r.guest.token, http.MethodGet, "/workspaces/"+r.workspaceID+"/members", nil).
		want(t, "the guest listing the members", "LEAFEN_WORKSPACE_NOT_FOUND", http.StatusNotFound)
}

// Someone with an account on the server and nothing shared reaches nothing
// of the workspace, and hears only that it isn't there.
func (r *realm) outsiderReachesNothing(t *testing.T) {
	s := r.site
	workspace := "/workspaces/" + r.workspaceID
	for _, path := range []string{workspace + "/members", workspace + "/teamspaces", workspace + "/trash"} {
		s.call(t, r.away.token, http.MethodGet, path, nil).want(t, "the outsider reading "+path, "", http.StatusNotFound)
	}
	for _, page := range []string{r.privatePage, r.sharedPage, r.guestPage} {
		s.call(t, r.away.token, http.MethodGet, "/pages/"+page, nil).
			want(t, "the outsider reading a page", "LEAFEN_PAGE_NOT_FOUND", http.StatusNotFound)
		if answer := r.comment(t, r.away, page, "An outsider's comment."); answer.ok() {
			t.Fatalf("the outsider commented on a page: %s", answer)
		}
	}
	s.call(t, r.away.token, http.MethodPost, "/pages/"+r.sharedPage+"/database-query", r.rowQuery()).
		want(t, "the outsider querying the database", "", http.StatusNotFound, http.StatusForbidden)
	if answer := r.newPageAnswer(t, r.away, "An outsider's page", ""); answer.ok() {
		t.Fatalf("the outsider made a page in the workspace: %s", answer)
	}
	s.call(t, r.away.token, http.MethodPut, workspace+"/members/"+r.away.id, map[string]any{"role": "member"}).
		want(t, "the outsider adding themself", "LEAFEN_WORKSPACE_NOT_FOUND", http.StatusNotFound)
}

// A member doesn't add members or take one out; the owner does.
func (r *realm) onlyOwnersAddMembers(t *testing.T) {
	s := r.site
	members := "/workspaces/" + r.workspaceID + "/members/"
	s.call(t, r.member.token, http.MethodPut, members+r.away.id, map[string]any{"role": "member"}).
		want(t, "a member adding someone", "LEAFEN_PERMISSION_DENIED", http.StatusForbidden)
	s.call(t, r.member.token, http.MethodDelete, members+r.colleague.id, nil).
		want(t, "a member taking another out", "", http.StatusForbidden)
	s.call(t, r.away.token, http.MethodGet, "/workspaces/"+r.workspaceID+"/members", nil).
		want(t, "the outsider before being added", "LEAFEN_WORKSPACE_NOT_FOUND", http.StatusNotFound)
}
