package app

import (
	"context"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"leafen.org/leafen/internal/bugreport"
)

// leafen_bug_report drafts a report of a problem in Leafen itself for the
// repository's bug form, as the app's Report issue opens it
// (bug_report_form.go), or in an installed app for the app's own repository
// (bug_report_apps.go): the six fields, the server's version, system and
// install filled in, the new-issue link with the draft in it and the issues
// already there with the same words. It posts nothing: the agent shows the
// person the draft and posts it, or hands them the link, only on their yes
// (docs/bug-reports.md).

// The tool's input and draft are every endpoint's (internal/bugreport): the
// messenger's Slack-compatible one drafts the same report through the
// server's checks (account.Checks.BugReport, service_account_checks.go).
type (
	leafenMCPBugReportInput  = bugreport.Input
	leafenMCPBugReportOutput = bugreport.Draft
)

func registerMCPBugReportTool(server *mcp.Server, app core.App) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &[]bool{true}[0]}
	mcp.AddTool(server, &mcp.Tool{
		Name: bugreport.ToolName, Title: bugreport.ToolTitle, Description: bugreport.ToolDescription,
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input leafenMCPBugReportInput) (*mcp.CallToolResult, leafenMCPBugReportOutput, error) {
		authority, err := mcpAuthorityFromContext(ctx)
		if err != nil {
			return nil, leafenMCPBugReportOutput{}, err
		}
		return nil, draftBugReport(ctx, app, bugReportBy{userID: authority.owner(), address: authority.Resource, authority: &authority}, input), nil
	})
}

// draftBugReport drafts a report for an agent.
func draftBugReport(ctx context.Context, app core.App, by bugReportBy, input leafenMCPBugReportInput) leafenMCPBugReportOutput {
	title := strings.Join(strings.Fields(input.Title), " ")
	subject := bugReportSubjectOf(ctx, app, by, input)
	place := subject.place
	answers := map[string]string{
		"version": currentServerBuild(app).Build, "system": bugReportSystem(app, input.Client), "service": subject.service,
		bugReportAppField: subject.line(),
		"data":            input.Data, "steps": input.Steps, "result": input.Result, "fix": input.Fix, "details": input.Details,
	}
	// Leafen's form asks for no app: one Leafen carries is named in its details.
	if subject.of != nil && place.leafens() {
		answers["details"] = strings.TrimSpace("App: " + subject.line() + "\n" + input.Details)
	}
	draft := leafenMCPBugReportOutput{
		Title: title, Version: answers["version"], System: answers["system"], Service: answers["service"], Body: place.body(answers),
		Repository: string(place), Similar: []bugReportIssue{}, App: subject.of, Apps: subject.choose,
		Security: subject.security,
	}
	if title == "" {
		draft.Missing = append(draft.Missing, "Title")
	}
	if draft.Service == "" && subject.of == nil {
		draft.Parts = bugReportParts()
	}
	for _, field := range place.fields() {
		if field.Required && strings.TrimSpace(answers[field.ID]) == "" {
			draft.Missing = append(draft.Missing, field.Label)
		}
	}
	draft.Personal = bugReportPersonal(app, by.userID, by.address, title, input.Data, input.Steps, input.Result, input.Fix, input.Details, input.Client)
	unsaid := subject.unsaid(title, input.Data, input.Steps, input.Result, input.Fix, input.Details, input.Client, input.Service)
	if place != "" {
		draft.NewIssueURL, draft.NotInLink = place.link(title, answers)
	}
	switch {
	case place == "":
		draft.SimilarNote = "Not searched: nothing of a report that goes nowhere public is sent out."
	case len(unsaid) > 0:
		draft.SimilarNote = "Not searched: the report names an app whose repository isn't known here, and GitHub isn't told of it."
	default:
		draft.SimilarSearch = place.searchPage(title)
		draft.Similar, draft.SimilarNote = place.similar(ctx, title)
	}
	// The license's private way is Leafen's own: an app's report isn't for it.
	if place.leafens() {
		draft.Licensed = bugReportLicensed(app, title)
	}
	draft.Next = bugReportNext(draft, subject, unsaid, by.administers(app))
	return draft
}
