package messenger

import (
	"context"
	"slices"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
)

// Keeping up with the server's company groups: someone put in one, or taken
// out of it, is so in the messenger within seconds, whether or not they ever
// open it. The server says with one word that something changed
// (account.Checks.AccountsVersion); then each group's list is compared with
// the one last taken up (store/idp_groups.go), a question or two for a group
// that is the same however many are in it, and what differs is done a few
// people at a write, so a group of ten thousand holds up nobody's message.
// It starts over with the server and goes on from what is kept, and what is
// done already it finds done.

const (
	// companyGroupsEvery is how often the server is asked whether anything
	// of its groups changed.
	companyGroupsEvery = 5 * time.Second
	// groupListAtOnce is how many people one write takes on or off a list,
	// groupPeopleAtOnce how many it puts in a workspace or a channel or
	// takes out, which is more for each.
	groupListAtOnce   = 500
	groupPeopleAtOnce = 50
	// soonWait is how long a call that connected something waits for it to be
	// done before it answers: a small group's is by then.
	soonWait = 3 * time.Second
)

// companyGroups keeps up with the server's company groups.
type companyGroups struct {
	web *web
	// mu has one go at them at a time; followed is what the server and the
	// messenger said of their people as the last whole one began.
	mu       sync.Mutex
	followed string
}

// run keeps up for as long as the messenger's file is open.
func (groups *companyGroups) run() {
	checks := groups.web.checks
	if checks.CompanyGroupsAmong == nil || checks.CompanyGroups == nil || checks.InCompanyGroups == nil || checks.Accounts == nil || checks.AccountsVersion == nil {
		return
	}
	ctx, ticker := groups.web.loops.ctx(), time.NewTicker(companyGroupsEvery)
	defer ticker.Stop()
	for {
		guard.Failed("company groups followed", groups.follow(ctx, false))
		select {
		case <-ticker.C:
		case <-groups.web.loops.over():
			return
		}
	}
}

// begin has the groups followed now, whatever the server says changed, and
// its answer closes once they are.
func (groups *companyGroups) begin() <-chan struct{} {
	done := make(chan struct{})
	guard.Go("company groups followed soon", func() {
		defer close(done)
		guard.Failed("company groups followed", groups.follow(groups.web.loops.ctx(), true))
	})
	return done
}

// soon has what a call just connected or disconnected done now, and waits a
// moment for it: past that it goes on by itself.
func (groups *companyGroups) soon(ctx context.Context) {
	select {
	case <-groups.begin():
	case <-time.After(soonWait):
	case <-ctx.Done():
	}
}

// follow brings the company groups the messenger keeps up to what the server
// says now: whole asks though nothing changed since the last one.
func (groups *companyGroups) follow(ctx context.Context, whole bool) error {
	groups.mu.Lock()
	defer groups.mu.Unlock()
	data := groups.web.service.Data()
	if data == nil || groups.web.checks.AccountsVersion == nil {
		return nil
	}
	if has, err := data.HasCompanyUsergroups(ctx); err != nil || !has {
		return err
	}
	// The messenger's own people count too: who is in the organization
	// decides which groups it sees and who of them is in each.
	version, err := groups.web.checks.AccountsVersion(ctx)
	if err != nil {
		return err
	}
	own, err := data.MembersVersion(ctx)
	if err != nil {
		return err
	}
	if version += "/" + own; !whole && version == groups.followed {
		return nil
	}
	groups.followed = ""
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return err
	}
	done := map[string]bool{}
	for _, workspace := range workspaces {
		if done[workspace.Org] {
			continue
		}
		done[workspace.Org] = true
		if err := groups.followIn(ctx, caller{data: data, workspace: workspace}, workspaces); err != nil {
			return err
		}
	}
	groups.followed = version
	return nil
}

// followIn does it for one organization; me is the messenger itself, in its
// first workspace.
func (groups *companyGroups) followIn(ctx context.Context, me caller, workspaces []store.Workspace) error {
	org := me.workspace.Org
	own, err := me.data.OwnAccounts(ctx, org)
	if err != nil {
		return err
	}
	among, err := groups.web.checks.CompanyGroupsAmong(ctx, own)
	if err != nil {
		return err
	}
	all, err := groups.web.checks.CompanyGroups(ctx)
	if err != nil {
		return err
	}
	was, err := me.data.CompanyUsergroups(ctx, org)
	if err != nil {
		return err
	}
	totals, shown, names := map[string]int{}, map[string]bool{}, map[string]bool{}
	for _, one := range among {
		shown[one.ID], names[one.ID] = true, true
	}
	for _, one := range was {
		names[one.Company] = true
	}
	mine := []companyGroup{}
	for _, one := range all {
		totals[one.ID] = one.Members
		// Those it sees, and those it keeps already.
		if names[one.ID] {
			mine = append(mine, one)
		}
	}
	if _, err := groups.web.keepCompanyGroups(ctx, me.data, org, mine, shown); err != nil {
		return err
	}
	for _, one := range was {
		if _, there := totals[one.Company]; there || one.Gone {
			continue
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.CompanyUsergroupGone(one.ID, groups.web.now()) }); err != nil {
			return err
		}
	}
	kept, err := me.data.CompanyUsergroups(ctx, org)
	if err != nil {
		return err
	}
	for _, group := range kept {
		at := slices.IndexFunc(was, func(one store.CompanyUsergroup) bool { return one.ID == group.ID })
		// Another name, or nobody of the organization in it any more: the
		// people who may call on it see so.
		if at >= 0 && group.On && (was[at].Name != group.Name || was[at].Shown != group.Shown) || at >= 0 && group.Gone && was[at].On {
			groups.web.tellGroupAgain(ctx, me, group.ID)
		}
		if group.Gone {
			continue
		}
		if err := groups.followOne(ctx, me, group, totals[group.Company], workspaces); err != nil {
			return err
		}
	}
	return nil
}

