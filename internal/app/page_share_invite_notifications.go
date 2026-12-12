package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person a page is shared with hears of it in their inbox: the
// notification names who shared it and
// the page, and becomes an email as their other personal notifications do.
// Sharing again with someone the page is already shared with, or with
// oneself, tells no one. Shared with again soon after the share was taken
// away, with another message, the person's invitation is one line, its time
// "지금" and its message the new one: a new share's invitation takes the
// place of a recent one to the same page, as one to a database shared on its
// own does to the same database (replaceEarlierInvite). An older invitation
// stays a line of its own, shown again once the page is theirs again,
// without the words of the share that is gone (inviteMessagesNow).

// pageShareStoredPrincipal is how the page's share with a principal names
// them, or "" while the page isn't shared with them. An address matches in
// any case.
func pageShareStoredPrincipal(app core.App, pageID, principalType, principalID string) (string, error) {
	condition := "[[principal_id]]={:principalId}"
	if principalType == publicMutationPrincipalEmail {
		condition = "lower(trim([[principal_id]]))={:principalId}"
		principalID = normalizePageShareEmail(principalID)
	}
	stored := []string{}
	err := app.DB().NewQuery(`
		SELECT [[principal_id]] FROM {{leafen_page_permissions}}
		WHERE [[page_id]]={:pageId} AND [[principal_type]]={:principalType} AND ` + condition + `
		ORDER BY [[created_at]], [[id]] LIMIT 1
	`).Bind(dbx.Params{"pageId": pageID, "principalType": principalType, "principalId": principalID}).Column(&stored)
	if err != nil || len(stored) == 0 {
		return "", err
	}
	return stored[0], nil
}

// pageShareEmailAccount is the account whose address a page of the
// workspace is shared with — proven, or trusted there
// (account_email_workspace_trust.go) — or "" while no one's is.
func pageShareEmailAccount(app core.App, workspaceID, email string) (string, error) {
	accounts := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[address]].[[user_id]] FROM {{leafen_account_emails}} [[address]]
		WHERE [[address]].[[email]]={:email} AND ` + provenAccountEmailInSQL("[[address]].", "{:workspaceId}") + `
		LIMIT 2
	`).Bind(dbx.Params{"email": normalizePageShareEmail(email), "workspaceId": workspaceID}).Column(&accounts); err != nil {
		return "", err
	}
	if len(accounts) != 1 {
		return "", nil
	}
	return accounts[0], nil
}

// notifyPageShareInvite tells the account a page was newly shared with, by
// the share it was given.
func notifyPageShareInvite(app core.App, workspaceID, pageID, actorID, userID, shareID string, now time.Time, messages ...string) error {
	message := ""
	if len(messages) > 0 {
		message = messages[0]
	}
	return tellPageShareInvite(app, workspaceID, pageID, actorID, userID, shareID, now, message, false)
}

// tellPageShareInvite is notifyPageShareInvite; actorTold, the line of
// whoever shared it is already in their updates (tellShareGivenToMember).
func tellPageShareInvite(app core.App, workspaceID, pageID, actorID, userID, shareID string, now time.Time, message string, actorTold bool) error {
	if userID == "" || userID == actorID {
		return nil
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return err
	}
	// A member of the workspace has its permission line too, among the workspace's updates (page_share_permission_notices.go).
	if err := tellShareGivenToMember(app, workspaceID, page, actorID, userID, shareID, now, message, actorTold); err != nil {
		return err
	}
	target, err := pageNotificationTarget(app, pageID)
	if err != nil {
		return err
	}
	stableID := func(parts ...string) string {
		digest := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
		return hex.EncodeToString(digest[:16])
	}
	activityKey := pageInviteActivityPrefix + shareID
	if err := replaceEarlierInvite(app, workspaceID, pageID, target, userID, activityKey, now); err != nil {
		return err
	}
	_, err = upsertProductNotifications(context.Background(), app, []productNotificationProjection{{
		ID:          stableID("page-share-invite", pageID, shareID, userID),
		EventID:     stableID("page-share-invite-event", pageID, shareID),
		WorkspaceID: workspaceID, UserID: userID, ActivityKey: activityKey,
		Kind: "invite", PageID: pageID, ActorID: actorID, Title: page.GetString("title"),
		Preview: message, Target: target, OccurredAt: now.UnixMilli(), Personal: true,
	}}, now.UnixMilli())
	return err
}

// inviteMessageQuoted is an invitation's message as a notice shows it under
// its sentence — the inbox, a push, the desktop app's notice, its email —
// the inviter's own words between “ and ”; another notice's line, or none,
// as it is.
func inviteMessageQuoted(kind, line string) string {
	if kind != "invite" || strings.TrimSpace(line) == "" {
		return line
	}
	return "“" + line + "”"
}

// pageInviteActivityPrefix leads an invitation's key, the share's id after it.
const pageInviteActivityPrefix = "page-invite:"

// replaceEarlierInvite takes away the person's invitation to what target
// opens — the page, or a database in it shared on its own — from another
// share than the one keyed, so the new one, unread with its own message,
// time, email and push, is their one line of it: one from a share that still
// stands (given by a group or an address they proved), or one from a share
// taken away and given again within pagePermissionNoticeMerge, the window in
// which a person's changes of a share are one change. An older one from a
// share taken away stays. The same share told again keeps its line, and an
// invitation to the page and one to a database in it stay each other's
// lines. An invitation with no address names the page.
func replaceEarlierInvite(app core.App, workspaceID, pageID, target, userID, activityKey string, now time.Time) error {
	_, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_notifications}}
		WHERE [[workspace_id]]={:workspace} AND [[user_id]]={:user} AND [[kind]]='invite' AND [[page_id]]={:page}
			AND ([[target]]={:target} OR ([[target]]='' AND {:target} IN ('', '/p/' || {:page})))
			AND [[activity_key]] LIKE 'page-invite:%' AND [[activity_key]]!={:key}
			AND ([[occurred_at]]>={:since}
				OR substr([[activity_key]], 13) IN (SELECT [[id]] FROM {{leafen_page_permissions}} WHERE [[page_id]]={:page})
				OR substr([[activity_key]], 13) IN (SELECT [[id]] FROM {{leafen_database_shares}} WHERE [[page_id]]={:page}))
	`).Bind(dbx.Params{"workspace": workspaceID, "user": userID, "page": pageID, "target": target, "key": activityKey,
		"since": now.Add(-pagePermissionNoticeMerge).UnixMilli()}).Execute()
	return err
}

