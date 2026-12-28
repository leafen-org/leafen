package app

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// A service's workspaces each have one primary owner, who alone hands that
// seat on. Once they are gone, or sign in no more, nobody in the workspace
// can: the server's owner does it here, for a service that has such a seat
// (account.WorkspaceOwners), and reads nothing of the workspace but its
// name, and its people's names and roles. The server's other administrators
// neither do it nor see the list.

const (
	administratorServiceWorkspacesPath = apiRoot + "/admin/services/{service}/workspaces"
	// serverAuditServiceOwner starts the audit log's line of a workspace
	// handed on, the service's name after it: from is the workspace's name
	// and to who its primary owner is now ("user:<id>").
	serverAuditServiceOwner = "service_owner."
	// administratorServiceHeirsMost is how many of those a workspace may be
	// handed on to one answer holds.
	administratorServiceHeirsMost = 50
	serviceOwnerOnlyMessage       = "Only the server's owner transfers a workspace of one of its services."
)

// serviceOwnerAction is what a proof for handing a workspace on names.
func serviceOwnerAction(service, workspace, member string) string {
	return "server.workspace-owner:" + service + ":" + workspace + ":" + member
}

// ownedService is the service a request names whose workspaces have a seat of
// primary owner, asked by the server's owner; ok false once it answered why
// not.
func ownedService(event *core.RequestEvent) (Service, *core.Record, bool, error) {
	user, administers := administratorOfRequest(event)
	if !administers {
		return Service{}, nil, false, nil
	}
	if err := refuseUnlessServerOwner(event.App, user.Id); errors.Is(err, errAdministratorServerOwnerOnly) {
		return Service{}, nil, false, apiError(event, http.StatusForbidden, errorCodeAdministratorServerOwnerOnly, serviceOwnerOnlyMessage)
	} else if err != nil {
		return Service{}, nil, false, apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the server's owner.", err)
	}
	name := event.Request.PathValue("service")
	at := slices.IndexFunc(mountedServices, func(service Service) bool { return service.Name == name && service.WorkspaceOwners.HandOn != nil })
	if at < 0 {
		return Service{}, nil, false, apiError(event, http.StatusNotFound, errorCodeInvalidInput, "No service of this name has workspaces with a primary owner.")
	}
	if ServiceOn(name) && !serviceCaughtUp(event.Request.Context(), event.App, event.Request, name) {
		return Service{}, nil, false, serverBusy(event)
	}
	if !ServiceOn(name) || !serviceAnswers(event.Request.Context(), mountedServices[at]) {
		return Service{}, nil, false, apiError(event, http.StatusConflict, errorCodeAdministratorSettingsConflict, serviceTitle(name)+" is off, or not answering now.")
	}
	return mountedServices[at], user, true, nil
}

// administratorServiceWorkspaceOf is a workspace as the answers have it.
func administratorServiceWorkspaceOf(one account.OwnedWorkspace) administratorServiceWorkspace {
	return administratorServiceWorkspace{ID: one.ID, Name: one.Name, Owner: one.Owner, OwnerActs: one.OwnerActs}
}

func listAdministratorServiceWorkspaces(event *core.RequestEvent) error {
	service, _, ok, err := ownedService(event)
	if !ok {
		return err
	}
	workspaces, err := service.WorkspaceOwners.List(event.Request.Context())
	if err != nil {
		return serviceWorkspaceError(event, err)
	}
	list := administratorServiceWorkspaceList{Items: []administratorServiceWorkspace{}}
	for _, one := range workspaces {
		list.Items = append(list.Items, administratorServiceWorkspaceOf(one))
	}
	return event.JSON(http.StatusOK, list)
}

func listAdministratorServiceHeirs(event *core.RequestEvent) error {
	service, user, ok, err := ownedService(event)
	if !ok {
		return err
	}
	heirs, err := service.WorkspaceOwners.Heirs(event.Request.Context(), account.HeirsAsked{Workspace: event.Request.PathValue("serviceWorkspaceId"), By: user.Id,
		Find: event.Request.URL.Query().Get("query"), Most: administratorServiceHeirsMost})
	if err != nil {
		return serviceWorkspaceError(event, err)
	}
	list := administratorServiceHeirList{Workspace: administratorServiceWorkspaceOf(heirs.Workspace), Items: []administratorServiceHeir{}, Alone: heirs.Alone, More: heirs.More}
	for _, one := range heirs.People {
		heir := administratorServiceHeir{ID: one.ID, Name: one.Name, Role: one.Role, FullName: one.FullName, Apart: one.Apart}
		if one.Joined > 0 {
			heir.JoinedAt = time.Unix(one.Joined, 0).UTC().Format(time.RFC3339)
		}
		list.Items = append(list.Items, heir)
	}
	return event.JSON(http.StatusOK, list)
}

