package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A teamspace's page becomes a teamspace of its own, as the sidebar's "⋯ ›
// 전환 › 팀스페이스" makes one for an owner of the teamspace the page is in,
// after asking, a page at its teamspace's top or under another: an invite-only
// teamspace named as the page — "New page" in its maker's language for an
// untitled one, which the screen names as it shows it — wearing the page's
// icon, its name's letter where the page has none; its maker its owner, and
// every member and group its share window names its members, who keep
// their shares (addPageSharesToTeamspace); its members with full access to its pages, and the
// rest of the workspace with the role they had on the page. The page goes to
// its top with the pages under it, and the page it was under, if any, no
// longer holds it. It is one change: the teamspace is made, its members are
// added and the page is moved together in one transaction, or none of it is.
// Only an owner of the page's teamspace who may make teamspaces and move the
// page — its full access, and leave to edit the page above it — turns it; a
// database's item stays in its database.

const teamspacePageConversionPath = "/pages/{pageId}/teamspace-conversion"

// teamspacePageConversionAccess is who joins a teamspace made of a page: those
// its owners invite. Its settings change it.
const teamspacePageConversionAccess = teamspaceAccessClosed

type teamspacePageConversionInput struct {
	// RequestID is a new id of the caller's, so the same conversion sent
	// again isn't made twice.
	RequestID string `json:"requestId"`
	// Name names the teamspace in place of the page's title, as a screen
	// names an untitled page.
	Name string `json:"name,omitempty"`
}

type teamspacePageConversionResponse struct {
	teamspaceMutationResponse
	// Page is the page at the new teamspace's top.
	Page *pageResponse `json:"page,omitzero"`
}

func convertPageToTeamspace(event *core.RequestEvent, roomInvalidator workspaceRoomInvalidator) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := teamspacePageConversionInput{}
	if err := event.BindBody(&input); err != nil {
		return teamspaceRouteError(event, bodyRefusal(errTeamspaceInvalid, "page conversion", err), "conversion-input", "")
	}
	response, fresh, err := executeTeamspacePageConversion(
		withRequestLanguage(event.Request.Context(), event.Request), event.App, roomInvalidator, user.Id,
		strings.TrimSpace(event.Request.PathValue("pageId")), input, askAsMade(event),
	)
	if errors.Is(err, errUserKeyAsked) {
		return nil
	}
	var refusal *refusedForReason
	if errors.As(err, &refusal) {
		return apiErrorFrom(event, http.StatusConflict, errorCodeTeamspaceConflict, "The page can't be turned into a teamspace.", err)
	}
	if err != nil {
		return teamspaceRouteError(event, err, "page-conversion", teamspaceActionCreate)
	}
	if response.Page != nil {
		pageResponseAsRead(event.App, user.Id, response.Page)
	}
	status := http.StatusOK
	if response.PublicationPending {
		status = http.StatusAccepted
	} else if fresh {
		status = http.StatusCreated
	}
	return event.JSON(status, response)
}

// pageConversionRefused refuses turning the page into a teamspace for the
// reason given, with the status that says whose it is.
func pageConversionRefused(status int, reason string) error {
	code := map[int]string{
		http.StatusForbidden: errorCodeTeamspaceDenied, http.StatusNotFound: errorCodePageNotFound,
	}[status]
	return refusedFor(status, cmp.Or(code, errorCodeTeamspaceConflict), refusalMessage("The page can't be turned into a teamspace.", reason))
}

var errPageConversionPageMissing = refusedFor(http.StatusNotFound, errorCodePageNotFound, "Page not found.")

func validateTeamspacePageConversion(input teamspacePageConversionInput) error {
	if input.RequestID == "" || utf8.RuneCountInString(input.RequestID) > maxTeamspaceMutationRequestIDRunes {
		return refuseFields(errTeamspaceInvalid, apiErrorField{Name: "requestId", Problem: "requestId is a new id of yours, " +
			"1–255 characters, so the same conversion sent again isn't made twice"})
	}
	if utf8.RuneCountInString(input.Name) > maxTeamspaceNameRunes {
		return refuseFields(errTeamspaceInvalid, apiErrorField{Name: "name", Problem: "name is at most 80 characters: " +
			"the new teamspace's name, or left out for the page's title"})
	}
	return nil
}

