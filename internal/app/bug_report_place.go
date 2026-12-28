package app

import (
	"net/url"
	"slices"
	"strings"

	"leafen.org/leafen/internal/applisting"
)

// bugReportPlace is the repository a report goes to, owner/name on GitHub:
// Leafen's own, whose bug form opens with the draft in its fields; an
// installed app's, which has no such form, so its new issue opens with the
// draft as its body, under the same headings; or "", none, for a report that
// goes nowhere public.
type bugReportPlace string

// bugReportLeafens is Leafen's own repository.
var bugReportLeafens = bugReportPlace(bugReportForm.Repository)

// bugReportPlaceOf is an app's repository as a report's place, none where it names none GitHub could have.
func bugReportPlaceOf(repository string) bugReportPlace {
	if strings.EqualFold(repository, bugReportForm.Repository) {
		return bugReportLeafens
	}
	return bugReportPlace(applisting.RepoName(repository))
}

func (place bugReportPlace) leafens() bool { return place == bugReportLeafens }

// page is a page of the repository's on GitHub.
func (place bugReportPlace) page(path string) string {
	return "https://github.com/" + string(place) + path
}

// newIssue, issues and security are where a new issue is opened, where the
// issues are searched, and where a security weakness goes instead.
func (place bugReportPlace) newIssue() string {
	if place.leafens() {
		return bugReportForm.NewIssue
	}
	return place.page("/issues/new")
}

func (place bugReportPlace) issues() string {
	if place.leafens() {
		return bugReportForm.Issues
	}
	return place.page("/issues")
}

func (place bugReportPlace) security() string {
	if place.leafens() {
		return bugReportForm.Security
	}
	return place.page("/security")
}

// The answer an app's report names the app by, in place of the part of Leafen.
const bugReportAppField = "app"

var bugReportAppFields = append([]bugReportFormField{{ID: bugReportAppField, Label: "App", Required: true}},
	slices.DeleteFunc(slices.Clone(bugReportForm.Fields), func(field bugReportFormField) bool { return field.ID == "service" })...)

// fields are the headings of a report to the repository: the bug form's, and
// for an app's or for the administrator the app's in place of the part of Leafen.
func (place bugReportPlace) fields() []bugReportFormField {
	if place.leafens() {
		return bugReportForm.Fields
	}
	return bugReportAppFields
}

const (
	// What GitHub writes under a heading left empty, as its forms do.
	bugReportNoResponse = "_No response_"
	// What an answer left out of the link says of itself in the body there.
	bugReportNotInLink = "_Too long for this link: paste it here from the report._"
	// A longer address is cut by browsers and GitHub alike; the answers that
	// don't fit stay out of it, to be pasted from the body.
	bugReportLinkLimit = 7500
)

// body is an issue's body as the form makes it: each field's heading and its
// answer, but for those left out of a link.
func (place bugReportPlace) body(answers map[string]string, left ...string) string {
	parts := []string{}
	for _, field := range place.fields() {
		answer := strings.TrimSpace(answers[field.ID])
		switch {
		case slices.Contains(left, field.Label):
			answer = bugReportNotInLink
		case answer == "":
			answer = bugReportNoResponse
		}
		parts = append(parts, "### "+field.Label+"\n\n"+answer)
	}
	return strings.Join(parts, "\n\n")
}

// link is the repository's new-issue address with the title and the answers
// filled in: by the form's field ids in Leafen's own, in the body in an
// app's; nothing is sent until the person submits it. Answers that would make
// it too long are left out, the longest first, and named.
func (place bugReportPlace) link(title string, answers map[string]string) (string, []string) {
	left := []string{}
	for {
		query := url.Values{}
		if title != "" {
			query.Set("title", title)
		}
		if place.leafens() {
			query.Set("template", bugReportForm.Form)
		} else {
			query.Set("body", place.body(answers, left...))
		}
		longest, most := "", 0
		for _, field := range place.fields() {
			answer := strings.TrimSpace(answers[field.ID])
			if answer == "" || slices.Contains(left, field.Label) {
				continue
			}
			if place.leafens() {
				query.Set(field.ID, answer)
			}
			if len(answer) > most {
				longest, most = field.Label, len(answer)
			}
		}
		link := place.newIssue() + "?" + query.Encode()
		if len(link) <= bugReportLinkLimit || longest == "" {
			return link, left
		}
		left = append(left, longest)
	}
}
