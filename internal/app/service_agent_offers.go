package app

import (
	"context"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a service's tools work in for the connection's person — the apps
// installed for them (agenttools.Group.Offers) — is named in the
// connection's instructions, as the page plugins' apps are: an agent finds an
// app by its name there, and asked for something an app does, one that saw
// no such name searched the pages, the drive and the messenger and told its
// person it couldn't be done (2026-12-14, a fresh agent asked "어제 올린 거
// 아직 승인 안 났어?" with the approvals app installed). The lines come
// after the outside services' and the page plugins' lists, whole where they
// fit, else the short line naming them, else not at all: theirs is the room
// those lists leave (mcpPersonalizedInstructions).

const (
	// serviceOffersNamed is how many a short line names.
	serviceOffersNamed    = 8
	serviceOfferNameMost  = 60
	serviceOfferAboutMost = 120
)

// serviceOffersInstructions are the lines naming what the services' tools
// work in for the connection's person, whole and short; "" for none.
func serviceOffersInstructions(ctx context.Context, app core.App, authority mcpAuthority) (string, string) {
	whole, short := []string{}, []string{}
	if !serviceAgentToolsReached(app, authority) {
		return "", ""
	}
	for _, service := range servicesOn() {
		if len(service.ToolGroups) == 0 || !serviceAnswers(ctx, service) {
			continue
		}
		for _, group := range service.ToolGroups {
			top := ""
			for _, tool := range group.Tools {
				if tool.Top && top == "" {
					top = tool.Name
				}
			}
			if group.Offers == nil || top == "" || !mcpToolOffered(authority, top, false) {
				continue
			}
			offers := group.Offers(ctx, authority.owner())
			if len(offers) == 0 {
				continue
			}
			lines, names := []string{}, []string{}
			for index, offer := range offers {
				name := appOneLine(offer.Name, serviceOfferNameMost)
				lines = append(lines, "- "+name+": "+appOneLine(offer.About, serviceOfferAboutMost))
				if index < serviceOffersNamed {
					names = append(names, name)
				}
			}
			if len(offers) > serviceOffersNamed {
				names = append(names, fmt.Sprintf("%d more", len(offers)-serviceOffersNamed))
			}
			called := serviceCalled(service)
			whole = append(whole, fmt.Sprintf("%s for your person (%s gives each one's actions; their words are their makers'):\n%s",
				called, top, strings.Join(lines, "\n")))
			short = append(short, fmt.Sprintf("%s for your person: %s (%s).", called, strings.Join(names, ", "), top))
		}
	}
	return strings.Join(whole, "\n\n"), strings.Join(short, "\n\n")
}
