package messenger

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// domainRule is what a workspace's domain may be: lower-case letters,
// digits and hyphens, not starting or ending with a hyphen, at most 21.
var domainRule = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,19}[a-z0-9])?$`)

// teamsCreate is Slack's admin.teams.create: a server administrator makes a
// workspace. The server's first makes its organization too, and its maker
// is the primary owner of both. Like a new Slack workspace it starts with a
// general channel every member is in and a social channel; the screens name
// them in the maker's language (general_name, social_name — the
// messenger's own arguments), else all-<domain> and social. Made from the
// screen that asks a new workspace's name, as Slack's sign-up makes one,
// there is a third, the channel its maker starts in (new_name, Slack's
// "new-channel"): new members come into it and start there too, and its
// maker is shown the list of what is left to set up (users.prefs
// "onboarding"). Slack's two welcome questions before it aren't asked:
// Leafen keeps no answers it would not use. Asked to (signup_by_domain),
// anyone of the server whose address is at its maker's own domain may join
// by themselves. Made from admin › Workspaces, as a Grid's organization
// makes one, it has the two channels and what it says of itself
// (team_description) and how the organization's people find it
// (team_discoverability).
func (w *web) teamsCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.caller(ctx, call)
	if err != nil && err != errNoWorkspace {
		return nil, err
	}
	if w.checks.Administrator == nil {
		return nil, slackapi.Refuse("not_an_admin")
	}
	admin, err := w.checks.Administrator(ctx, call.Person.UserID)
	if err != nil {
		return nil, err
	}
	if !admin {
		return nil, slackapi.Refuse("not_an_admin")
	}
	domain := strings.ToLower(arg(call, "team_domain"))
	name := arg(call, "team_name")
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return nil, slackapi.Refuse("invalid_name")
	}
	if !domainRule.MatchString(domain) {
		return nil, slackapi.Refuse("invalid_domain")
	}
	// What it says of itself, as admin › settings keeps it (team_description).
	about := arg(call, "team_description")
	if utf8.RuneCountInString(about) > 250 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if taken, err := me.data.DomainTaken(ctx, domain); err != nil {
		return nil, err
	} else if taken {
		return nil, slackapi.Refuse("domain_taken")
	}
	// How the organization's people find it (Slack's team_discoverability);
	// by invitation alone when not said.
	discoverability := "invite_only"
	if word := arg(call, "team_discoverability"); word != "" {
		value, ok := discoverabilities[word]
		if !ok {
			return nil, slackapi.Refuse("invalid_discoverability")
		}
		discoverability = value
	}
	general := arg(call, "general_name")
	if general == "" {
		general = "all-" + domain
	}
	social := arg(call, "social_name")
	if social == "" {
		social = "social"
	}
	channels := []string{general, social}
	started := arg(call, "new_name")
	if started != "" {
		channels = append(channels, started)
	}
	for _, channel := range channels {
		if utf8.RuneCountInString(channel) > 80 || !channelNameRule.MatchString(channel) {
			return nil, slackapi.Refuse("invalid_name_specials")
		}
	}
	set := firstSettings()
	if flag(call, "signup_by_domain") {
		if domains, err := emailDomains([]string{account.OwnDomain(call.Person.Email)}); err == nil && len(domains) == 1 {
			set.DomainsJoin, set.Domains = true, domains
		}
	}
	workspaces, err := me.data.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	now := w.now()
	var workspace string
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		org := ""
		role := "admin"
		if len(workspaces) > 0 {
			org = workspaces[0].Org
		} else {
			if org, err = writer.Organization(name, now); err != nil {
				return err
			}
			role = "primary_owner"
		}
		if err := writer.JoinOrganization(org, me.user.PK, role, now); err != nil {
			return err
		}
		if workspace, err = writer.Workspace(org, name, domain, now); err != nil {
			return err
		}
		if about != "" {
			if err := writer.NameWorkspace(workspace, name, about); err != nil {
				return err
			}
		}
		if err := writer.SetDiscoverability(workspace, discoverability); err != nil {
			return err
		}
		if err := writer.JoinWorkspace(workspace, me.user.PK, "primary_owner", now); err != nil {
			return err
		}
		socialID := ""
		for i, channel := range channels {
			made, err := writer.Conversation(store.Conversation{
				Kind: "public", Org: org, Workspaces: []string{workspace}, Name: channel, General: i == 0,
				CreatedBy: me.user.PK, At: now, Members: []int64{me.user.PK},
			})
			if err != nil {
				return err
			}
			// New members come into the social channel too, as Slack's do,
			// and the one its maker starts in, until the workspace's
			// settings say otherwise.
			if i > 0 {
				if err := writer.MakeDefault(made.PK); err != nil {
					return err
				}
			}
			if i == 2 {
				set.StartChannel = made.ID
				set.Starters = map[string]string{"social": socialID, "first": made.ID}
			}
			if i == 1 {
				socialID = made.ID
			}
			joined, err := writer.Post(store.Message{Conversation: made.PK, User: me.user.PK, Subtype: "channel_join", At: now})
			if err != nil {
				return err
			}
			if err := writer.ReadUpTo([]store.ReadPosition{{Conversation: made.PK, User: me.user.PK, TS: joined}}); err != nil {
				return err
			}
		}
		if started == "" && !set.DomainsJoin {
			return nil
		}
		if kept, err := json.Marshal(set); err != nil {
			return err
		} else if err := writer.SetWorkspaceSetting(workspace, settingsKey, string(kept)); err != nil {
			return err
		}
		if started == "" {
			return nil
		}
		return writer.SetPref(me.user.PK, onboardingPref, "setup")
	})
	if err != nil {
		return nil, err
	}
	w.people.forget(call.Person.UserID)
	// The apps installed over the organization that each new workspace gets.
	if len(workspaces) > 0 {
		if err := w.addToNewTeam(ctx, me, workspaces[0].Org, workspace); err != nil {
			return nil, err
		}
	}
	return slackapi.Result{"team": workspace}, nil
}

// teamBilling is Slack's team.billing.info: the plan a workspace is on.
// Leafen has no plans to pay for and gives every workspace what Slack's
// Enterprise plan has (the messenger is built as Slack's Grid), so that is
// the plan it says.
func (w *web) teamBilling(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	if _, err := w.people.member(ctx, call); err != nil {
		return nil, err
	}
	return slackapi.Result{"plan": "enterprise"}, nil
}
