package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person's change of a page's share with someone — a person, an address,
// a group — edits the page, by them and now: a share given to an address
// and to an account, roles lowered — lowering one the page above gave
// unlinks the page first — and shares taken away; after each the top bar
// reads "지금 편집", the ⋯ menu's "최종 편집 일시" foot names the person and
// that minute, and the public API's last_edited_time and last_edited_by
// move to them. The page's
// edit is noted in the change's transaction, so the page lists' order by
// last edit, its updates and the Notion-compatible API read it with the
// share: a share given, its role changed or taken away
// (executePublicMutationTransaction), or one the pages above give lowered
// or taken away on the page, which unlinks it (unlinkPageShareNotingEdit).
//
// The share with everyone in the workspace, an agent's connection, the web
// link, the site and the teamspace's roles keep the page's last edit as it
// was. Nor does a change of a page's shares
// the person did not make on the page (sharesKeepLastEdit): a guest joining
// through an invite link someone made earlier, or a person leaving a page
// shared with them, which changes their own access and not the page's
// sharing.

type shareKeepsLastEditKey struct{}

// sharesKeepLastEdit marks a change of a page's shares that leaves its last
// edit as it was (notePublicMutationPageEdited).
func sharesKeepLastEdit(ctx context.Context) context.Context {
	return context.WithValue(ctx, shareKeepsLastEditKey{}, true)
}

// shareWithSomeone says whether a share names someone the page is shared
// with — a person, an address or a group — and not an audience.
func shareWithSomeone(principalType string) bool {
	switch principalType {
	case publicMutationPrincipalUser, publicMutationPrincipalEmail, publicMutationPrincipalGroup:
		return true
	}
	return false
}

// notePublicMutationPageEdited notes a sharing change's page as edited now by
// the person who made it, where the change is one that edits it; share is
// the share it touched (publicMutationAuditShareAfter), nil for none.
func notePublicMutationPageEdited(
	ctx context.Context, app core.App, actorID, pageID, action string, share *publicMutationAuditShare,
) error {
	switch action {
	case publicMutationActionGrantPermission, publicMutationActionUpdatePermission, publicMutationActionRemovePermission:
	default:
		return nil
	}
	if share == nil || !shareWithSomeone(share.PrincipalType) {
		return nil
	}
	if kept, _ := ctx.Value(shareKeepsLastEditKey{}).(bool); kept {
		return nil
	}
	return notePageContentEdited(ctx, app, pageID, actorID)
}

// unlinkPageShareNotingEdit lowers or takes away on a page a share the pages
// above give, unlinking its sharing from theirs (unlinkPageShareInheritance),
// and notes the page edited by the person who did, where the share names
// someone.
func unlinkPageShareNotingEdit(
	ctx context.Context, app core.App, actorID string, authorization pageAuthorization,
	input publicMutationShareInheritanceInput, now time.Time,
) error {
	if err := unlinkPageShareInheritance(app, authorization, input, now); err != nil {
		return err
	}
	if shareWithSomeone(input.PrincipalType) {
		return notePageContentEdited(ctx, app, authorization.Page.Id, actorID)
	}
	return nil
}
