package app

import (
	"fmt"
	"slices"
	"strings"
)

// A report says the part of Leafen it is about, as the repository's form
// asks (bug_report_form.json's parts, the form's "Part of Leafen"): the
// pages, each service the server mounts by what it is called (Service.Title)
// — the messenger, the drive, the office editors, the app platform —, the
// desktop and phone apps, or another. An agent's report names it from what
// failed; the messenger's Slack-compatible endpoint fills in its own (service
// beside the documents' report path, slack_mcp_report.go); the screens' Report issue
// fills in theirs (shared-web/src/reportIssue.ts). A service mounted under a
// name the form doesn't list stops the server as it starts, so the form, the
// tool and the screens keep one list as services are added.

// The parts besides the services: the pages first, the apps and another
// after them.
const (
	bugReportPartPages = "Pages"
	bugReportPartOther = "Other"
	// The app platform itself, as the service is called; a problem in an
	// installed app is the app's (bug_report_apps.go).
	bugReportPartApps = "Apps"
)

var bugReportPartsAfter = []string{"Desktop app", "Phone app", bugReportPartOther}

// checkServiceBugReport refuses, as a service is mounted, one called by a
// name the form's parts don't list (the parts besides the services are the
// form's own: bugReportPartPages, bugReportPartsAfter).
func checkServiceBugReport(service Service) {
	if service.Title != "" && !slices.Contains(bugReportForm.Parts, service.Title) {
		panic(fmt.Sprintf("leafen: service %q is called %q, which the bug form's parts (bug_report_form.json, .github/ISSUE_TEMPLATE/bug_report.yml) don't list",
			service.Name, service.Title))
	}
}

// bugReportParts are the parts this server's report may name: the pages,
// its services, then the apps and another.
func bugReportParts() []string {
	parts := []string{bugReportPartPages}
	for _, service := range servicesOn() {
		if service.Title != "" && !slices.Contains(parts, service.Title) {
			parts = append(parts, service.Title)
		}
	}
	return append(parts, bugReportPartsAfter...)
}

// bugReportPart is the part a report names, as the form's list names it: by
// that name or the service's own (drive, messenger), in any case; another
// is the form's other, and none is "".
func bugReportPart(given string) string {
	given = strings.TrimSpace(given)
	if given == "" {
		return ""
	}
	for _, service := range servicesOn() {
		if service.Title != "" && (strings.EqualFold(given, service.Title) || strings.EqualFold(given, service.Name)) {
			return service.Title
		}
	}
	for _, part := range bugReportForm.Parts {
		if strings.EqualFold(given, part) {
			return part
		}
	}
	return bugReportPartOther
}
