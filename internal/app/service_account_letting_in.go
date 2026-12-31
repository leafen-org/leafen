package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
)

// Whose word lets someone into the company. A workspace, or an organization,
// makes the people in it the company's own where it is the company's itself:
// one of the company started it, whoever keeps it now. Someone from outside
// may start one as well as anyone, and whom they let into it is no more the
// company's than they are, nor is whom that one lets into theirs: it goes on
// from the company's own — the server's administrators, the accounts it
// made, the addresses on its domains, the members a service knows —, as far
// as each let the next in, and to no one it doesn't reach.
//
// A workspace someone from outside started may pass to one of the company,
// who didn't ask for it: the people in it stay what they were, and only whom
// one of the company lets in themselves is the company's by it, which is
// kept as they do (leafen_workspace_let_in). Someone who comes in by
// themselves, as the workspace allows the domain of their address, is let in
// by whoever allowed it, not by who has the workspace since. An organization
// that passed goes by who started it (leafen_organization_starters). One of
// the company's that passes from one of its people to another stays the
// company's by who has it now: whoever started it may leave the company. An
// app's own workspace says nothing of its people, who are in it for being in
// another.

// askStandings is how the services are asked of some accounts:
// askServiceStandings, or noServiceStandings where none can be.
type askStandings func(context.Context, core.App, []string) serviceStandings

// but is ask for whom being a member of a service says nothing of some of
// them: those who came into it by themselves.
func (ask askStandings) but(alone map[string]bool) askStandings {
	if len(alone) == 0 {
		return ask
	}
	return func(ctx context.Context, app core.App, ids []string) serviceStandings {
		said := ask(ctx, app, ids)
		said.members = maps.Clone(said.members)
		maps.DeleteFunc(said.members, func(id string, _ bool) bool { return alone[id] })
		return said
	}
}

func noServiceStandings(context.Context, core.App, []string) serviceStandings {
	return serviceStandings{}
}

// letIn is one account's having been let into something by another.
type letIn struct {
	Person string `db:"person"`
	By     string `db:"by"`
}

// letInSQL is by whom each of the accounts {:ids} was let into what they are
// in: who started it, or who let them into it.
var letInSQL = `SELECT [[in]].[[user_id]] AS [[person]], [[place]].[[owner]] AS [[by]] FROM {{leafen_workspace_memberships}} [[in]]
		JOIN {{leafen_workspaces}} [[place]] ON [[place]].[[id]] = [[in]].[[workspace_id]] AND [[place]].[[app_install_id]] = ''
		WHERE [[in]].[[user_id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[place]].[[owner]] <> [[in]].[[user_id]]
	UNION SELECT [[place]].[[workspace_owner]], [[place]].[[owner]] FROM {{leafen_workspaces}} [[place]]
		WHERE [[place]].[[workspace_owner]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[place]].[[owner]] <> [[place]].[[workspace_owner]]
			AND [[place]].[[deletion_job_id]] = '' AND [[place]].[[app_install_id]] = ''
	UNION SELECT [[kept]].[[user_id]], [[kept]].[[by_id]] FROM {{` + workspaceLetInTable + `}} [[kept]]
		WHERE [[kept]].[[user_id]] IN (SELECT [[value]] FROM json_each({:ids}))
	UNION SELECT [[in]].[[user]], COALESCE([[first]].[[user_id]], [[place]].[[owner]]) FROM {{leafen_organization_memberships}} [[in]]
		JOIN {{leafen_organizations}} [[place]] ON [[place]].[[id]] = [[in]].[[organization]]
		LEFT JOIN {{` + organizationStartersTable + `}} [[first]] ON [[first]].[[organization_id]] = [[place]].[[id]]
		WHERE [[in]].[[user]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[in]].[[status]] = '` + organizationMemberStatusActive + `'
			AND [[in]].[[role]] <> '` + organizationRoleGuest + `' AND [[place]].[[owner]] <> [[in]].[[user]]`

