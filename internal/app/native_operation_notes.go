package app

import (
	"fmt"
	"strings"
)

// The operations an agent does another way, each with that way: one whose
// answer is in a form only Leafen's app reads, with where an agent reads the
// same in words (2026-11-16: an agent called a page's content-graph changes
// to learn what changed and got the editor's base64 Yjs updates); a file's
// upload, which an MCP connection makes without its key (2026-11-26: an
// agent attaching a file found POST /files and wrote a script reading the
// connection's key from its settings to send it). The operations list gives
// the note beside the operation.
var nativeOperationNotes = map[string]string{}

func init() {
	const graphChanges = "The editor's sync: binary Yjs updates in base64, not for reading. " +
		"Read what changed in words with the MCP tool notion-get-version-changes, or the page's versions with GET /pages/{pageId}/history " +
		"and one version's changes with GET /pages/{pageId}/history/{versionId}/changes."
	// A person's key reaches their own store for the app it names
	// (appStorageRoute).
	nativeOperationNotes[nativeOperationShape("POST "+appPlatformStoragePath)] = "Your own lasting store for an app you may use, " +
		"what its screen keeps as storage; set and remove need content, and a connection limited to chosen apps reaches only theirs."
	nativeOperationNotes[nativeOperationShape("POST "+appPlatformMyGuestLinkMakePath)] = "A link that lets anyone who has it " +
		"into one of the app's guest rooms (its guests must be on) for up to a day, as the app's screen makes; the person is asked " +
		"once. The answer's id turns it off with DELETE /apps/{installId}/my-guest-links/{linkId}."
	nativeOperationNotes[nativeOperationShape("GET "+appPlatformMyGuestsPath)] = "The guests in an app's guest rooms now, " +
		"by the guest ID a report takes, with their room and link."
	nativeOperationNotes[nativeOperationShape("POST "+appPlatformMyGuestReportPath)] = "Reports one of those guests, as someone " +
		"using the app does at its screen, for the administrator (reason up to 500 characters); block also ends that guest's " +
		"session and keeps its address out of the link."
	nativeOperationNotes[nativeOperationShape("GET "+dataEpochChangePath)] = "Leave page out: only Leafen’s own screen asks about a page here, " +
		"for the copies a person's device keeps. Read a page itself to know whether you can."
	upload := fmt.Sprintf("From an MCP connection a file goes up without the connection's key: notion-create-file-upload gives an address "+
		"for one file of up to %s, to begin sending within %d minutes (curl -F 'file=@<path>' '<upload_url>'), whose file_upload_id is the file's fileId — "+
		"in a files property by the property's name (notion-update-page, POST /database-rows/{rowId}/page/values) or in a page's file block.",
		requestBodyAmount(fileTransferMaxFileBytes), int(mcpFileUploadCapabilityTTL.Minutes()))
	const serverGroups = "connectionId \"server\" makes a group of the server's own, which needs no SSO connection and holds any account " +
		"on the server: its administrators alone make and keep those. GET /admin/sso/company-groups?connection=server lists them."
	const groupPeople = "emails, add and remove take an account's ID for someone who has no email; GET /admin/sso/company-groups/{groupId}/candidates " +
		"finds people by name. addedGuests names the guests of the server a save put on the group: they open what the drive shares with it, " +
		"and join no messenger workspace by it."
	const groupDeleted = "What is shared with the group stops, and the people who joined messenger workspaces by it stay there. " +
		"To take them out too, disconnect the group from those workspaces before deleting it."
	const guestLinks = "stopped is why a link lets no one in right now though it isn't turned off, and is left out of one that does: guestsOff, " +
		"the organization's settings keep guests out; makerCannotInvite, the account that made it is turned off or may share none of its pages " +
		"with a guest; noPages, its pages are in the trash. It works again once that is over."
	const appGrants = "on false turns the app off there and keeps whom it is for; on true turns it on for them again, for everyone where no one was " +
		"chosen. everyone true gives it to everyone there; userIds and groupIds to them alone."
	const groupKept = "A workspace owner keeps every group of it; a member keeps the groups they own, those they make among them, " +
		"and the rest are refused with 403 (GET answers canManage). A company group is changed by no one here."
	for id, note := range map[string]string{
		"PUT " + organizationAppGrantSetPath:  appGrants,
		"PUT " + appPlatformInstallGrantsPath: appGrants,

		"POST /workspaces/{workspaceId}/groups": "Any member but a restricted one makes a group, and is its owner and in it from the first; " +
			"one a workspace owner makes has no owner, and only workspace owners keep it.",
		"PATCH /workspaces/{workspaceId}/groups/{groupId}": groupKept + " addOwners and removeOwners, a workspace owner's alone, " +
			"make people of the group its owners and members again.",
		"DELETE /workspaces/{workspaceId}/groups/{groupId}": groupKept,

		"PUT /admin/sso/company-groups/{groupId}/members": groupPeople,
		"DELETE /admin/sso/company-groups/{groupId}":      groupDeleted,

		pageGuestLinkListMethod + " " + pageGuestLinkListPath: guestLinks,

		"POST /admin/sso/connections/{connectionId}/company-groups": serverGroups,

		"GET /pages/{id}/content-graph/changes": graphChanges,
		"POST " + fileTransferDirectUploadPath:  upload,
		"POST " + fileTransferPreparePath:       upload,
	} {
		nativeOperationNotes[nativeOperationShape(id)] = note
	}
}

// nativeOperationNoteMakers make an operation's note as the list is read,
// ahead of its note above: one that gives a command of this program names it
// as it is typed (leafenJSONCommandWords), which the desktop app's program
// knows only once it runs, after these notes are kept.
var nativeOperationNoteMakers = map[string]func() string{}

// nativeOperationNoteOf is the note the operations list gives beside an
// operation of that shape.
func nativeOperationNoteOf(shape string) string {
	note := nativeOperationNotes[shape]
	if maker := nativeOperationNoteMakers[shape]; maker != nil {
		note = strings.TrimSpace(maker() + " " + note)
	}
	return note
}
