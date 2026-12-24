package app

import (
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/countwords"
)

// A call of notion-create-pages makes its pages whole or none of them where
// it can: under a page shown all at once (mcp_page_create_steps.go), a
// database's items in one change, refusals found before any is made. A
// database item's body, and a page's body that makes sub-pages or databases,
// is written after the pages; what stops the call part way through them —
// the server stopping, a write that fails — leaves the pages made and the
// bodies before it written. Its
// answer then says so: which pages were made, which of them are without
// their bodies, and which to send in another call. Told only "busy, try
// again" (2026-11-29: 8 of 60 rows made, the eighth without its body, during
// a server's stop), an agent sent the whole call again and made the first
// ones twice. Every page is made by the time a body is written, so the
// answer names them all and the bodies not written: named only those up to
// the body that stopped, it had the agent send the rest again and make them
// twice (60 pages made, 20 named, 2026-11-29).

const errorCodeMCPPagesPartlyMade = "LEAFEN_MCP_PAGES_PARTLY_MADE"

// mcpPagesPartlyMade is a call's refusal once some of its pages were made.
type mcpPagesPartlyMade struct {
	text string
}

func (partly *mcpPagesPartlyMade) Error() string { return partly.text }

// mcpBodiesLeft are the bodies a call made in part didn't write: the places
// in its pages of those without theirs, and of the one whose write stopped
// having kept some of it.
type mcpBodiesLeft struct {
	without, inPart []int
}

// mcpCreatedPagesPartly is cause as the call's answer: unchanged when no page
// was made, else what was made and what wasn't, bodies too.
func mcpCreatedPagesPartly(app core.App, made []notionMCPCreatedPage, total int, bodies mcpBodiesLeft, cause error) error {
	if len(made) == 0 || cause == nil {
		return cause
	}
	why := mcpMadePartWhy(app, cause, "leafen mcp pages made in part", "made", len(made), "pages", total)
	said := []string{countwords.Sprintf("%s: the call made %d of its %d pages before %s", errorCodeMCPPagesPartlyMade, len(made), total, why)}
	if left := total - len(made); left > 0 {
		said[0] += fmt.Sprintf("; the other %d weren't", left)
		said = append(said, fmt.Sprintf("Send only pages %d–%d of pages in another call: the call as it was makes the first %d again",
			len(made)+1, total, len(made)))
	} else {
		said = append(said, fmt.Sprintf("Send none of them again: the call as it was makes all %d again", total))
	}
	switch bodiless := bodies.without; {
	case len(bodiless) == 1:
		said = append(said, fmt.Sprintf("Page %d was made without its body: write it with notion-update-page", bodiless[0]+1))
	case len(bodiless) > 1:
		said = append(said, "Pages "+mcpPagePlaces(bodiless)+" were made without their bodies: write each with notion-update-page")
	}
	for _, place := range bodies.inPart {
		said = append(said, fmt.Sprintf("Page %d's body may be written only in part: read it with notion-fetch and finish it with notion-update-page", place+1))
	}
	listed := make([]string, len(made))
	for index, page := range made {
		address := page.URL
		if address == "" {
			address = page.ID
		}
		listed[index] = fmt.Sprintf("%d %s", index+1, address)
	}
	said = append(said, "Made, by their place in pages: "+strings.Join(listed, ", "))
	text := strings.Join(said, ". ") + "."
	return &mcpPagesPartlyMade{text: text}
}

// mcpMadePartWhy says why a call that made a part of what it was asked
// stopped: the server's stop, a refusal in its own words, or a failure,
// logged with logged and attributes for whoever runs the server.
func mcpMadePartWhy(app core.App, cause error, logged string, attributes ...any) string {
	bring := mcpUploadsToBring{}
	switch {
	case serverStopping(app):
		return "the server began to stop"
	case errors.Is(cause, errMCPToolInvalid) || errors.Is(cause, errMCPScopeDenied) || errors.Is(cause, errMCPConfirmationRequired) ||
		errors.Is(cause, errMCPPageMissing) || errors.Is(cause, errMCPPageBusy):
		return "this refusal: " + strings.TrimSuffix(cause.Error(), ".")
	case errors.As(cause, &bring):
		return "file_upload " + strings.Join(bring.ids, ", ") + ", in another workspace than the database, which notion-update-page attaches"
	}
	reference := newDiagnosticReference()
	app.Logger().Warn(logged, append(append(attributes, "diagnosticReference", reference, "error", cause.Error()),
		diagnosticCauseAttributes(cause)...)...)
	return "Leafen couldn't finish it (logged as " + reference + ")"
}

// mcpBodilessFrom are the bodies left of the pages made under a page when
// the write of the one at index stopped, it and those after it whose bodies
// were to be written after the pages (written).
func mcpBodilessFrom(app core.App, pages []notionMCPCreatedPage, written []bool, index int) mcpBodiesLeft {
	after := []int{}
	for place := index + 1; place < len(pages) && place < len(written); place++ {
		if written[place] {
			after = append(after, place)
		}
	}
	return mcpBodiesFrom(app, pages, index, after)
}

// mcpBodiesFrom are the bodies left, as stored, when the write of the body
// of the page at stopped stopped and those of the pages at after were to
// follow. The stopped write may have kept some of its body, or all of it,
// before it failed (seen 2026-11-29: a body's sub-page made but not titled;
// a third body whole, its call told it failed), so a body there is said to
// be in part; the others have none, unless one was there before (a call
// sent again with its key).
func mcpBodiesFrom(app core.App, pages []notionMCPCreatedPage, stopped int, after []int) mcpBodiesLeft {
	left := mcpBodiesLeft{}
	// dropped read: a body's words in the answer only; unread, it is said to be without its body, to be written
	if found, err := mcpPageHasBody(app, pages[stopped].ID); found && err == nil {
		left.inPart = []int{stopped}
	} else {
		left.without = []int{stopped}
	}
	for _, place := range after {
		// dropped read: as above, said to be without its body
		if found, err := mcpPageHasBody(app, pages[place].ID); !found || err != nil {
			left.without = append(left.without, place)
		}
	}
	return left
}

// mcpPagePlaces says places in pages as an agent counts them, from 1, runs
// of them as their ends: 3, 20–60.
func mcpPagePlaces(places []int) string {
	runs := []string{}
	for start := 0; start < len(places); {
		end := start
		for end+1 < len(places) && places[end+1] == places[end]+1 {
			end++
		}
		if end == start {
			runs = append(runs, fmt.Sprintf("%d", places[start]+1))
		} else {
			runs = append(runs, fmt.Sprintf("%d–%d", places[start]+1, places[end]+1))
		}
		start = end + 1
	}
	return strings.Join(runs, ", ")
}
