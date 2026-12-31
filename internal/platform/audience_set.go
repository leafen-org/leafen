package platform

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
)

// Choosing who may use an app (audience.go), as its administrator does: every
// account, guests too, or some — people one by one and the company's groups —,
// as they install it or at any time after.

// maxAudiencePeople is how many people one app is given to by name: more are a group's.
const maxAudiencePeople = 500

// audienceAsked is who an administrator, or their agent, says may use an app.
type audienceAsked struct {
	Everyone bool     `json:"everyone"`
	Guests   bool     `json:"guests"`
	Groups   []string `json:"groups"`
	People   []string `json:"people"`
}

// audienceRefusal is why what was said isn't who may use an app.
type audienceRefusal struct {
	status        int
	code, message string
}

func (refusal audienceRefusal) Error() string { return refusal.message }

// audienceSaid reads who may use an app: every account, its guests left out
// unless it says them too, or the people and the groups named — at least one,
// so that naming none never opens the app to everyone —, each one there is.
// kept are those the app is given to already, who may stay named though they
// are gone or a guest now, and still open it to nobody by that (has).
func (service *Service) audienceSaid(ctx context.Context, asked audienceAsked, kept audience) (audience, error) {
	some := len(asked.Groups)+len(asked.People) > 0
	if asked.Everyone == some || asked.Guests && !asked.Everyone || len(asked.People) > maxAudiencePeople {
		return audience{}, audienceRefusal{http.StatusBadRequest, "audience_invalid",
			`Who may use an app takes {"app": "app:<slug>", "everyone": true}, with "guests": true for the server's guests too, ` +
				`or {"app": "app:<slug>", "groups": ["…"], "people": ["…"]}, up to 500 people by their accounts' ids.`}
	}
	if asked.Everyone {
		return audience{Guests: asked.Guests}, nil
	}
	known, err := service.companyGroups(ctx)
	if err != nil {
		return audience{}, audienceRefusal{http.StatusInternalServerError, "audience_failed", "The company's groups couldn't be read."}
	}
	to := audience{}
	for _, group := range slices.Compact(slices.Sorted(slices.Values(asked.Groups))) {
		if !slices.ContainsFunc(known, func(each account.CompanyGroup) bool { return each.ID == group }) {
			return audience{}, audienceRefusal{http.StatusBadRequest, "group_unknown", "No company group " + group + "."}
		}
		to.Groups = append(to.Groups, group)
	}
	people := slices.Compact(slices.Sorted(slices.Values(asked.People)))
	found, err := service.accountsNamed(ctx, people)
	if err != nil {
		return audience{}, audienceRefusal{http.StatusInternalServerError, "audience_failed", "The server's accounts couldn't be read."}
	}
	for _, person := range people {
		who, there := found[person]
		if (!there || who.Guest) && !slices.Contains(kept.People, person) {
			return audience{}, audienceRefusal{http.StatusBadRequest, "person_unknown", "No account " + person + " but a guest's: guests are let in all together."}
		}
		to.People = append(to.People, person)
	}
	to.Some = len(to.People) > 0
	return to, nil
}

// accountsNamed are the accounts of these ids there are, by id.
func (service *Service) accountsNamed(ctx context.Context, ids []string) (map[string]account.Account, error) {
	named := map[string]account.Account{}
	for some := range slices.Chunk(ids, account.MostAccounts) {
		if service.checks.Accounts == nil {
			return named, errors.New("the server's accounts can't be read")
		}
		found, err := service.checks.Accounts(ctx, account.AccountsWanted{IDs: some, Most: account.MostAccounts})
		if err != nil {
			return named, err
		}
		for _, each := range found {
			named[each.UserID] = each
		}
	}
	return named, nil
}

// adminAudience sets who may use an installed app: an administrator does, or
// whoever manages it.
func (service *Service) adminAudience(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.manager(response, request)
	if !ok {
		return
	}
	asked := struct {
		App string `json:"app"`
		audienceAsked
	}{}
	if err := readJSON(request, &asked); err != nil {
		refuse(response, http.StatusBadRequest, "audience_invalid", `This takes {"app": "app:<slug>", "everyone": true}.`)
		return
	}
	held, ok := service.managed(response, request.Context(), asked.App, identity, dutyAudience)
	if !ok {
		return
	}
	slug := held.manifest.Slug
	to, err := service.audienceSaid(request.Context(), asked.audienceAsked, held.audience)
	if err == nil {
		err = service.audienceFound(request.Context(), identity.UserID, to, held.audience)
	}
	if refusal := (audienceRefusal{}); errors.As(err, &refusal) {
		refuse(response, refusal.status, refusal.code, refusal.message)
		return
	}
	if err := service.giveApp(request.Context(), slug, func(audience) audience { return to }, identity.UserID); errors.Is(err, errAppGone) {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
		return
	} else if err != nil {
		refuse(response, http.StatusInternalServerError, "audience_failed", "Who may use the app wasn't kept.")
		return
	}
	answer(response, map[string]any{"ok": true, "groups": append([]string{}, to.Groups...), "guests": to.Guests, "people": append([]string{}, to.People...)})
}

