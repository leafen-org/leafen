package messenger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The security advisor of a workspace's administrators: what of its security
// is worth another look, each a card with what is so now. A card says only
// what the server read just then; what it can't read has no card, never one
// that says all is well. The two that are the server's own — a company's
// login and its directory — are read by the server's administrator alone, and
// the audit log's by the owners, whose log it is. A card put away stays away
// for a year, for all who look after the workspace.

func (w *web) registerAdvisor(api *slackapi.API) {
	api.Handle("admin.advisor.list", reading(w.advisorList))
	api.Handle("admin.advisor.archive", changing(w.advisorKeeps(true)))
	api.Handle("admin.advisor.restore", changing(w.advisorKeeps(false)))
}

const (
	adviceTwoFactor = "two_factor"
	adviceDesktop   = "desktop_sessions"
	adviceMobile    = "mobile_sessions"
	adviceSSO       = "sso"
	adviceSCIM      = "scim"
	adviceAuditAPI  = "audit_api"

	// advicePutAway is how long a card put away stays so.
	advicePutAway = 365 * 24 * time.Hour
	// auditWatched is how lately the audit log was read through its API for
	// it to be watched over.
	auditWatched = 30 * 24 * time.Hour
)

// advice is one card: what is so now by a word the screens know (State), with
// when, where the state has a time, and whether it is as it should be.
type advice struct {
	ID       string `json:"id"`
	State    string `json:"state"`
	Good     bool   `json:"good"`
	At       int64  `json:"at,omitempty"`
	Archived int64  `json:"date_archived,omitempty"`
}

// advised are the cards of a workspace its administrator reads, in their
// order.
func (w *web) advised(ctx context.Context, me caller) ([]advice, error) {
	cards := []advice{}
	people, accounts, err := workspaceAccounts(ctx, me)
	if err != nil {
		return nil, err
	}
	// Those who left sign in nowhere here.
	accounts = slices.DeleteFunc(accounts, func(id string) bool { return people[id].LeftAt != 0 || people[id].Deactivated })
	posture, server, err := w.signInPosture(ctx, me, accounts)
	if err != nil {
		return nil, err
	}
	if server {
		state := "off"
		if posture.SSO && posture.SSOAvoidable {
			state = "avoidable"
		} else if posture.SSO {
			state = "held"
		}
		cards = append(cards, advice{ID: adviceSSO, State: state, Good: state == "held"})
	}
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	state := "not_required"
	if set.SecondFactor {
		state = "required"
	}
	cards = append(cards, advice{ID: adviceTwoFactor, State: state, Good: set.SecondFactor})
	if w.checks.SessionLimits != nil {
		endless, err := w.sessionsEndless(ctx, me.workspace.ID, accounts)
		if err != nil {
			return nil, err
		}
		state := "limited"
		if endless {
			state = "endless"
		}
		cards = append(cards, advice{ID: adviceDesktop, State: state, Good: !endless}, advice{ID: adviceMobile, State: state, Good: !endless})
	}
	if server {
		card := advice{ID: adviceSCIM, State: "off"}
		if posture.SCIM {
			card.State = "silent"
		}
		if posture.SCIM && !posture.SCIMLast.IsZero() {
			card.State, card.Good, card.At = "called", true, posture.SCIMLast.Unix()
		}
		cards = append(cards, card)
	}
	if person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID); err != nil {
		return nil, err
	} else if above(person.Role) >= 2 {
		last, err := me.data.AuditAPIRead(ctx, me.workspace.Org)
		if err != nil {
			return nil, err
		}
		card := advice{ID: adviceAuditAPI, State: "silent", At: last}
		if last != 0 {
			card.State = "stopped"
		}
		if last != 0 && w.now().Sub(time.Unix(last, 0)) < auditWatched {
			card.State, card.Good = "called", true
		}
		cards = append(cards, card)
	}
	return cards, nil
}

// signInPosture is how the server lets the workspace's people in, and
// whether the one asking is the server's administrator, who alone reads it.
func (w *web) signInPosture(ctx context.Context, me caller, accounts []string) (account.SignInPosture, bool, error) {
	if w.checks.SignInPosture == nil {
		return account.SignInPosture{}, false, nil
	}
	posture, err := w.checks.SignInPosture(ctx, me.account, accounts)
	if errors.Is(err, account.ErrNotServerAdministrator) || errors.Is(err, account.ErrSignInsNotAllowed) {
		return posture, false, nil
	}
	return posture, err == nil, err
}

// sessionsEndless says whether anyone of a workspace stays signed in for as
// long as they use it, no longest time set for them. The first such person
// answers it.
func (w *web) sessionsEndless(ctx context.Context, workspace string, accounts []string) (bool, error) {
	for _, id := range accounts {
		limits, err := w.checks.SessionLimits(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			continue // an account gone since: it signs in no more
		}
		if err != nil {
			return false, err
		}
		if limits.Most == 0 {
			return true, nil
		}
	}
	return false, nil
}

// advisorArchived are the cards of a workspace put away and when, those of
// more than a year ago left out: they are to be looked at again.
func (w *web) advisorArchived(ctx context.Context, me caller) (map[string]int64, error) {
	archived := map[string]int64{}
	kept, err := me.data.WorkspaceSetting(ctx, me.workspace.ID, store.AdvisorArchived)
	if err != nil {
		return nil, err
	}
	if kept != "" {
		if err := json.Unmarshal([]byte(kept), &archived); err != nil {
			return nil, err
		}
	}
	for id, at := range archived {
		if w.now().Sub(time.Unix(at, 0)) >= advicePutAway {
			delete(archived, id)
		}
	}
	return archived, nil
}

func (w *web) advisorList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	cards, err := w.advised(ctx, me)
	if err != nil {
		return nil, err
	}
	archived, err := w.advisorArchived(ctx, me)
	if err != nil {
		return nil, err
	}
	attention := 0
	for at := range cards {
		cards[at].Archived = archived[cards[at].ID]
		if !cards[at].Good && cards[at].Archived == 0 {
			attention++
		}
	}
	return slackapi.Result{"cards": cards, "attention": attention}, nil
}

// advisorKeeps puts a card away (card, its ID), or brings it back: one the
// administrator asking sees.
func (w *web) advisorKeeps(away bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.adminIn(ctx, call)
		if err != nil {
			return nil, err
		}
		cards, err := w.advised(ctx, me)
		if err != nil {
			return nil, err
		}
		id := arg(call, "card")
		if !slices.ContainsFunc(cards, func(card advice) bool { return card.ID == id }) {
			return nil, slackapi.Refuse("card_not_found")
		}
		var at int64
		if away {
			at = w.now().Unix()
		}
		return slackapi.Result{}, me.data.Write(ctx, func(writer *store.Writer) error { return writer.PutAdviceAway(me.workspace.ID, id, at) })
	}
}

// noteAuditAPIRead keeps when an organization's audit log was last read
// through its API, to the hour.
func (w *web) noteAuditAPIRead(ctx context.Context, me caller) error {
	now := w.now()
	last, err := me.data.AuditAPIRead(ctx, me.workspace.Org)
	if err != nil || now.Sub(time.Unix(last, 0)) < time.Hour {
		return err
	}
	return me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.SetWorkspaceSetting(me.workspace.ID, store.AuditAPIReadAt, strconv.FormatInt(now.Unix(), 10))
	})
}