// followOne brings one group up to its list now: who left it is taken out of
// where it alone had them, who came is put where it is connected.
func (groups *companyGroups) followOne(ctx context.Context, me caller, group store.CompanyUsergroup, total int, workspaces []store.Workspace) error {
	links, err := me.data.GroupWorkspaces(ctx, me.workspace.Org, group.ID)
	if err != nil {
		return err
	}
	known, err := me.data.GroupAccounts(ctx, group.ID)
	if err != nil {
		return err
	}
	if !group.Shown && len(links) == 0 && len(known) == 0 {
		return nil // Nobody of the organization's, and connected nowhere.
	}
	came, left, err := groups.changes(ctx, group.Company, known, total)
	if err != nil {
		return err
	}
	for accounts := range slices.Chunk(came, groupListAtOnce) {
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.GroupAccountsCame(group.ID, accounts) }); err != nil {
			return err
		}
	}
	for accounts := range slices.Chunk(left, groupPeopleAtOnce) {
		if err := groups.peopleLeft(ctx, me, group, links, accounts, len(left) > groupPeopleAtOnce); err != nil {
			return err
		}
	}
	if len(left) > groupPeopleAtOnce {
		for _, link := range links {
			there := me
			there.workspace.ID = link.Workspace
			groups.web.sendToWorkspace(ctx, there, realtime.Event{"type": "workspace_changed"})
		}
	}
	for _, link := range links {
		at := slices.IndexFunc(workspaces, func(one store.Workspace) bool { return one.ID == link.Workspace })
		if at < 0 {
			continue
		}
		there := me
		there.workspace = workspaces[at]
		if link.State == "leaving" {
			err = groups.empty(ctx, there, group)
		} else if link.Required || link.State == "filling" {
			err = groups.fill(ctx, there, group, link)
		}
		if err != nil {
			return err
		}
	}
	changed, err := groups.usersFollow(ctx, me, group)
	if err != nil {
		return err
	}
	filled, err := groups.fillChannels(ctx, me, group)
	if err != nil {
		return err
	}
	if changed || filled || len(came)+len(left) > 0 {
		groups.web.companyGroupsChanged(ctx, me)
	}
	return nil
}

// changes are who came onto a group's list and who left it since it was
// last taken up. A list the same as it was is known without being read: as
// many are on it as were, and all who were still are.
func (groups *companyGroups) changes(ctx context.Context, company string, known []string, total int) (came, left []string, err error) {
	checks := groups.web.checks
	if len(known) == total {
		if total == 0 {
			return nil, nil, nil
		}
		still, err := checks.CompanyGroupsAmong(ctx, known)
		if err != nil {
			return nil, nil, err
		}
		if slices.ContainsFunc(still, func(one companyGroup) bool { return one.ID == company && one.Members == total }) {
			return nil, nil, nil
		}
	}
	was, now := map[string]bool{}, map[string]bool{}
	for _, id := range known {
		was[id] = true
	}
	for after := ""; ; {
		page, err := checks.Accounts(ctx, account.AccountsWanted{Groups: []string{company}, After: after, Most: account.MostAccounts})
		if err != nil {
			return nil, nil, err
		}
		for _, one := range page {
			now[one.UserID] = true
			if !was[one.UserID] {
				came = append(came, one.UserID)
			}
		}
		if len(page) < account.MostAccounts {
			break
		}
		after = page[len(page)-1].After()
	}
	for _, id := range known {
		if now[id] {
			continue
		}
		// Someone whose address changed as the pages were read is on none of
		// them: nobody is taken out before they are asked about alone.
		in, err := checks.InCompanyGroups(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		if !slices.Contains(in, company) {
			left = append(left, id)
		}
	}
	return came, left, nil
}

// usersFollow makes a company group's users the organization's own people on
// its list, and says whether they changed.
func (groups *companyGroups) usersFollow(ctx context.Context, me caller, group store.CompanyUsergroup) (bool, error) {
	w, org := groups.web, me.workspace.Org
	came, left, err := me.data.GroupUsersDiffer(ctx, org, group.ID, groupListAtOnce)
	if err != nil || len(came)+len(left) == 0 {
		return false, err
	}
	before, err := me.data.Usergroup(ctx, org, group.ID)
	if err != nil {
		return false, err
	}
	for len(came)+len(left) > 0 {
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.ChangeGroupUsers(group.ID, came, left, w.now()) }); err != nil {
			return true, err
		}
		if came, left, err = me.data.GroupUsersDiffer(ctx, org, group.ID, groupListAtOnce); err != nil {
			return true, err
		}
	}
	now, err := me.data.Usergroup(ctx, org, group.ID)
	if err != nil {
		return true, err
	}
	if err := w.keepToGroups(ctx, me, group.ID, without(before.Users, now.Users)); err != nil {
		return true, err
	}
	if before.DisabledAt != 0 {
		return true, nil
	}
	// Grown past what one may call on, it is called on no more, as Slack's.
	if len(now.Users) > mostMentioned {
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.EnableUsergroup(now, false, w.now()) }); err != nil {
			return true, err
		}
		w.tellGroupAgain(ctx, me, group.ID)
		return true, nil
	}
	w.tellGroup(ctx, me, now, false)
	w.tellMembersChanged(ctx, me, before, now, without(now.Users, before.Users))
	return true, nil
}

// rest leaves the file to others for as long as a write had it.
func (groups *companyGroups) rest(ctx context.Context, since time.Time) {
	select {
	case <-ctx.Done():
	case <-time.After(min(time.Since(since), time.Second/4)):
	}
}