// giveApp changes who may use an installed app from who may now, and carries it out.
func (service *Service) giveApp(ctx context.Context, slug string, to func(now audience) audience, by string) error {
	before := audience{}
	app, err := service.change(slug, func(now *installed) (*installed, error) {
		if now == nil {
			return nil, errAppGone
		}
		next := *now
		before, next.audience = now.audience, to(now.audience)
		return &next, service.keepAudience(ctx, &next, before)
	})
	if err != nil {
		return err
	}
	service.notedAudience(ctx, by, before, app)
	// Its rooms let go of those it isn't given to any more, and its places
	// keep to who may use it now, behind the answer (tables.go).
	service.endTakenBack(ctx, app)
	// Given to others than its address was opened with, it isn't open by it.
	service.keepToLinks(ctx, app)
	opening := service.openings.Now()
	opening.Go("an app's places' members", func() { guarded("an app's places' members", func() { service.keepMembers(opening, app) }) })
	service.settleAsks(context.WithoutCancel(ctx), by)
	if by != "" && app.audience.kept() != before.kept() {
		service.didWithHanded(ctx, managedAs(app), didAudience, by, managedNote{})
	}
	return nil
}

// keepAudience writes whom an app is given to now, before being whom it was. Its
// address, opened with the app given to those, stays open where some of them
// only went: whoever is left was among them as the administrator opened it.
func (service *Service) keepAudience(ctx context.Context, app *installed, before audience) error {
	tx, err := service.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE apps SET audience = ? WHERE slug = ?`, app.audience.kept(), app.manifest.Slug); err != nil {
		return err
	}
	if app.audience.within(before) {
		if _, err := tx.ExecContext(ctx, `UPDATE guest_policy SET by_address = ? WHERE app_id = ? AND by_address = ?`,
			app.audience.mark(), app.manifest.ID, before.mark()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// within says an app kept to some is kept to no one but whom it was kept to
// before. One given to everyone and then to some is not: the administrator is
// asked of its address anew.
func (to audience) within(before audience) bool {
	among := func(some, all []string) bool {
		return !slices.ContainsFunc(some, func(each string) bool { return !slices.Contains(all, each) })
	}
	return to.narrowed() && before.narrowed() && among(to.People, before.People) && among(to.Groups, before.Groups)
}

// audienceView is who may use an app as the administration shows it.
type audienceView struct {
	// Of is "everyone" (every account but guests), "guests" (them too) or
	// "some": the people and the groups chosen.
	Of     string       `json:"of"`
	Groups []string     `json:"groups,omitempty"`
	People []chosenView `json:"people,omitempty"`
	// Nobody says that no one is left of those chosen: whoever opens the app is refused.
	Nobody bool `json:"nobody,omitempty"`
}

// chosenView is a person an app is given to.
type chosenView struct {
	UserID string `json:"userId"`
	Name   string `json:"name"`
	Email  string `json:"email"`
}

// audienceViewed is who may use an app, by the accounts and the groups there are now.
func (service *Service) audienceViewed(ctx context.Context, to audience) (audienceView, error) {
	switch {
	case to.Guests && !to.narrowed():
		return audienceView{Of: "guests"}, nil
	case !to.narrowed():
		return audienceView{Of: "everyone"}, nil
	}
	view := audienceView{Of: "some", Groups: to.Groups}
	found, err := service.accountsNamed(ctx, to.People)
	if err != nil {
		return view, err
	}
	for _, person := range to.People {
		if who, there := found[person]; there && !who.Guest {
			view.People = append(view.People, chosenView{UserID: person, Name: who.Name, Email: who.Email})
		}
	}
	slices.SortStableFunc(view.People, func(one, other chosenView) int {
		return strings.Compare(strings.ToLower(one.Name), strings.ToLower(other.Name))
	})
	if view.Nobody = len(view.People) == 0; view.Nobody && len(to.Groups) > 0 && service.checks.Accounts != nil {
		in, err := service.checks.Accounts(ctx, account.AccountsWanted{Groups: to.Groups, Most: 1})
		if err != nil {
			return view, err
		}
		view.Nobody = len(in) == 0
	}
	return view, nil
}

// audienceBefore is who may use an app as a window made before people were
// chosen reads it (appView.Audience): its groups, or for one given to people
// alone a group there isn't, so that it never says everyone.
func (to audience) audienceBefore() []string {
	if to.narrowed() && len(to.Groups) == 0 {
		return []string{"chosen-people"}
	}
	return to.Groups
}

// mostListedPeople is how many people the picker of who may use an app lists at once.
const mostListedPeople = 100

// adminPeople lists the accounts an app may be given to by name, guests left
// out, by the start of a name or an address: GET api/admin/people?find=.
func (service *Service) adminPeople(response http.ResponseWriter, request *http.Request) {
	if _, ok := service.administrator(response, request); !ok {
		return
	}
	if service.checks.Accounts == nil {
		refuse(response, http.StatusInternalServerError, "people_unread", "The server's accounts couldn't be read.")
		return
	}
	people, more := []chosenView{}, false
	wanted := account.AccountsWanted{Find: strings.TrimSpace(request.URL.Query().Get("find")), Most: 2 * mostListedPeople}
	for !more {
		found, err := service.checks.Accounts(request.Context(), wanted)
		if err != nil {
			refuse(response, http.StatusInternalServerError, "people_unread", "The server's accounts couldn't be read.")
			return
		}
		for _, each := range found {
			if each.Guest || each.Suspended {
				continue
			}
			if more = len(people) == mostListedPeople; more {
				break
			}
			people = append(people, chosenView{UserID: each.UserID, Name: each.Name, Email: each.Email})
		}
		if len(found) < wanted.Most {
			break
		}
		wanted.After = found[len(found)-1].After()
	}
	answer(response, map[string]any{"people": people, "more": more})
}

// dropFromAudiences takes a person whose account goes out of the apps given
// to them by name. One given to no one else is nobody's then, never everyone's.
func (service *Service) dropFromAudiences(ctx context.Context, userID string) error {
	unkept := error(nil)
	without := func(to audience) audience {
		to.People = slices.DeleteFunc(slices.Clone(to.People), func(each string) bool { return each == userID })
		return to
	}
	for _, app := range service.installedApps() {
		if !slices.Contains(app.audience.People, userID) {
			continue
		}
		if err := service.giveApp(ctx, app.manifest.Slug, without, ""); err != nil && !errors.Is(err, errAppGone) {
			unkept = errors.Join(unkept, err)
		}
	}
	rows, err := service.db.QueryContext(ctx, `SELECT slug, audience FROM removed_apps WHERE audience LIKE '%"people"%'`)
	if err != nil {
		return errors.Join(unkept, err)
	}
	left := map[string]audience{}
	for rows.Next() {
		slug, kept := "", ""
		if err := rows.Scan(&slug, &kept); err != nil {
			_ = rows.Close()
			return errors.Join(unkept, err)
		}
		if to := readAudience(kept); slices.Contains(to.People, userID) {
			left[slug] = without(to)
		}
	}
	unkept = errors.Join(unkept, rows.Err(), rows.Close())
	for slug, to := range left {
		_, err := service.db.ExecContext(ctx, `UPDATE removed_apps SET audience = ? WHERE slug = ?`, to.kept(), slug)
		unkept = errors.Join(unkept, err)
	}
	return unkept
}

// audienceInWords is who may use an app, a line each, as the question an
// administrator's agent puts to them says it.
func (service *Service) audienceInWords(ctx context.Context, to audience, language string) ([]string, error) {
	view, err := service.audienceViewed(ctx, to)
	if err != nil {
		return nil, err
	}
	switch view.Of {
	case "guests":
		return []string{worded{"Every account, guests too", "게스트까지 모든 계정"}.in(language)}, nil
	case "everyone":
		return []string{worded{"Every account but guests", "게스트를 뺀 모든 계정"}.in(language)}, nil
	}
	known, err := service.companyGroups(ctx)
	if err != nil {
		return nil, err
	}
	said, people, groups := []string{}, []string{}, []string{}
	for _, person := range view.People {
		people = append(people, personSaid(person))
	}
	for _, group := range known {
		if slices.Contains(to.Groups, group.ID) {
			groups = append(groups, oneLine(group.Name))
		}
	}
	if len(people) > 0 {
		said = append(said, listedIn(worded{"Only these people: %s", "이 사람만: %s"}.in(language), people)...)
	}
	if len(groups) > 0 {
		words := worded{"People in these groups: %s", "이 그룹의 사람만: %s"}
		if len(people) > 0 {
			words = worded{"And the people in these groups: %s", "그리고 이 그룹의 사람: %s"}
		}
		said = append(said, listedIn(words.in(language), groups)...)
	}
	if view.Nobody {
		said = append(said, worded{"No one now: nobody is left of those chosen", "지금은 아무도 못 씀 — 선택한 사람이 남아 있지 않음"}.in(language))
	}
	return said, nil
}

// personSaid is a person's name with their address, where they have both.
func personSaid(person chosenView) string {
	switch name := oneLine(person.Name); {
	case name == "":
		return person.Email
	case person.Email == "":
		return name
	default:
		return name + " (" + person.Email + ")"
	}
}