// maxEmailShareNotificationsOnAdmission bounds what one address hears at once.
const maxEmailShareNotificationsOnAdmission = 200

// notifyEmailSharesOnAdmission tells an account that proved an address of the
// pages shared with that address, with the sharer's note, as an account shared
// with hears at once. Mail is only another way to hear it, and a server without
// mail has none (2026-11-03: an invitation's note reached no one there).
func notifyEmailSharesOnAdmission(app core.App, user *core.Record) error {
	if user == nil {
		return nil
	}
	shares := []struct {
		ID          string `db:"id"`
		WorkspaceID string `db:"workspace_id"`
		PageID      string `db:"page_id"`
		ActorID     string `db:"created_by"`
		Message     string `db:"invite_message"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[workspace_id]],[[page_id]],[[created_by]],[[invite_message]] FROM {{leafen_page_permissions}}
		WHERE [[principal_type]]='email' AND ` + accountShareEmailSQL("{{leafen_page_permissions}}", "userId") + `
		ORDER BY [[created_at]] DESC, [[id]] LIMIT {:limit}
	`).Bind(dbx.Params{"userId": user.Id, "limit": maxEmailShareNotificationsOnAdmission}).All(&shares); err != nil {
		return err
	}
	now := time.Now()
	for _, share := range shares {
		// Its line in the updates of whoever shared it was written then (inviteAddressToPage).
		if err := tellPageShareInvite(app, share.WorkspaceID, share.PageID, share.ActorID, user.Id, share.ID, now, share.Message, true); err != nil {
			return err
		}
	}
	return nil
}

// inviteMessagesNow keeps an invitation's message, the inviter's words under
// its sentence, only while the share it came with stands: an invitation
// whose share was taken away shows again, once the page is the person's
// again, as a line of its own with no words — the words belong to the share
// given now, whose own line carries them.
func inviteMessagesNow(app core.App, notices []noticeNow) {
	shares := []string{}
	for _, notice := range notices {
		if share, ok := strings.CutPrefix(notice.ActivityKey, pageInviteActivityPrefix); ok && notice.Kind == "invite" && share != "" &&
			notice.Preview != nil && *notice.Preview != "" {
			shares = append(shares, share)
		}
	}
	if len(shares) == 0 {
		return
	}
	encoded, err := json.Marshal(shares)
	if err != nil {
		return
	}
	standing := []string{}
	// dropped read: words of a notice only; unread, the invitation keeps its words
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_page_permissions}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
		UNION SELECT [[id]] FROM {{leafen_database_shares}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
		Bind(dbx.Params{"ids": string(encoded)}).Column(&standing); err != nil {
		return
	}
	stands := map[string]bool{}
	for _, id := range standing {
		stands[id] = true
	}
	for _, notice := range notices {
		share, ok := strings.CutPrefix(notice.ActivityKey, pageInviteActivityPrefix)
		if !ok || notice.Kind != "invite" || stands[share] || notice.Preview == nil {
			continue
		}
		*notice.Preview = ""
		if notice.Spans != nil {
			*notice.Spans = ""
		}
	}
}