// guestsAmong says who of the accounts are guests of the server: who isn't
// one by themselves, and whom one of those let in, one by one.
func guestsAmong(ctx context.Context, app core.App, people []accountBelonging, ask askStandings) (map[string]bool, error) {
	guests, letBy := map[string]bool{}, map[string][]string{}
	company, seen := []string{}, map[string]bool{}
	for len(people) > 0 {
		ids := make([]string, 0, len(people))
		for _, one := range people {
			ids = append(ids, one.ID)
			seen[one.ID] = true
		}
		said, turn := ask(ctx, app, ids), []string{}
		for _, one := range people {
			if one.guest(false, said) {
				guests[one.ID] = true
				turn = append(turn, one.ID)
			} else {
				company = append(company, one.ID)
			}
		}
		// Whose word whoever would be a guest is in something by, asked of in turn.
		links, err := accountsLetIn(ctx, app, turn)
		if err != nil {
			return nil, err
		}
		for _, id := range turn {
			if by := said.strangers[id]; by != "" {
				links = append(links, letIn{Person: id, By: by})
			}
		}
		next := []string{}
		for _, link := range links {
			letBy[link.By] = append(letBy[link.By], link.Person)
			if link.By != "" && !seen[link.By] {
				seen[link.By] = true
				next = append(next, link.By)
			}
		}
		if people, err = accountBelongings(ctx, app, next); err != nil {
			return nil, err
		}
		if len(people) < len(next) {
			// Nothing says of one the server knows no more that they were a guest.
			for _, id := range next {
				if !slices.ContainsFunc(people, func(one accountBelonging) bool { return one.ID == id }) {
					company = append(company, id)
				}
			}
		}
	}
	for len(company) > 0 {
		by := company[len(company)-1]
		company = company[:len(company)-1]
		for _, person := range letBy[by] {
			if guests[person] {
				delete(guests, person)
				company = append(company, person)
			}
		}
	}
	return guests, nil
}

