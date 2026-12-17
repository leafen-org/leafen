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
// (bug_report_form.go): the six fields, the server's version, system and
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
		return nil, draftBugReport(ctx, app, authority.owner(), authority.Resource, input), nil
	})
}

// draftBugReport drafts a report for an agent of the person userID's,
// connected to the server at address.
func draftBugReport(ctx context.Context, app core.App, userID, address string, input leafenMCPBugReportInput) leafenMCPBugReportOutput {
	title := strings.Join(strings.Fields(input.Title), " ")
	answers := map[string]string{
		"version": currentServerBuild(app).Build, "system": bugReportSystem(app, input.Client), "service": bugReportPart(input.Service),
		"data": input.Data, "steps": input.Steps, "result": input.Result, "fix": input.Fix, "details": input.Details,
	}
	draft := leafenMCPBugReportOutput{
		Title: title, Version: answers["version"], System: answers["system"], Service: answers["service"], Body: bugReportBody(answers),
		Repository: bugReportForm.Repository, Security: bugReportForm.Security, SimilarSearch: bugReportSearchPage(title),
	}
	if title == "" {
		draft.Missing = append(draft.Missing, "Title")
	}
	if draft.Service == "" {
		draft.Parts = bugReportParts()
	}
	for _, field := range bugReportForm.Fields {
		if field.Required && strings.TrimSpace(answers[field.ID]) == "" {
			draft.Missing = append(draft.Missing, field.Label)
		}
	}
	draft.Personal = bugReportPersonal(app, userID, address, title, input.Data, input.Steps, input.Result, input.Fix, input.Details, input.Client)
	draft.NewIssueURL, draft.NotInLink = bugReportLink(title, answers)
	draft.Similar, draft.SimilarNote = bugReportSimilar(ctx, title)
	draft.Licensed = bugReportLicensed(app, title)
	draft.Next = bugReportNext(draft)
	return draft
}

// bugReportNext says what the agent does with the draft.
func bugReportNext(draft leafenMCPBugReportOutput) string {
	steps := []string{}
	if draft.Licensed != nil {
		steps = append(steps, "This server holds Leafen's commercial license: ask the person whether to send the report privately, by mail to "+
			draft.Licensed.Mail+" with the license number (the subject in licensed), or as a public issue below whose link they then mail there with the number. "+
			"By mail their own data may stay; company data (page content, names, addresses, personal data in logs) goes only by mail, never into a public issue.")
	}
	if len(draft.Personal) > 0 {
		steps = append(steps, "Replace with made-up data what looks like "+strings.Join(draft.Personal, ", ")+", then call this again.")
	}
	if len(draft.Missing) > 0 {
		steps = append(steps, "Ask the person, one thing at a time, for what is missing: "+strings.Join(draft.Missing, ", ")+".")
	}
	if len(draft.Similar) > 0 {
		steps = append(steps, "Look at the similar issues with the person: if one is the same problem, suggest adding to it (a comment with what is new) instead of a new issue.")
	} else {
		steps = append(steps, "Before a new issue, look through similarSearch for the same symptom.")
	}
	steps = append(steps,
		"Show the person the title and body as they would be posted, in full, and ask whether to post it. Post nothing before their yes.",
		"On their yes: with a GitHub login (gh), run gh issue create --repo "+draft.Repository+" with the title and the body as it is; "+
			"without one, give them newIssueUrl to check and submit themselves.")
	if len(draft.NotInLink) > 0 {
		steps = append(steps, "The link leaves out "+strings.Join(draft.NotInLink, ", ")+": they paste it from the body into the form.")
	}
	steps = append(steps, "If they say no, drop it and don't offer this report again.")
	return strings.Join(steps, " ")
}
