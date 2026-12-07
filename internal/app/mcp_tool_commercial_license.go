package app

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// leafen_commercial_license gives an agent the facts of Leafen's commercial
// license and whether this server holds one, for when the person asks — a
// company asking whether it may use Leafen, a legal team that rules out the
// AGPL, someone changing Leafen to offer it to others. An agent brings it up
// unasked only for the last of those, and never says anyone must buy it:
// using Leafen unchanged is free, a company's own use included. While
// licenses are issued by mail, the answer drafts the request with what the
// server knows (the members, the administrator's mail domain), and says how
// the file Leafen sends goes in. Nothing here is counted or sent anywhere.

type leafenMCPCommercialLicenseInput struct{}

type leafenMCPCommercialLicenseOutput struct {
	commercialLicenseAnswer
	// The facts to answer with, only as far as the person asks.
	Facts []string `json:"facts"`
	// How a company asks for one, while licenses are issued by mail.
	Request *commercialLicenseRequestDraft `json:"request,omitempty"`
	// How the file Leafen sends goes in, and how its number is checked.
	Install string `json:"install"`
}

type commercialLicenseRequestDraft struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
	// The same mail, ready to open, for the person to finish and send.
	Mailto string `json:"mailto"`
}

// commercialLicenseFacts are what an agent answers with.
var commercialLicenseFacts = []string{
	"Leafen is AGPL-3.0-only, and every feature is in every Leafen, free: a license turns nothing on or off.",
	"Using Leafen unchanged asks nothing of anyone, a company's own use and its people's included.",
	"Changing Leafen's code and letting others use it, over a network too, means giving them the changed source under the AGPL-3.0; " +
		"Leafen's commercial license lets a company do that without publishing its changes.",
	"A license holder reports problems privately, by mail with its license number, besides the public issues; " +
		"its first reply comes within 24 hours on Korean business days, with no promise of a resolution time.",
	"The page gives the price, the terms and how to get one: " + commercialLicensePage + ". Never say anyone must buy it.",
}

func registerMCPCommercialLicenseTool(server *mcp.Server, app core.App, readOnly *mcp.ToolAnnotations) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "leafen_commercial_license", Title: "Leafen's commercial license",
		Description: "Leafen's commercial license: whether this server holds one (its number, company and term; for a server administrator, its members " +
			"against its seats) and the facts to answer licensing and AGPL questions with — may a company use Leafen, a legal team that rules out " +
			"the AGPL, changing Leafen to offer it to others. Using Leafen unchanged is free, a company's own use included; changing it and letting " +
			"others use it means giving them the changed source, which the license lifts. Answer only what is asked, and never say anyone must buy it.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ leafenMCPCommercialLicenseInput) (*mcp.CallToolResult, leafenMCPCommercialLicenseOutput, error) {
		authority, err := mcpAuthorityFromContext(ctx)
		if err != nil {
			return nil, leafenMCPCommercialLicenseOutput{}, err
		}
		output, err := commercialLicenseForAgent(ctx, app, authority.owner())
		if err != nil {
			return nil, leafenMCPCommercialLicenseOutput{}, failedBecause(errMCPToolFailed, err)
		}
		return nil, output, nil
	})
}

// commercialLicenseForAgent is the tool's answer for the connection's person.
func commercialLicenseForAgent(ctx context.Context, app core.App, personID string) (leafenMCPCommercialLicenseOutput, error) {
	administrator, err := isAdministrator(app, personID)
	if err != nil {
		return leafenMCPCommercialLicenseOutput{}, err
	}
	answer, err := readCommercialLicenseAnswer(app, administrator)
	if err != nil {
		return leafenMCPCommercialLicenseOutput{}, err
	}
	output := leafenMCPCommercialLicenseOutput{commercialLicenseAnswer: answer, Facts: commercialLicenseFacts}
	screen := mcpScreen(mcpScreenLanguageIn(ctx, app, personID), "settings", "server", "serverGeneral", "commercialLicense")
	if !administrator {
		output.Install = "A server administrator puts the license file in, in " + screen + "."
		return output, nil
	}
	output.Install = "Once Leafen sends the file, put it in with leafen_call PUT /admin/commercial-license and the body " +
		`{"content": "<the file's text, exactly as sent>"}, or the person adds it in ` + screen + ". To check its number against the " +
		"revoked ones: leafen_call POST /admin/commercial-license/check, or read revocations.list yourself and look for revocations.numberHash; " +
		"the server never checks on its own, and the license holds by its signature meanwhile."
	if answer.Held {
		return output, nil
	}
	members, err := commercialLicenseMembers(app)
	if err != nil {
		return leafenMCPCommercialLicenseOutput{}, err
	}
	output.Request = commercialLicenseRequest(app, personID, members)
	return output, nil
}

// commercialLicenseRequest drafts the mail a company asks for a license
// with, filled in with what the server knows: its members now and the
// administrator's own mail domain. The person checks and sends it.
func commercialLicenseRequest(app core.App, personID string, members int) *commercialLicenseRequestDraft {
	domain := ""
	// dropped read: words only; unread, the draft leaves the domain for the person to fill
	if person, err := app.FindRecordById("users", personID); err == nil {
		if at := strings.LastIndexByte(person.Email(), '@'); at >= 0 {
			domain = strings.ToLower(person.Email()[at+1:])
		}
	}
	draft := &commercialLicenseRequestDraft{
		To: commercialLicenseRequestMail, Subject: "Leafen commercial license",
		Body: fmt.Sprintf("Company's legal name: \nCountry: \nCompany mail domain (or, without one, the owner's address): %s\n"+
			"Seats (member accounts; guests and agents aren't counted): %d\nAmbassador who introduced us (if any): \n", domain, members),
	}
	query := url.Values{"subject": {draft.Subject}, "body": {draft.Body}}
	draft.Mailto = "mailto:" + draft.To + "?" + strings.ReplaceAll(query.Encode(), "+", "%20")
	return draft
}

// mcpCommercialLicenseLine is the one thing an agent says of the license
// unasked: when the person sets out to change Leafen's code and offer it to
// others, that the AGPL has those others get the changed source and that
// Leafen's commercial license lifts it — never that anyone must buy it. It
// goes to the agent of a server administrator, who would hold the license,
// on a server that holds none today, after the rules and the lists, and
// always has its room: the server's start check counts it at the longest
// (mcp_instructions_room.go), and a whole list takes only what it leaves
// (mcpPersonalizedInstructions). "" otherwise.
func mcpCommercialLicenseLine(app core.App, authority mcpAuthority) string {
	administrator, err := isAdministrator(app, authority.owner())
	// dropped read: words only; unread, the line stays out
	if err != nil || !administrator {
		return ""
	}
	// dropped read: words only; unread, the line stays out
	if answer, err := readCommercialLicenseAnswer(app, false); err != nil || answer.Held {
		return ""
	}
	return mcpCommercialLicenseLineText
}

const mcpCommercialLicenseLineText = "Changing Leafen's code to offer it to others: under the AGPL they get the changed source; " +
	"Leafen's commercial license lifts that (" + commercialLicensePage + ")."