func accountsLetIn(ctx context.Context, app core.App, ids []string) ([]letIn, error) {
	links := []letIn{}
	if len(ids) == 0 {
		return links, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	err = app.DB().NewQuery(letInSQL).WithContext(ctx).Bind(dbx.Params{"ids": string(encoded)}).All(&links)
	return links, err
}

// accountBelongings reads where accounts belong, deleted ones too: what they
// started and whom they let in stay when they go.
func accountBelongings(ctx context.Context, app core.App, ids []string) ([]accountBelonging, error) {
	belongings := []accountBelonging{}
	if len(ids) == 0 {
		return belongings, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	err = app.DB().NewQuery(`SELECT ` + accountBelongingColumns("[[user]].[[id]]") + ` FROM {{users}} [[user]]
		WHERE [[user]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).WithContext(ctx).Bind(dbx.Params{"ids": string(encoded)}).All(&belongings)
	return belongings, err
}

// guestsOf is guestsAmong the accounts of ids, a page of them at a time.
func guestsOf(ctx context.Context, app core.App, ids []string, ask askStandings) (map[string]bool, error) {
	guests := map[string]bool{}
	for start := 0; start < len(ids); start += account.MostAccounts {
		people, err := accountBelongings(ctx, app, ids[start:min(start+account.MostAccounts, len(ids))])
		if err != nil {
			return nil, err
		}
		some, err := guestsAmong(ctx, app, people, ask)
		if err != nil {
			return nil, err
		}
		for id := range some {
			guests[id] = true
		}
	}
	return guests, nil
}

// companyWord says whether an account's word on another is the company's:
// it is no guest here. The services are asked, so it is read before the
// transaction that goes by it (service_invitations_asked.go).
func companyWord(ctx context.Context, app core.App, userID string) (bool, error) {
	if userID == "" {
		return false, nil
	}
	guests, err := guestsOf(ctx, app, []string{userID}, askServiceStandings)
	return err == nil && !guests[userID], err
}

// letInFromOutside says whether an invitation to a workspace lets in someone
// from outside: neither whoever started the workspace nor whoever invites
// them, or allowed the domain of their address there, is one of the company,
// on a server where not just anyone may sign up. One to a page, or a
// service's own, is told by its kind (account_belongings.go).
func letInFromOutside(ctx context.Context, app core.App, join accountJoin, ask askStandings) (bool, error) {
	switch join.Kind {
	case accountJoinWorkspaceEmail, accountJoinWorkspaceName, accountJoinWorkspaceLink, accountJoinTeamspaceLink, accountJoinAllowedDomain:
	default:
		return false, nil
	}
	settings, err := loadAdministratorSettings(app)
	if err != nil || settings.SignupPolicy == administratorSignupPolicyPublic {
		return false, err
	}
	var starter, owner string
	if err := app.DB().NewQuery(`SELECT [[owner]], [[workspace_owner]] FROM {{leafen_workspaces}} WHERE [[id]] = {:workspace}`).
		WithContext(ctx).Bind(dbx.Params{"workspace": join.WorkspaceID}).Row(&starter, &owner); err != nil {
		return false, err
	}
	by := join.InviterID
	if by == "" {
		by = owner
	}
	if by == "" {
		by = starter
	}
	guests, err := guestsOf(ctx, app, []string{starter, by}, ask)
	return err == nil && guests[starter] && guests[by], err
}

// awaitedByCompany says whether one of the company would let in whoever holds
// the address, proven to be theirs, by an invitation of their own that waits
// for it, or as a workspace of the company's allows its domain. Someone from
// outside inviting them too takes nothing from that.
func awaitedByCompany(ctx context.Context, app core.App, email string, ask askStandings) (bool, error) {
	email = normalizePageShareEmail(email)
	if email == "" {
		return false, nil
	}
	awaiting := []string{}
	if err := app.DB().NewQuery(`WITH [[places]] AS (
			SELECT [[place]].[[owner]], [[waiting]].[[inviter_id]] AS [[by_id]] FROM {{leafen_workspace_invitations}} [[waiting]]
				JOIN {{leafen_workspaces}} [[place]] ON [[place]].[[id]] = [[waiting]].[[workspace_id]] AND [[place]].[[deletion_job_id]] = ''
				WHERE [[waiting]].[[email]] = {:email} AND [[waiting]].[[status]] = 'pending'
			UNION SELECT [[place]].[[owner]], ` + allowedEmailDomainBySQL + ` FROM {{leafen_workspace_allowed_email_domains}} [[allowed]]
				JOIN {{leafen_workspaces}} [[place]] ON [[place]].[[id]] = [[allowed]].[[workspace_id]] AND [[place]].[[deletion_job_id]] = ''
				WHERE [[allowed]].[[domain]] = {:domain})
		SELECT [[owner]] FROM [[places]] WHERE [[owner]] <> '' UNION SELECT [[by_id]] FROM [[places]] WHERE [[by_id]] <> ''`).
		WithContext(ctx).Bind(dbx.Params{"email": email, "domain": emailDomain(email)}).Column(&awaiting); err != nil {
		return false, err
	}
	guests, err := guestsOf(ctx, app, awaiting, ask)
	return err == nil && len(guests) < len(awaiting), err
}

// allowedEmailDomainBySQL is who allowed the domain [[allowed]] names in its
// workspace [[place]], by the organization's log: whoever has the workspace
// now may know nothing of it, as one of the company does whom someone from
// outside passed theirs to. Where the log says no more, it is who started
// the workspace. The reads, most of a log, are left out as a workspace
// owner's reading leaves them out, for the order kept for that one
// (organization_audit_workspace_order_schema.go).
const allowedEmailDomainBySQL = `COALESCE((SELECT [[line]].[[actor_id]] FROM {{leafen_organization_audit_events}} [[line]]
	WHERE [[line]].[[organization_id]] = [[place]].[[organization]] AND [[line]].[[workspace_id]] = [[place]].[[id]]
		AND [[line]].[[action]] NOT GLOB '` + readLogAction + `*' AND [[line]].[[action]] NOT GLOB '` + workspaceActivityPrefix + `*'
		AND [[line]].[[action]] = '` + allowedEmailDomainAddAuditAction + `' AND [[line]].[[actor_id]] <> ''
		AND json_extract([[line]].[[metadata_json]], '$.domain') = [[allowed]].[[domain]]
	ORDER BY [[line]].[[created]] DESC, [[line]].[[id]] DESC LIMIT 1), [[place]].[[owner]])`

// keepWorkspaceLetInByDomain keeps who let someone into a workspace they
// came to by themselves: whoever allowed the domains of theirs there, but
// for themselves, who say of themselves nothing.
func keepWorkspaceLetInByDomain(app core.App, workspaceID, userID string, domains []string, now int64) error {
	encoded, err := json.Marshal(domains)
	if err != nil {
		return err
	}
	allowedBy := []string{}
	if err := app.DB().NewQuery(`SELECT DISTINCT ` + allowedEmailDomainBySQL + ` FROM {{leafen_workspace_allowed_email_domains}} [[allowed]]
		JOIN {{leafen_workspaces}} [[place]] ON [[place]].[[id]] = [[allowed]].[[workspace_id]]
		WHERE [[place]].[[id]] = {:workspace} AND [[allowed]].[[domain]] IN (SELECT [[value]] FROM json_each({:domains}))`).
		Bind(dbx.Params{"workspace": workspaceID, "domains": string(encoded)}).Column(&allowedBy); err != nil {
		return err
	}
	for _, by := range allowedBy {
		if by == userID || by == "" {
			continue
		}
		if err := keepWorkspaceLetIn(app, workspaceID, userID, by, now); err != nil {
			return err
		}
	}
	return nil
}

// keepWorkspaceLetIn keeps by whom someone was let into a workspace, or made
// its owner, where that isn't who started it: its owner, for someone a
// company login brings by themselves. It goes as they leave.
func keepWorkspaceLetIn(app core.App, workspaceID, userID, byID string, now int64) error {
	if byID == userID {
		byID = ""
	}
	_, err := app.DB().NewQuery(`INSERT INTO {{` + workspaceLetInTable + `}} ([[workspace_id]], [[user_id]], [[by_id]], [[kept_at]])
		SELECT [[id]], {:user}, COALESCE(NULLIF({:by}, ''), [[workspace_owner]]), {:now} FROM {{leafen_workspaces}}
		WHERE [[id]] = {:workspace} AND [[app_install_id]] = '' AND COALESCE(NULLIF({:by}, ''), [[workspace_owner]]) NOT IN ('', {:user}, [[owner]])
		ON CONFLICT DO NOTHING`).
		Bind(dbx.Params{"workspace": workspaceID, "user": userID, "by": byID, "now": now}).Execute()
	return err
}

// keepWorkspacePassedOn keeps whom one of the company, who started a
// workspace or had it, had let into it as let in by whoever of the company
// has it now, so that they stay the company's when the one before leaves. It
// goes by what the documents know, as it is in a transaction.
func keepWorkspacePassedOn(ctx context.Context, app core.App, workspaceID, previousID string, now int64) error {
	var starter, owner string
	if err := app.DB().NewQuery(`SELECT [[owner]], [[workspace_owner]] FROM {{leafen_workspaces}} WHERE [[id]] = {:workspace} AND [[app_install_id]] = ''`).
		WithContext(ctx).Bind(dbx.Params{"workspace": workspaceID}).Row(&starter, &owner); errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	guests, err := guestsByDocuments(ctx, app, starter, previousID, owner)
	if err != nil || guests[owner] || owner == "" || owner == starter {
		return err
	}
	passed := dbx.Params{"workspace": workspaceID, "owner": owner, "starter": starter, "previous": previousID, "now": now}
	// Whoever started it may be the one it passes from: by both words, then.
	for _, let := range []struct{ by, people string }{
		{starter, `SELECT [[user_id]] FROM {{leafen_workspace_memberships}} WHERE [[workspace_id]] = {:workspace}`},
		{previousID, `SELECT [[user_id]] FROM {{` + workspaceLetInTable + `}} WHERE [[workspace_id]] = {:workspace} AND [[by_id]] = {:previous}`},
	} {
		if let.by == "" || guests[let.by] {
			continue
		}
		if _, err := app.DB().NewQuery(`INSERT INTO {{` + workspaceLetInTable + `}} ([[workspace_id]], [[user_id]], [[by_id]], [[kept_at]])
			SELECT {:workspace}, [[user_id]], {:owner}, {:now} FROM (` + let.people + `) WHERE [[user_id]] NOT IN ({:owner}, {:starter})
			ON CONFLICT DO NOTHING`).WithContext(ctx).Bind(passed).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// keepOrganizationPassedOn is keepWorkspacePassedOn for an organization,
// which goes by its owner again once it passed from one of the company to
// another.
func keepOrganizationPassedOn(ctx context.Context, app core.App, organizationID string) error {
	var starter, owner string
	if err := app.DB().NewQuery(`SELECT [[first]].[[user_id]], [[place]].[[owner]] FROM {{`+organizationStartersTable+`}} [[first]]
		JOIN {{leafen_organizations}} [[place]] ON [[place]].[[id]] = [[first]].[[organization_id]] WHERE [[place]].[[id]] = {:organization}`).
		WithContext(ctx).Bind(dbx.Params{"organization": organizationID}).Row(&starter, &owner); errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	guests, err := guestsByDocuments(ctx, app, starter, owner)
	if err != nil || guests[starter] || guests[owner] {
		return err
	}
	_, err = app.DB().NewQuery(`DELETE FROM {{` + organizationStartersTable + `}} WHERE [[organization_id]] = {:organization}`).
		WithContext(ctx).Bind(dbx.Params{"organization": organizationID}).Execute()
	return err
}

// guestsByDocuments is guestsOf where the services can't be asked.
func guestsByDocuments(ctx context.Context, app core.App, ids ...string) (map[string]bool, error) {
	services, err := serviceInvitedStandings(app)
	if err != nil {
		return nil, err
	}
	return guestsOf(ctx, app, slices.DeleteFunc(ids, func(id string) bool { return id == "" }), services)
}

// serviceInvitedStandings answers for the services where they can't be
// asked: whoever a service's own invitation made is its guest, as far as is
// known.
func serviceInvitedStandings(app core.App) (askStandings, error) {
	invited := []string{}
	if err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_account_joins}}
		WHERE [[kind]] IN ('` + accountJoinServiceEmail + `', '` + accountJoinServiceLink + `')`).Column(&invited); err != nil {
		return nil, err
	}
	guests := map[string]bool{}
	for _, id := range invited {
		guests[id] = true
	}
	return func(context.Context, core.App, []string) serviceStandings { return serviceStandings{guests: guests} }, nil
}
