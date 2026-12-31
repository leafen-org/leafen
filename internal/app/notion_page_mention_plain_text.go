package app

import (
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// notionMentionedPagePlainText is a page mention's plain_text as Notion's API
// gives it (seen 2026-11-10, Notion-Version 2026-03-11): the page's title now,
// each mention in it said as "@" and what it names — a page by its own title
// said the same way ("g @x @cee" for a title "g " and a mention of a page
// titled "x " and a mention of "cee"), a page already being said by nothing
// (a page titled "me " and a mention of itself reads "me @me "), a date in
// its long form ("@November 10, 2026"), a person by name, a database by its
// name, a custom emoji by nothing. `visiting` holds
// the pages being said around this one; the first call holds none, so a
// page's mention of itself says its words once.
func notionMentionedPagePlainText(
	app core.App,
	identity notionOAuthBearerIdentity,
	ownerID, workspaceID string,
	target notionPageMentionTarget,
	visiting map[string]bool,
) string {
	spans, database := notionMentionedPageTitleSpans(app, target)
	if !notionSpansHaveMention(spans) {
		if database {
			// A full-page database goes by its source's name, and what that mentions.
			return notionIdentityCloses(app, identity)("page", target.InternalID).said(target.Title, false)
		}
		return target.Title
	}
	var said strings.Builder
	for _, span := range spans {
		said.WriteString(notionSaidMention(app, identity, ownerID, workspaceID, span, visiting))
	}
	return said.String()
}

// notionSaidMention is a span of a mentioned title, or of a mentioned
// block's words (page_mention_block_anchor.go), as Notion's API says it:
// a mention as "@" and what it names, anything else as its text.
func notionSaidMention(
	app core.App,
	identity notionOAuthBearerIdentity,
	ownerID, workspaceID string,
	span graphTextSpan,
	visiting map[string]bool,
) string {
	switch span.Mention {
	case "page":
		// A mention of a page already being said says nothing.
		if visiting[span.PageID] {
			return ""
		}
		inner, allowed, err := authorizeNotionPageMentionTarget(app, identity, ownerID, workspaceID, span.PageID)
		if err != nil || !allowed {
			return "@" + notionUnreachableMentionTitle
		}
		next := make(map[string]bool, len(visiting)+1)
		for id := range visiting {
			next[id] = true
		}
		next[span.PageID] = true
		return "@" + notionMentionedPagePlainText(app, identity, ownerID, workspaceID, inner, next)
	case "database":
		reach := notionIdentityCloses(app, identity)("database", span.DatabaseID)
		title, found, err := databaseContainerTitle(app, span.DatabaseID)
		// dropped read: words only; unread, the mention is said as one the reader can't open
		if err != nil || !found || !reach.opens() {
			return "@" + notionUnreachableMentionTitle
		}
		return "@" + notionDatabaseShownTitle(reach.said(title, false))
	case "date":
		return "@" + notionMentionedDateText(span)
	case "person":
		user, found, err := loadNotionMentionUser(app, workspaceID, span.UserID)
		// dropped read: words only; unread, the mention keeps its written words
		if err != nil || !found {
			return span.Text
		}
		return "@" + user.Name
	case "custom_emoji":
		// A custom emoji says nothing, one the workspace has as one it
		// hasn't (seen 2026-11-11: a title "emo ", that emoji and " end"
		// reads "emo  end" either way; the title's own rich text and page
		// Markdown say ":name:").
		return ""
	}
	return span.Text
}

// notionUnreachableMentionTitle is how a mention the reader can't reach is
// said inside a mentioned title, as its own mention reads.
const notionUnreachableMentionTitle = "Untitled"

// notionMentionedPageTitleSpans is a mentioned page's title spans, while they
// spell its title: a page's own, or a database page's title cell's; and
// whether it is a full-page database's, whose title is no spans of its own.
func notionMentionedPageTitleSpans(app core.App, target notionPageMentionTarget) ([]graphTextSpan, bool) {
	if target.CellTitled {
		spans, _ := rowTitleSpans(app, target.InternalID)
		return spans, false
	}
	page, err := app.FindRecordById(pagesCollection, target.InternalID)
	// dropped read: words only; unread, the mention goes without its spans
	if err != nil {
		return nil, false
	}
	if page.GetString("data_source_id") != "" {
		spans, _ := rowTitleSpans(app, target.InternalID)
		return spans, false
	}
	return ordinaryPageTitleSpans(page), readPageKind(page.GetString("kind")) == pageKindDatabase
}

func notionSpansHaveMention(spans []graphTextSpan) bool {
	for _, span := range spans {
		if span.Mention == "page" || span.Mention == "database" || span.Mention == "date" || span.Mention == "person" ||
			span.Mention == "custom_emoji" {
			return true
		}
	}
	return false
}

// notionMentionedDateText is a date mention said inside a mentioned title,
// as Notion's public API says one (seen 2026-11-29 on synthetic pages, each
// form twice): its long form in English, a time with its clock after it — a
// named zone's short name ("(EST)"), a written offset other than UTC's
// ("(GMT+5:30)"), none for a time written in UTC — and its end after an
// arrow, one on its start's day by its time alone ("November 22, 2026 2:00
// PM (GMT+9) → 4:30 PM").
func notionMentionedDateText(span graphTextSpan) string {
	start, end := strings.TrimSpace(span.Date), strings.TrimSpace(span.DateEnd)
	from, to, ok := parseNotionMentionDateRange(start, end, span.DateTimeZone)
	if !ok {
		if end == "" {
			return start
		}
		return start + " → " + end
	}
	named := from.timed && (span.DateTimeZone != "" || mcpDateWrittenOffAt(start))
	say := func(moment notionMentionMoment) string {
		if !moment.timed {
			at, err := time.Parse(time.DateOnly, moment.day)
			if err != nil {
				return moment.day
			}
			return at.Format("January 2, 2006")
		}
		words := moment.at.Format("January 2, 2006 3:04 PM")
		if named {
			words += " (" + databaseFormulaZoneLabel(moment.at, span.DateTimeZone, databaseFormulaLocaleFor(accountLanguageEn)) + ")"
		}
		return words
	}
	text := say(from)
	switch {
	case to == nil:
	case dateRangeEndSaysTimeAlone(from.at.Format(time.DateOnly), to.at.Format(time.DateOnly), from.timed && to.timed, ""):
		text += " → " + to.at.Format("3:04 PM")
	default:
		text += " → " + say(*to)
	}
	return text
}
