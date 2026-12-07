package app

import (
	"encoding/json"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A mention tells only someone the page opens to (a comment's notice and a
// page text's alike), so a person who picks someone else in the "@" menu
// meets the card asking to invite them first (page_mention_reach.go). An
// agent's comment or page write that mentions such a person says so in its
// answer's warnings, by the same rule, naming each as the tools name people
// and the way to share the page: its answer said nothing, and the agent took
// the silence for a notice that went astray (2026-12-06). It names those the
// write newly mentions — a comment's, an edit's added ones, a page text's
// not yet mentioned in their block — never the writer.

const mcpMentionNotNotifiedCode = "mention_not_notified"

type mcpMentionPreparer = func(core.App, pageAuthorization, *crdt.Doc, graphMutationInput) (graphMutationInput, error)

// mcpWrittenMentions keeps, by page, the people a page write's prepared
// text newly mentions.
type mcpWrittenMentions struct {
	pages map[string]map[string]struct{}
}

// watch notes the people prepare's text mentions, block by block (a table
// cell's and a caption's too), that the block's text didn't mention before
// in doc, the page as the write found it.
func (written *mcpWrittenMentions) watch(prepare mcpMentionPreparer) mcpMentionPreparer {
	return func(app core.App, current pageAuthorization, doc *crdt.Doc, input graphMutationInput) (graphMutationInput, error) {
		prepared, err := prepare(app, current, doc, input)
		if err != nil || current.Page == nil {
			return prepared, err
		}
		fields, _ := notionMarkdownSpanFields(prepared.Operations)
		for _, update := range append(append([]graphTextUpdate{}, prepared.TextUpdates...), fields...) {
			written.note(current.Page.Id, doc, update)
		}
		return prepared, nil
	}
}

func (written *mcpWrittenMentions) note(pageID string, doc *crdt.Doc, update graphTextUpdate) {
	if update.BlockID == "" {
		return
	}
	had := map[string]bool{}
	if doc != nil {
		for _, userID := range blockTextPeople(doc.GetText(ygoBlockTextRootPrefix + update.BlockID)) {
			had[userID] = true
		}
	}
	for _, span := range update.Spans {
		if span.Mention != "person" || !validCommentIdentifier(span.UserID) || had[span.UserID] {
			continue
		}
		if written.pages == nil {
			written.pages = map[string]map[string]struct{}{}
		}
		if written.pages[pageID] == nil {
			written.pages[pageID] = map[string]struct{}{}
		}
		written.pages[pageID][span.UserID] = struct{}{}
	}
}

// unnotified are the warnings of the people the write newly mentioned on
// each page who can't open it.
func (written *mcpWrittenMentions) unnotified(app core.App, authority mcpAuthority) []mcpMarkdownWarning {
	pageIDs := make([]string, 0, len(written.pages))
	for pageID := range written.pages {
		pageIDs = append(pageIDs, pageID)
	}
	sort.Strings(pageIDs)
	warnings := []mcpMarkdownWarning{}
	for _, pageID := range pageIDs {
		people := make([]string, 0, len(written.pages[pageID]))
		for userID := range written.pages[pageID] {
			people = append(people, userID)
		}
		warnings = append(warnings, mcpUnnotifiedMentionWarnings(app, authority, pageID, people)...)
	}
	return warnings
}

// mcpCommentPageOf is the page a comment is on, a database row's own.
func mcpCommentPageOf(target mcpCommentTargetAuthorization) string {
	if target.Authorization.Page.Page != nil {
		return target.Authorization.Page.Page.Id
	}
	return target.PageID
}

// mcpBlocksMentionedPeople are the people a new page's first body mentions,
// all of them new to it.
func mcpBlocksMentionedPeople(blocks []newRowPageBlock) []string {
	people := []string{}
	seen := map[string]bool{}
	for _, block := range blocks {
		for _, span := range block.Spans {
			if span.Mention == "person" && validCommentIdentifier(span.UserID) && !seen[span.UserID] {
				seen[span.UserID] = true
				people = append(people, span.UserID)
			}
		}
	}
	return people
}

// mcpUnnotifiedMentionsOf keeps, of a write's warnings, those naming people
// it mentioned who get no notice.
func mcpUnnotifiedMentionsOf(warnings []mcpMarkdownWarning) []mcpMarkdownWarning {
	kept := []mcpMarkdownWarning{}
	for _, warning := range warnings {
		if warning.Code == mcpMentionNotNotifiedCode {
			kept = append(kept, warning)
		}
	}
	return kept
}

// commentMentionedPeople are the people a comment's body mentions.
func commentMentionedPeople(body json.RawMessage) []string {
	projection, err := commentNotificationBodyProjection(body)
	if err != nil {
		return nil
	}
	return projection.MentionRecipientIDs
}

// commentNewlyMentioned are the people an edited comment's body mentions
// that its body before didn't.
func commentNewlyMentioned(before, after json.RawMessage) []string {
	had := map[string]bool{}
	for _, userID := range commentMentionedPeople(before) {
		had[userID] = true
	}
	added := []string{}
	for _, userID := range commentMentionedPeople(after) {
		if !had[userID] {
			added = append(added, userID)
		}
	}
	return added
}

// mcpUnnotifiedMentionWarnings is the warning naming the people mentioned on
// the page who can't open it (pageMentionUnreachable), the writer left out;
// none when every one can. One that can't be read is left unsaid: the write
// is made either way.
func mcpUnnotifiedMentionWarnings(app core.App, authority mcpAuthority, pageID string, mentioned []string) []mcpMarkdownWarning {
	people := make([]string, 0, len(mentioned))
	for _, userID := range mentioned {
		if userID != authority.PrincipalID {
			people = append(people, userID)
		}
	}
	if len(people) == 0 {
		return nil
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	// dropped read: unread, nothing is said
	if err != nil {
		return nil
	}
	workspaceID := page.GetString("workspace")
	_, unreachable, err := pageMentionUnreachable(app, workspaceID, pageID, people)
	// dropped read: unread, nothing is said
	if err != nil || len(unreachable) == 0 {
		return nil
	}
	named := make([]string, 0, len(unreachable))
	for _, userID := range unreachable {
		named = append(named, mcpMentionedPersonLabel(app, workspaceID, userID))
	}
	sort.Strings(named)
	return []mcpMarkdownWarning{{
		Code: mcpMentionNotNotifiedCode,
		Message: strings.Join(named, ", ") + " can't open this page, so this mention sends them no notice, nor will it once the page is shared: " +
			"share the page with them — leafen_call POST /pages/{pageId}/public-mutations with action grant_permission — " +
			"and they hear of the invitation; a mention of them after that, in a new comment or another block, reaches them.",
	}}
}

// mcpMentionedPersonLabel names a person as the tools do: their name and
// user:// ID, or an invitee's address.
func mcpMentionedPersonLabel(app core.App, workspaceID, userID string) string {
	// dropped read: unread, the person is named as an invitee or by their ID
	if user, err := app.FindRecordById("users", userID); err == nil {
		label := strings.TrimSpace(user.GetString("name"))
		if id, err := notionCompatibleUserID(userID); err == nil {
			return strings.TrimSpace(label + " (user://" + id + ")")
		}
		return label
	}
	// dropped read: unread, the person is named by their ID
	if invitees, err := loadPeopleValueInvitees(app, workspaceID, []string{userID}); err == nil {
		if invitee, found := invitees[userID]; found {
			return invitee.Email
		}
	}
	return "user://" + userID
}
