package messenger

import (
	"cmp"
	"context"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Logging the Slack CLI in (slack login and slack auth token): the CLI asks for
// a ticket (apps.hosted.generateAuthTicket) and prints it in a command to send,
// /slackauthticket <ticket>; whoever sends it is asked in a window whether the
// CLI may work as them in that workspace — or, in more than one of an
// organization's, in the organization (apps.hosted.authTicket.ask) — and,
// saying yes (apps.hosted.authTicket.allow), is shown a challenge code. The
// CLI, given the code, trades it and the ticket for a configuration token
// (apps.hosted.exchangeAuthTicket): one of twelve hours with the refresh token
// it is got anew with, or, asked with no_rotation, a service token that lasts
// until it is revoked. A ticket is traded once; a wrong code ends it, and the
// command and the code are to be had anew. Neither of the CLI's calls carries a
// token: what lets one in is the code, which only the window shows; and asking
// for a ticket leaves nothing on the server (hosted_tickets.go), so no one
// asking for many keeps anyone else's CLI out.

// registerHostedLogin takes the CLI's login, which it logs in with to deploy
// (hosted_deploy.go) and for its other commands.
func (w *web) registerHostedLogin(api *slackapi.API) {
	api.Handle("apps.hosted.generateAuthTicket", slackapi.Method{Effect: slackapi.Changing, Run: w.authTicketOpen})
	api.Handle("apps.hosted.exchangeAuthTicket", slackapi.Method{Effect: slackapi.Changing, Run: w.authTicketTrade})
	api.Handle("apps.hosted.authTicket.ask", reading(w.authTicketAsk))
	api.Handle("apps.hosted.authTicket.allow", changing(w.authTicketAllow))
	w.registerCLIRemoval(api)
}

// authTicketOpen gives the CLI a ticket.
func (w *web) authTicketOpen(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return slackapi.Result{"ticket": w.cliTickets.open(flag(call, "no_rotation"), w.now())}, nil
}

// ticketAsker is the person who sent a ticket's command, in the screen: no
// token's, and no guest, who makes no app; the ticket is to be waiting.
func (w *web) ticketAsker(ctx context.Context, call *slackapi.Call) (caller, error) {
	if call.Token != nil {
		return caller{}, slackapi.Refuse("not_allowed_token_type")
	}
	me, _, err := w.inviter(ctx, call)
	if err != nil {
		return me, err
	}
	if _, waiting := w.cliTickets.seen(arg(call, "ticket"), w.now()); !waiting {
		return me, slackapi.Refuse("invalid_ticket")
	}
	return me, nil
}

// authTicketAsk says whether a ticket waits for the person to let it in,
// before its window opens, and the organization it would log the CLI in to,
// when that is more than their workspace.
func (w *web) authTicketAsk(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.ticketAsker(ctx, call)
	if err != nil || len(loginPlaces(me)) < 2 {
		return slackapi.Result{}, err
	}
	name, err := w.orgName(ctx, me.data, me.workspace.Org, w.readerLanguage(ctx, me))
	return slackapi.Result{"org_name": name}, err
}

// authTicketAllow lets a ticket in for the person, in their workspace,
// answering the code the CLI is to be given.
func (w *web) authTicketAllow(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.ticketAsker(ctx, call)
	if err != nil {
		return nil, err
	}
	code, why := w.cliTickets.allow(arg(call, "ticket"), me, w.now())
	if why != "" {
		return nil, slackapi.Refuse(why)
	}
	return slackapi.Result{"challenge": code}, nil
}

// authTicketTrade gives the CLI its token for a ticket allowed and its code.
func (w *web) authTicketTrade(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	data := w.service.Data()
	if data == nil {
		return nil, slackapi.Refuse("service_unavailable")
	}
	if arg(call, "ticket") == "" || arg(call, "challenge") == "" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	one, why := w.cliTickets.trade(arg(call, "ticket"), arg(call, "challenge"), w.now())
	if why != "" {
		return nil, slackapi.Refuse(why)
	}
	// The person may have left since.
	me, err := w.callerOf(ctx, data, one.place.ID, one.user)
	if err != nil {
		return nil, err
	}
	answer, err := w.cliToken(ctx, data, one)
	if err != nil {
		return nil, err
	}
	answer["is_ready"], answer["team_domain"], answer["team_name"], answer["enterprise_id"] = true, one.place.Domain, one.place.Name, one.place.Org
	if one.org {
		// Its short name is the CLI's to call it by and to choose it with (--team).
		name := w.orgNamed(ctx, me)
		answer["is_enterprise_install"], answer["team_domain"], answer["team_name"] = true, cmp.Or(orgDomain(name), strings.ToLower(one.place.Org)), name
	}
	return answer, nil
}

// cliToken is the token a ticket is traded for: a pair of its own, or a
// service token, which lasts until it is revoked and is got anew with nothing.
func (w *web) cliToken(ctx context.Context, data *store.Store, one authTicket) (slackapi.Result, error) {
	team, set := one.place.ID, ""
	if one.org {
		team, set = one.place.Org, orgLoginSet
	}
	if !one.service {
		return w.configPair(ctx, data, one.user, one.userID, one.place.ID, team, set+"login:"+newSecret("", 8))
	}
	token, now := newSecret("xoxp-"+tokenPart(one.place.ID)+"-", 24), w.now()
	if err := data.Write(ctx, func(writer *store.Writer) error {
		return writer.AddConfigToken(token, "config", one.user, one.place.ID, set+"service:"+newSecret("", 8), 0, now)
	}); err != nil {
		return nil, err
	}
	return slackapi.Result{"token": token, "team_id": team, "user_id": one.userID, "iat": now.Unix()}, nil
}