// executeTeamspacePageConversion turns the page into a teamspace once ask,
// which is given the change to rehearse, lets it go on (askAsMade).
func executeTeamspacePageConversion(
	ctx context.Context, app core.App, roomInvalidator workspaceRoomInvalidator,
	actorID, pageID string, input teamspacePageConversionInput, ask func(change func(txApp core.App) error) error,
) (teamspacePageConversionResponse, bool, error) {
	input.RequestID, input.Name = strings.TrimSpace(input.RequestID), strings.TrimSpace(input.Name)
	if err := validateTeamspacePageConversion(input); err != nil {
		return teamspacePageConversionResponse{}, false, err
	}
	// Its workspace's teamspace changes wait for one another (executeTeamspaceMutation).
	page, err := app.FindRecordById(pagesCollection, pageID)
	if errors.Is(err, sql.ErrNoRows) || pageID == "" {
		return teamspacePageConversionResponse{}, false, errPageConversionPageMissing
	}
	if err != nil {
		return teamspacePageConversionResponse{}, false, err
	}
	workspaceID := page.GetString("workspace")
	digest := sha256.Sum256([]byte("leafen:teamspace-page-conversion:v1\x00" + workspaceID + "\x00" + pageID + "\x00" + input.Name))
	requestHash := hex.EncodeToString(digest[:])
	// Its move's version comes after what was typed in the page before it (page_history_room_typing.go).
	storeRoomTypingBeforeWrite(ctx, app, pageID)
	release := acquireProductOperationLock(teamspaceMutationLockNamespace, workspaceID)
	defer release()
	turn, response := teamspaceMutationTurn{}, teamspacePageConversionResponse{}
	change := func(txApp core.App) error {
		turn, response = teamspaceMutationTurn{}, teamspacePageConversionResponse{}
		existing, readErr := loadTeamspaceReceipt(txApp, actorID, input.RequestID)
		if readErr == nil {
			if existing.WorkspaceID != workspaceID || existing.RequestHash != requestHash {
				return errTeamspaceRequestIDReused
			}
			if json.Unmarshal([]byte(existing.ResponseJSON), &turn.Response) != nil {
				return errTeamspaceConflict
			}
			turn.Response.Duplicate, turn.ReceiptID = true, existing.ID
			return nil
		}
		if !errors.Is(readErr, sql.ErrNoRows) {
			return readErr
		}
		authority, err := loadTeamspaceAuthority(txApp, actorID, workspaceID)
		if err != nil {
			return refusedUnlessStorage(errPageConversionPageMissing, err)
		}
		now := time.Now().UTC().UnixMilli()
		made, moved, err := applyTeamspacePageConversion(ctx, txApp, authority, pageID, input, requestHash, now)
		if err != nil {
			return err
		}
		made.Action, response.Page = teamspaceActionCreate, moved
		turn.ReceiptID, err = keepTeamspaceMutationTurn(txApp, authority, input.RequestID, requestHash, &made,
			map[string]any{"requestId": input.RequestID, "revision": made.Revision, "pageId": pageID}, now)
		turn.Response, turn.Created = made, err == nil
		return err
	}
	if err = ask(change); err == nil {
		err = app.RunInTransaction(change)
	}
	if err != nil {
		return teamspacePageConversionResponse{}, false, err
	}
	settled, _ := settleTeamspacePublication(ctx, app, roomInvalidator, turn.ReceiptID)
	turn.Response.PublicationPending = !settled
	response.teamspaceMutationResponse = turn.Response
	// The same request again answers the page as it is now, none once it is gone.
	if response.Page == nil {
		record, err := app.FindRecordById(pagesCollection, pageID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return teamspacePageConversionResponse{}, false, err
		}
		if err == nil {
			read, err := pageRecordResponseWithWiki(app, record)
			if err != nil {
				return teamspacePageConversionResponse{}, false, err
			}
			response.Page = &read
		}
	}
	return response, turn.Created, nil
}