// handOnAdministratorServiceWorkspace makes a member of one of a service's
// workspaces its primary owner: asked by the server's owner, who shows again
// it is them, or by their agent with their yes. The workspace's record and
// the server's audit log both have a line of it, or it isn't done.
func handOnAdministratorServiceWorkspace(event *core.RequestEvent) error {
	service, user, ok, err := ownedService(event)
	if !ok {
		return err
	}
	input := administratorServiceOwnerInput{}
	if err := event.BindBody(&input); err != nil || strings.TrimSpace(input.NewOwnerID) == "" {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check who the workspace goes to.",
			"newOwnerId is one of the items GET …/heirs answers"))
	}
	workspace, member := event.Request.PathValue("serviceWorkspaceId"), strings.TrimSpace(input.NewOwnerID)
	if _, keyed := userKeyOf(event); keyed {
		// One it would be refused for isn't asked about.
		if err := heirAsked(event.Request.Context(), service, workspace, user.Id, member); err != nil {
			return serviceWorkspaceError(event, err)
		}
		if asked, err := askBeforeActing(event); asked {
			return err
		}
	} else if !reauthProofsOf(event.App).take(user.Id, reauthProofFor{sessionID: currentBrowserSessionID(event), action: serviceOwnerAction(service.Name, workspace, member)},
		strings.TrimSpace(event.Request.Header.Get(account.ReauthHeader)), reauthNow()) {
		return apiError(event, http.StatusForbidden, errorCodeReauthRequired, "Confirm it's you first.")
	}
	through := serverAuditThrough(event.App)
	told, err := service.WorkspaceOwners.HandOn(event.Request.Context(), account.WorkspaceHandOn{Workspace: workspace, To: member,
		By: account.Account{UserID: user.Id, Name: user.GetString("name"), Email: visibleAccountEmail(user.Email())},
		Keep: func(handed account.OwnedWorkspace, to string) error {
			return insertServerAuditDetails(event.App, user.Id, serverAuditServiceOwner+service.Name, handed.Name, "user:"+to, through)
		}})
	if err != nil {
		return serviceWorkspaceError(event, err)
	}
	keptOwnAuditLine(event)
	// Those it is about hear of it, whoever asked staying for it or not.
	told(context.WithoutCancel(event.Request.Context()))
	return listAdministratorServiceWorkspaces(event)
}

// heirAsked is why a workspace wouldn't be handed on to someone, nil where it
// would.
func heirAsked(ctx context.Context, service Service, workspace, by, member string) error {
	heirs, err := service.WorkspaceOwners.Heirs(ctx, account.HeirsAsked{Workspace: workspace, By: by})
	if err != nil {
		return err
	}
	switch {
	case member == heirs.Asker:
		return account.ErrOtherHeirs
	case !slices.ContainsFunc(heirs.People, func(one account.Heir) bool { return one.ID == member }):
		return account.ErrNotAnHeir
	}
	return nil
}

// What the owner's agent asks them, and reads of the three routes.
const serviceOwnerOperation = "PUT /admin/services/{service}/workspaces/{serviceWorkspaceId}/owner"

