package app

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A bundle's dates come to the migration as their workspace keeps them: with
// the reminder and the deadline set on them, the time zone they were written
// in, and how a mention in a text shows. Leafen's Notion API tells none of it,
// as Notion's doesn't, and the migration makes what it reads: a Leafen file
// brought into a workspace that has pages kept the days and dropped every
// reminder and deadline on them unsaid, while the same file put whole into an
// empty workspace brings them (2026-12-30). As there, a reminder is the one's
// who brings the file in.
//
// A run again brings the ones an earlier version dropped, where a date is
// still as that run left it.

// notionBundleDateKey is where the API tells the migration reading a bundle
// (notionBundleReading) a date as it is kept, beside the date Notion's form has:
// a date value's own fields, a mention's attributes. A to-do's due date comes
// with the block's settings (notion_bundle_block_settings.go).
const notionBundleDateKey = "leafen_date"

// notionBundleReading says whether a request is the migration's own reading of
// a staged bundle, which no request off the network can be.
func notionBundleReading(request *http.Request) bool {
	own, _ := request.Context().Value(serverOwnReadKey{}).(bool)
	return own && isServerInnerRequest(request)
}

// notionBundleMentionDate is a date mention in a bundle as the workspace it
// comes from keeps it; one that isn't a date, or none, has none.
func notionBundleMentionDate(kept map[string]any) map[string]any {
	field := func(key string) string {
		text, _ := kept[key].(string)
		return strings.TrimSpace(text)
	}
	date, end, zone := field("date"), field("dateEnd"), field("dateTimeZone")
	if date == "" || !validNotionMentionDateRange(date, end, zone) {
		return nil
	}
	reference := map[string]any{"mention": "date", "date": date}
	for key, valid := range map[string]bool{
		"dateEnd": true, "dateTimeZone": true,
		"dateReminder":   validDateMentionReminder(date, field("dateReminder")),
		"dateFormat":     validDateMentionFormat(field("dateFormat")),
		"dateTimeFormat": validDateMentionTimeFormat(field("dateTimeFormat")),
	} {
		if value := field(key); value != "" && valid {
			reference[key] = value
		}
	}
	return reference
}

// notionBundleKeptMention are a date mention's attributes as they are kept.
func notionBundleKeptMention(attributes map[string]any) map[string]any {
	kept := map[string]any{}
	for _, key := range []string{"date", "dateEnd", "dateTimeZone", "dateReminder", "dateFormat", "dateTimeFormat"} {
		if value, _ := attributes[key].(string); value != "" {
			kept[key] = value
		}
	}
	return kept
}

// remindNotionImportRows sets the reminders and deadlines on the dates of the
// rows an import wrote, as whoever writes one in a cell sets them
// (reconcileDatabaseDateReminders); a page's text has its own set by its words
// (projectPageReminders). Written over what a run before wrote (`again`), a
// date that lost one loses its reminder too; a row just made has none to lose.
func remindNotionImportRows(app core.App, job storedJob, pageID string, operations []graphOperation, again bool) error {
	if !again {
		operations = slices.DeleteFunc(slices.Clone(operations), func(operation graphOperation) bool {
			return operation.Row == nil || !graphRowReminds(operation.Row)
		})
	}
	if len(operations) == 0 {
		return nil
	}
	ctx, now := context.Background(), time.Now()
	if err := reconcileDatabaseDateReminders(ctx, app, job.WorkspaceID, pageID, job.Owner, operations, now); err != nil {
		return err
	}
	return reconcileDatabaseDeadlines(ctx, app, job.WorkspaceID, pageID, job.Owner, operations, now)
}

// graphRowReminds says whether a value of a row has a reminder or a deadline.
func graphRowReminds(row *graphDatabaseRow) bool {
	for _, value := range row.Values {
		if value.Type == graphValueTypeDate && (bytes.Contains(value.Value, []byte(`"reminder"`)) || bytes.Contains(value.Value, []byte(`"deadline"`))) ||
			slices.ContainsFunc(value.Spans, func(span graphTextSpan) bool { return span.DateReminder != "" }) {
			return true
		}
	}
	return false
}