// applyTeamspacePageConversion makes the teamspace, adds its members and moves
// the page to its top, in the transaction: the teamspace's change and the
// page as it is at its top, or why the page can't be turned.
func applyTeamspacePageConversion(
	ctx context.Context, txApp core.App, authority teamspaceAuthority, pageID string, input teamspacePageConversionInput,
	requestHash string, now int64,
) (teamspaceMutationResponse, *pageResponse, error) {
	actorID, workspaceID := authority.Workspace.PrincipalID, authority.Workspace.WorkspaceID
	authorization, err := authorizePage(txApp, actorID, pageID, permissionWorkspaceWrite)
	if isPermissionDenied(err) || err == nil && authorization.Workspace.WorkspaceID != workspaceID {
		return teamspaceMutationResponse{}, nil, errPageConversionPageMissing
	}
	if err != nil {
		return teamspaceMutationResponse{}, nil, err
	}
	page := authorization.Page
	from, err := teamspacePageConversionSource(txApp, authority, page)
	if err != nil {
		return teamspaceMutationResponse{}, nil, err
	}
	if moves, err := mayMoveFromPage(txApp, actorID, pageID); err != nil {
		return teamspaceMutationResponse{}, nil, err
	} else if !moves {
		return teamspaceMutationResponse{}, nil, pageConversionRefused(http.StatusForbidden, "it moves to the new teamspace, which takes full access to it")
	}
	outside, err := pageTeamspaceOutsideRole(txApp, workspaceID, from, pageID)
	if err != nil {
		return teamspaceMutationResponse{}, nil, err
	}
	name := input.Name
	if name == "" {
		name = strings.TrimSpace(page.GetString("title"))
	}
	if name == "" {
		name = generatedNamesFor(ctx, txApp, actorID).UntitledPage
	}
	if runes := []rune(name); len(runes) > maxTeamspaceNameRunes {
		name = strings.TrimSpace(string(runes[:maxTeamspaceNameRunes]))
	}
	create := teamspaceMutationInput{
		Action: teamspaceActionCreate, Name: name, Icon: teamspaceIconOfPage(txApp, authority, page),
		Access: teamspacePageConversionAccess, MemberPageRole: teamspacePageRoleFullAccess, OpenPageRole: outside,
		MembersCanInvite: pointer(true), MembersCanEditSidebar: pointer(true),
	}
	if err := teamspaceSettingsRefusal(create); err != nil {
		return teamspaceMutationResponse{}, nil, err
	}
	made, err := createTeamspace(txApp, authority, create, now)
	if err != nil {
		return teamspaceMutationResponse{}, nil, err
	}
	if err := addPageSharesToTeamspace(txApp, authority, pageID, made.TeamspaceID, now); err != nil {
		return teamspaceMutationResponse{}, nil, err
	}
	moved, err := movePageToConvertedTeamspace(txApp, authorization, made.TeamspaceID, input.RequestID, requestHash)
	return made, moved, err
}

// teamspacePageConversionSource is the teamspace the page is in, its actor
// one of its owners who may make teamspaces, or why the page can't be turned.
func teamspacePageConversionSource(txApp core.App, authority teamspaceAuthority, page *core.Record) (storedTeamspace, error) {
	switch {
	case page.GetBool("in_trash"):
		return storedTeamspace{}, pageConversionRefused(http.StatusConflict, "it is in the trash: restore it first")
	case isDatabaseRowPageRecord(page):
		return storedTeamspace{}, pageConversionRefused(http.StatusConflict, "it is a database's item, which stays in its database")
	case page.GetString("teamspace_id") == "":
		return storedTeamspace{}, pageConversionRefused(http.StatusConflict, "it isn't in a teamspace: only a teamspace's page turns into one")
	}
	_, from, decision, err := authorizeTeamspaceInvited(txApp, authority.Workspace.PrincipalID,
		authority.Workspace.WorkspaceID, page.GetString("teamspace_id"), false, false)
	if err != nil && !errors.Is(err, errTeamspaceNotFound) && !isPermissionDenied(err) {
		return storedTeamspace{}, err
	}
	if err != nil || decision.MembershipRole != teamspaceMemberRoleOwner || from.ArchivedAt != 0 {
		return storedTeamspace{}, pageConversionRefused(http.StatusForbidden, "only an owner of the teamspace it is in turns it into a teamspace")
	}
	settings, err := loadTeamspaceSettings(txApp, authority)
	if err != nil {
		return storedTeamspace{}, err
	}
	if authority.Workspace.Restricted || settings.OwnersOnlyCreate && authority.Workspace.Role != workspaceRoleOwner {
		return storedTeamspace{}, pageConversionRefused(http.StatusForbidden, "it makes a teamspace, and only the workspace's owners make teamspaces here")
	}
	return from, nil
}

// teamspaceIconOfPage is the icon a teamspace made of the page wears: its
// emoji, its built-in icon or its picture where the actor may give that
// picture to the teamspace; none, so its letter shows, for anything else.
func teamspaceIconOfPage(txApp core.App, authority teamspaceAuthority, page *core.Record) string {
	icon := strings.TrimSpace(page.GetString("icon"))
	switch page.GetString("icon_type") {
	case "emoji", nativeIconType:
		return icon
	case "image":
		if checkHeldIconFile(txApp, authority.Workspace.WorkspaceID, authority.Workspace.PrincipalID, icon) {
			return icon
		}
	}
	return ""
}
