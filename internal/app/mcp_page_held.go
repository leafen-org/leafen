package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page an operation holds for a while — its blocks being moved, a wiki's
// change, its copy, its workspace moving (pageHeldForMember) — is told to an
// agent as busy, under LEAFEN_PAGE_BUSY in the app's words, which say when it
// takes changes again, as the app's own routes answer it 423: never as a page
// not found, as a permission it lacks, or as a failure to try once more
// (2026-11-19: notion-fetch and the parent of notion-create-pages and
// notion-create-database read a page whose blocks were being moved as gone).
// A page being deleted for good stays gone.

var errMCPPageBusy = errors.New(errorCodePageBusy)

// mcpPageBusy is a call refused while an operation holds its page.
func mcpPageBusy(reason string) error {
	return fmt.Errorf("%w: %s", errMCPPageBusy, pageBusyMessage(reason))
}

// mcpPageHeld is the operation holding a page this connection reaches — in a
// workspace it was given, among its pages when its pages are narrowed — for a
// while, told to a member it opens to and to a guest it is shared with
// (pageHeldForMember); "" for any other page.
func mcpPageHeld(app core.App, authority mcpAuthority, pageID string) string {
	page, err := findRecordRemembered(app, pagesCollection, strings.TrimSpace(pageID))
	// dropped read: words only; unread, the page isn't said to be held
	if err != nil || !mcpAuthorityReachesPage(app, authority, page) {
		return ""
	}
	workspaceID := page.GetString("workspace")
	workspace, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{WorkspaceID: workspaceID, PageChecked: true}, permissionWorkspaceRead)
	if err != nil || workspace.WorkspaceID != workspaceID {
		return ""
	}
	return pageHeldForMember(app, authority.PrincipalID, page.Id)
}

// mcpWorkspaceMoved is a change refused because its workspace moved to another
// server, or is on its way there, in the words the app's routes answer it
// (workspace_moved_answer.go); nil for a workspace that stays, or one this
// person can't open.
func mcpWorkspaceMoved(app core.App, principalID, workspaceID string) error {
	state, to := workspaceMoveTold(app, principalID, workspaceID)
	if state == "" {
		return nil
	}
	return mcpWorkspaceMovedSaying(state == workspaceMoveMoved, workspaceMovedMessage(state, to))
}

// mcpWorkspaceMovedSaying says so in the words given: gone, the connection
// reaches nothing to change there; on its way, held until it stays or went.
func mcpWorkspaceMovedSaying(gone bool, message string) error {
	if gone {
		return mcpDenied("%s", message)
	}
	return fmt.Errorf("%w: %s", errMCPPageBusy, message)
}

// mcpMovedPlaceSaid is a refusal for a page whose workspace moved to another
// server (pageBusyMessage) with where it went, as one of the workspace itself
// says it (workspaceMovedMessage): the page's own words go by its state
// alone. The workspaces the call was let into are asked; where they went to
// different places, it stays as it was.
func mcpMovedPlaceSaid(ctx context.Context, app core.App, text string) string {
	said := pageBusyMessage(pageBusyWorkspaceMoved)
	if !strings.Contains(text, said) {
		return text
	}
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil || authority.used == nil {
		return text
	}
	worked, _ := authority.used.named()
	place := ""
	for _, workspace := range worked {
		state, to := workspaceMoveTold(app, authority.PrincipalID, workspace.ID)
		if state != workspaceMoveMoved || to == "" || to == place {
			continue
		}
		if place != "" {
			return text
		}
		place = to
	}
	if place == "" {
		return text
	}
	return strings.Replace(text, said, workspaceMovedMessage(workspaceMoveMoved, place), 1)
}

// mcpPageReadRefusal is why a page wasn't opened for reading
// (authorizeMCPPageRead): busy while an operation holds it, else what the
// account can't read, or a failure.
func mcpPageReadRefusal(app core.App, authority mcpAuthority, pageID string, err error) error {
	if !isPermissionDenied(err) {
		return failedBecause(errMCPToolFailed, err)
	}
	if busy := mcpPageHeld(app, authority, pageID); busy != "" {
		return mcpPageBusy(busy)
	}
	return mcpRefusedUnlessStorage(errMCPCantRead, err)
}

// mcpPageReplacing is a call refused while a Markdown replacement holds its
// page (page_replacing_refusal.go): held too, though it reads as always. Said
// as a page changed since it was read, an agent read it again and sent the
// same change to the same refusal till the replacement ended.
func mcpPageReplacing() error {
	return fmt.Errorf("%w: an import is replacing this page's content from Markdown, and until it ends the page takes no other "+
		"change; nothing was changed. Reading the page again doesn't get past it: send the same call again once the import is "+
		"done, a few seconds for a short text and some minutes for a long one", errMCPPageBusy)
}

// mcpHeldPageFailure is a call's failure as the page busy, when what failed
// it (failure, its tool's error) is a held page's refusal (pageHeldRefusal)
// and its words are a failure's (mcpStopFailures), or is a page's being
// replaced (pageReplacingRefused), in whatever words but those of a change
// partly made; any other is as it was.
func mcpHeldPageFailure(failure error, text string) string {
	code, _, _ := strings.Cut(strings.TrimSpace(text), ":")
	if pageReplacingRefused(failure) && !mcpAnswersThroughStop[code] {
		return mcpPageReplacing().Error()
	}
	if !mcpStopFailures[code] {
		return text
	}
	if reason := pageHeldRefusal(failure); reason != "" {
		return mcpPageBusy(reason).Error()
	}
	return text
}
