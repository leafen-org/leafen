package app

import (
	"net/http"
	"regexp"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A public API request may ask, by its Notion-Beta header, for behavior its
// version doesn't have yet: flags separated by commas, each a beta's name
// and its revision's date (status-group-filters-2026-10-06). A flag that is
// malformed, names a beta there is none of or a revision that isn't the
// beta's, or names a beta twice is refused (invalid_beta), never passed
// over: the request would be answered as if it hadn't asked. This is the one
// place the header is read; what a request's version and betas change of how
// it is read is notionAPIReading, which the endpoints ask and nothing stored
// keeps.

const (
	notionBetaHeader       = "Notion-Beta"
	notionErrorInvalidBeta = "invalid_beta"
	notionStatusGroupsBeta = "status-group-filters"
)

// notionBetaRevisions are the betas a request may ask for, each with the one
// revision it is served at.
var notionBetaRevisions = map[string]string{notionStatusGroupsBeta: "2026-10-06"}

var notionBetaFlag = regexp.MustCompile(`^([a-z0-9]+(?:-[a-z0-9]+)*)-(\d{4}-\d{2}-\d{2})$`)

// notionBetaNamed is a beta's flag as a request sends it.
func notionBetaNamed(name string) string { return name + "-" + notionBetaRevisions[name] }

// notionBetasAsked are the betas a request's header names, or why the header
// is refused.
func notionBetasAsked(request *http.Request) ([]string, string) {
	header := strings.TrimSpace(strings.Join(request.Header.Values(notionBetaHeader), ","))
	if header == "" {
		return nil, ""
	}
	asked := []string{}
	for _, flag := range strings.Split(header, ",") {
		flag = strings.TrimSpace(flag)
		parts := notionBetaFlag.FindStringSubmatch(flag)
		if parts == nil {
			return nil, notionBetaHeader + " takes flags separated by commas, each a beta's name and its revision's date, as in " +
				notionBetaNamed(notionStatusGroupsBeta) + ", not " + strconvQuoteJS(flag) + "."
		}
		name, revision := parts[1], parts[2]
		current, known := notionBetaRevisions[name]
		switch {
		case !known:
			return nil, "There is no beta " + strconvQuoteJS(name) + " here. " + notionBetaHeader + " takes " + notionBetaNamed(notionStatusGroupsBeta) + "."
		case revision != current:
			return nil, "The beta " + strconvQuoteJS(name) + " isn't served at its revision " + revision + ": send " + notionBetaHeader + ": " + notionBetaNamed(name) + "."
		case slices.Contains(asked, name):
			return nil, notionBetaHeader + " names the beta " + strconvQuoteJS(name) + " twice: send each flag once."
		}
		asked = append(asked, name)
	}
	return asked, ""
}

// refuseNotionBetas refuses a request whose Notion-Beta header asks for what
// there isn't.
func refuseNotionBetas(event *core.RequestEvent) (bool, error) {
	if _, refused := notionBetasAsked(event.Request); refused != "" {
		return true, notionCompatibilityError(event, http.StatusBadRequest, notionErrorInvalidBeta, refused)
	}
	return false, nil
}

// notionAPIReading is what a public API request's version and betas change
// of how the served version reads it and answers it.
type notionAPIReading struct {
	// StatusGroups has a status filter name a group by an operator of its own
	// (notion_view_filter_status_groups.go).
	StatusGroups bool
	// What 2026-12-01 reads another way (notion_api_newest_version.go): a
	// query and a search giving titles alone, Markdown in "v2" alone,
	// insert_content's after as an anchor, and a person property limited to
	// one holding one.
	TitlesAlone, MarkdownVersion2, AfterIsAnchor, OnePersonHeld bool
}

// notionAPIReadingOf is how a request is read.
func notionAPIReadingOf(request *http.Request) notionAPIReading {
	if notionAskedAtNewestVersion(request) {
		return notionAPIReading{StatusGroups: true, TitlesAlone: true, MarkdownVersion2: true, AfterIsAnchor: true, OnePersonHeld: true}
	}
	betas, _ := notionBetasAsked(request)
	return notionAPIReading{StatusGroups: slices.Contains(betas, notionStatusGroupsBeta)}
}
