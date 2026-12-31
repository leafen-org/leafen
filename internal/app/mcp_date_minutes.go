package app

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A date property keeps its time to the minute, as Notion's API does (seen
// 2026-11-10 and again 2026-12-02: 16:59:58+01:00 is kept, and answered, as
// 16:59:00.000+01:00) — the seconds and fractions a write gives it are
// dropped (keepNotionDate). An agent writing a time to the second through
// MCP heard its own time back, unchanged, from notion-create-pages and read
// 16:59:00 afterwards (2026-12-02: a bid's 16:59:58 opening, judged against a
// 17:00:00 deadline). So an MCP write that loses a part's seconds says so in
// its answer's warnings, and notion-create-pages answers that part as kept.

// mcpDateSecondsCode names the warning a write gives when a date's time lost
// its seconds.
const mcpDateSecondsCode = "date_seconds_dropped"

var mcpDateSecondsForm = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}):(\d{2})(\.\d+)?((?i:z)|[+-]\d{2}(?::?\d{2})?)?$`)

// mcpDateKeptToMinute is a written date part as a date property keeps it:
// a time with seconds or a fraction other than zero at its minute, the
// seconds written ":00" and its offset as given; anything else as written.
// cut reports whether it dropped any.
func mcpDateKeptToMinute(text string) (kept string, cut bool) {
	trimmed := strings.TrimSpace(text)
	match := mcpDateSecondsForm.FindStringSubmatch(trimmed)
	if match == nil || match[2] == "00" && strings.Trim(strings.TrimPrefix(match[3], "."), "0") == "" {
		return text, false
	}
	return match[1] + ":00" + match[4], true
}

// dateSecondsDropped tells the answer that a date part an agent wrote lost
// its seconds, naming the part as the agent wrote it (date:{name}:start)
// and the time kept, on the person's clock as fetch reads it back.
func (said *mcpMarkdownSaid) dateSecondsDropped(name, part, given string, clock *time.Location) {
	kept, cut := mcpDateKeptToMinute(given)
	if said == nil || !cut {
		return
	}
	warning := notionMarkdownWarning{Code: mcpDateSecondsCode, Message: fmt.Sprintf(
		"date:%s:%s keeps its time to the minute: %s was kept as %s, its seconds dropped.", name, part, strings.TrimSpace(given),
		personClockMillisOf(personClockWritten(kept, clock), clock),
	)}
	said.keptOtherwise(warning)
}

// keptOtherwise tells the answer, once, that a value was kept otherwise than
// it was given.
func (said *mcpMarkdownSaid) keptOtherwise(warning notionMarkdownWarning) {
	if !slices.Contains(said.kept, warning) {
		said.kept = append(said.kept, warning)
	}
}

// mcpCreatedDatesKept answers a new row's date parts as kept: as fetch reads
// them back, the time the person's clock reads at the minute kept — a time
// with an offset is kept as that moment on their clock (2026-12-02: "08:00:00
// +01:00" was kept as 16:00 KST, and the answer said it as written) — and a
// day where only the day was kept. Unread, a time given to the second is
// answered at its minute (mcpDateKeptToMinute) and the rest as given.
func mcpCreatedDatesKept(app core.App, authority mcpAuthority, pageID string, properties map[string]any) map[string]any {
	dated := false
	for key := range properties {
		dated = dated || strings.HasPrefix(key, mcpDatabaseDatePrefix)
	}
	if !dated {
		return properties
	}
	// dropped read: the answer's dates only; unread, they are answered as given at their minute
	if kept, err := mcpFetchedPageProperties(app, authority, mcpLocalID(app, pageID)); err == nil {
		for key := range properties {
			if value, read := kept[key]; read && strings.HasPrefix(key, mcpDatabaseDatePrefix) {
				properties[key] = value
			}
		}
		return properties
	}
	for key, value := range properties {
		text, isText := value.(string)
		if !isText || !strings.HasPrefix(key, mcpDatabaseDatePrefix) ||
			!strings.HasSuffix(key, ":start") && !strings.HasSuffix(key, ":end") {
			continue
		}
		if kept, cut := mcpDateKeptToMinute(text); cut {
			properties[key] = kept
		}
	}
	return properties
}