func init() {
	mcpActionNames[serviceOwnerOperation] = mcpWords{"워크스페이스 소유권 넘기기", "Transfer a workspace’s ownership"}
	mcpActionFieldNames["newOwnerId"] = mcpWords{"새 주 소유자", "New primary owner"}
	mcpActionPathNamed["serviceWorkspaceId"] = true
	mcpActionAskEffects[serviceOwnerOperation] = mcpWords{
		"새 주 소유자는 워크스페이스를 지울 수 있고, 사람들의 DM과 비공개 채널까지 내보낼 수 있습니다. 되돌리려면 새 주 소유자가 다시 넘겨야 합니다. " +
			"앞 주 소유자와 새 주 소유자, 워크스페이스의 관리자들에게 알리고, 워크스페이스와 서버의 감사 로그에 남습니다. 에이전트가 할 때는 언제나 사람에게 묻습니다.",
		"Its new primary owner may delete the workspace, and export its people’s direct messages and private channels too. Only they can transfer it again. " +
			"The former primary owner, the new one and the workspace’s admins are told, and the audit logs of the workspace and of the server keep it. An agent doing it always asks you."}
	nativeOperationNotes[nativeOperationShape("GET /admin/services/{service}/workspaces")] = "For the server’s owner alone, and a service whose workspaces " +
		"have a primary owner (messenger): each workspace’s name and its primary owner’s, ownerActs false where they left or their account may not act. " +
		"Nothing in a workspace is read here."
	nativeOperationNotes[nativeOperationShape("GET /admin/services/{service}/workspaces/{serviceWorkspaceId}/heirs")] = "Its active full members, by name and role, " +
		"but its primary owner; query keeps to names that hold it. Those of one name have fullName and joinedAt too, and apart — their address, or their ID — where those are the same. The server’s owner isn’t among them, unless nobody else is (alone)."
	nativeOperationNotes[nativeOperationShape(serviceOwnerOperation)] = "newOwnerId is an item of the workspace’s heirs. For a workspace whose primary owner " +
		"is gone or can’t log in; one who can transfers it in the service itself. The server’s owner takes it over themselves only where it has no other active full member."
}

// serviceNamed is the name a question says of one of a service's workspaces,
// or of who it goes to, to the server's owner alone.
func (namer *mcpActionNamer) serviceNamed(field, id string, values [][2]string) (string, bool) {
	// dropped read: names in the question's words only; unread, the ID goes unnamed
	if refuseUnlessServerOwner(namer.app, namer.personID) != nil {
		return "", false
	}
	in := map[string]string{}
	for _, value := range values {
		in[value[0]] = value[1]
	}
	at := slices.IndexFunc(mountedServices, func(service Service) bool {
		return service.Name == in["service"] && service.WorkspaceOwners.HandOn != nil
	})
	if at < 0 || !ServiceOn(in["service"]) {
		return "", false
	}
	// dropped read: as above
	heirs, err := mountedServices[at].WorkspaceOwners.Heirs(context.Background(), account.HeirsAsked{Workspace: in["serviceWorkspaceId"], By: namer.personID})
	if err != nil {
		return "", false
	}
	if field == "serviceWorkspaceId" {
		return heirs.Workspace.Name, heirs.Workspace.Name != ""
	}
	who := slices.IndexFunc(heirs.People, func(one account.Heir) bool { return one.ID == id })
	if who < 0 {
		return "", false
	}
	return heirCalled(heirs.People[who], personLocation(namer.app, namer.personID)), true
}

// heirCalled is what a question calls one a workspace goes to: their name,
// and, of two who go by one, what tells them apart in the list.
func heirCalled(heir account.Heir, zone *time.Location) string {
	apart := []string{}
	if heir.FullName != "" {
		apart = append(apart, heir.FullName)
	}
	if heir.Joined > 0 {
		apart = append(apart, time.Unix(heir.Joined, 0).In(zone).Format(time.DateOnly))
	}
	if heir.Apart != "" {
		apart = append(apart, heir.Apart)
	}
	if len(apart) == 0 {
		return heir.Name
	}
	return heir.Name + " (" + strings.Join(apart, " · ") + ")"
}

func serviceWorkspaceError(event *core.RequestEvent, err error) error {
	switch {
	case errors.Is(err, account.ErrNoSuchWorkspace):
		return apiError(event, http.StatusNotFound, errorCodeAdministratorWorkspaceNotFound, "The service has no such workspace.")
	case errors.Is(err, account.ErrNotAnHeir):
		return apiError(event, http.StatusConflict, errorCodeAdministratorWorkspaceHeirRefused,
			"A workspace goes to one of its active full members (GET …/heirs lists them): not a guest, someone deactivated or only invited, or its primary owner.")
	case errors.Is(err, account.ErrOtherHeirs):
		return apiError(event, http.StatusConflict, errorCodeAdministratorWorkspaceOtherHeirs,
			"You can take a workspace over yourself only when it has no other active full member: its primary owner can export what its people wrote to each other.")
	}
	return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't reach the service's workspaces.", err)
}
