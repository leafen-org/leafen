package platform

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/account"
)

// How many people installing a package asks again (asks_again.go), as the
// boxes of its review stand: which of them do it is worked out once, so the
// window says the number as each is ticked without asking the server.

// askedAgain is some of the people an install asks again, and what of the
// review's boxes does it: any of By, each the boxes that do it together, none
// of them for what the install opens whatever they tick.
type askedAgain struct {
	People int        `json:"people"`
	By     [][]string `json:"by"`
}

// The boxes of a review, as askedAgain names them: a part of the manifest or
// the links with other apps by its box's door, an action that can't be undone
// by its link, and the box of people with no account.
const (
	againLet, againOpen, againGuests = "let=", "open=", "guests"
)

// byInstall are the people an install asks again, by the boxes that do.
func (again *againCount) byInstall(pack Package, from source, language string) ([]askedAgain, error) {
	service, ctx := again.service, again.ctx
	boxes := service.boxesOf(ctx, pack, from, service.askedAsIn(ctx, pack, language))
	links, err := service.linksReviewed(ctx, pack, language)
	if err != nil {
		return nil, err
	}
	line := service.guestsLineOf(ctx, pack, from, language)
	ticks, gates, singles, alike := ticksOf(boxes, links, line)
	asks := func(ticked []string) ([]*lettings, error) {
		then, err := again.installed(pack, from, answersTicked(boxes, line, ticked))
		if err != nil {
			return nil, err
		}
		return again.by(then), nil
	}
	// More opened asks no one less: those asked with every box ticked are all there are.
	all, err := asks(ticks)
	if err = errors.Join(err, again.unread); err != nil || len(all) == 0 {
		return []askedAgain{}, err
	}
	fewest := map[*lettings][][]string{}
	look := func(some ...[]string) error {
		// None is told as none, not as nothing said.
		ticked := append([]string{}, slices.Compact(slices.Sorted(slices.Values(slices.Concat(some...))))...)
		if !slices.ContainsFunc(all, func(same *lettings) bool { return !anyWithin(fewest[same], ticked) }) {
			return nil
		}
		asked, err := asks(ticked)
		for _, same := range asked {
			fewest[same] = fewestOf(fewest[same], ticked)
		}
		return err
	}
	// Someone is asked by one thing more it does as them, or by one thing it
	// sees and one way out for that; where another app is told of it, by the
	// boxes of the apps it works with as well. So no three singles do together
	// what two of them don't.
	for _, open := range gates {
		err = errors.Join(err, look(open))
		for at, one := range singles {
			err = errors.Join(err, look(open, one))
			for _, other := range singles[at+1:] {
				err = errors.Join(err, look(open, one, other))
			}
		}
		if err != nil {
			return nil, err
		}
	}
	// A person may have let more than one of the apps: they are asked by whichever does it, and are one person.
	of := map[string][]string{}
	for at, same := range all {
		for _, person := range again.those(same) {
			of[person] = append(of[person], strconv.Itoa(at))
		}
	}
	groups, places := []askedAgain{}, map[string]int{}
	for _, person := range sortedKeys(of) {
		key := strings.Join(of[person], " ")
		if _, grouped := places[key]; !grouped {
			by := [][]string{}
			for at, same := range all {
				if slices.Contains(of[person], strconv.Itoa(at)) {
					for _, ticked := range alike.spread(fewest[same]) {
						by = fewestOf(by, ticked)
					}
				}
			}
			places[key], groups = len(groups), append(groups, askedAgain{By: by})
		}
		groups[places[key]].People++
	}
	return groups, again.unread
}

// alikeTicks are, by the first of them, the boxes of actions that can't be
// undone that one app runs of another: any of them lets the two work together.
type alikeTicks map[string][]string

// spread is every choice of boxes, with each of those alike in place of the first.
func (alike alikeTicks) spread(choices [][]string) [][]string {
	for _, first := range sortedKeys(alike) {
		for _, ticked := range slices.Clone(choices) {
			at := slices.Index(ticked, first)
			for _, other := range alike[first] {
				if at >= 0 {
					choices = append(choices, slices.Concat(ticked[:at], []string{other}, ticked[at+1:]))
				}
			}
		}
	}
	return choices
}

// ticksOf are the boxes of a review: all of them; each choice of those of the
// apps it works with, which stand before what it tells them and hears; and the
// others one by one, each with the one it is within, those alike by the first.
func ticksOf(boxes []askedBox, links []reviewedLink, line *guestsLine) (all []string, gates, singles [][]string, alike alikeTicks) {
	gates, alike = [][]string{{}}, alikeTicks{}
	for _, box := range boxes {
		tick := againLet + box.Door
		all = append(all, tick)
		if box.Door == "uses.apps" || box.Door == boxLinks {
			for _, open := range slices.Clone(gates) {
				gates = append(gates, slices.Concat(open, []string{tick}))
			}
			continue
		}
		single := []string{tick}
		if around, within := doorAround(box.Door); within && slices.ContainsFunc(boxes, func(each askedBox) bool { return each.Door == around.name }) {
			single = append(single, againLet+around.name)
		}
		singles = append(singles, single)
	}
	firsts := map[[2]string]string{}
	for _, each := range links {
		if !each.Asks {
			continue
		}
		tick, pair := againOpen+each.Ticks, [2]string{each.Caller.ID, each.Callee.ID}
		all = append(all, tick)
		if first, found := firsts[pair]; found {
			alike[first] = append(alike[first], tick)
			continue
		}
		firsts[pair], singles = tick, append(singles, []string{tick})
	}
	if line != nil {
		all, singles = append(all, againGuests), append(singles, []string{againGuests})
	}
	return all, gates, singles, alike
}

// anyWithin says that some of these choices ticks no box beside those ticked.
func anyWithin(choices [][]string, ticked []string) bool {
	return slices.ContainsFunc(choices, func(each []string) bool { return within(each, ticked) })
}

// fewestOf adds a choice of boxes to those that ask someone, none of them ticking all that another does.
func fewestOf(choices [][]string, ticked []string) [][]string {
	if anyWithin(choices, ticked) {
		return choices
	}
	return append(slices.DeleteFunc(choices, func(each []string) bool { return within(ticked, each) }), ticked)
}

func within(some, all []string) bool {
	return !slices.ContainsFunc(some, func(each string) bool { return !slices.Contains(all, each) })
}

// answersTicked are what an install says as its review's window sends it with these boxes ticked.
func answersTicked(boxes []askedBox, line *guestsLine, ticked []string) installAnswers {
	said := installAnswers{}
	for _, box := range boxes {
		switch on := slices.Contains(ticked, againLet+box.Door); {
		case on && box.Kind != boxSpare:
			said.let = append(said.let, box.Door)
		case !on && box.Door != boxLinks:
			said.closed = append(said.closed, box.Door)
		}
	}
	for _, each := range ticked {
		if link, final := strings.CutPrefix(each, againOpen); final {
			said.open = append(said.open, link)
		}
	}
	if line != nil {
		choice := line.No
		if slices.Contains(ticked, againGuests) {
			choice = line.Yes
		}
		said.guests = &guestsAllowed{Links: choice != guestsSaidOff, Address: choice == guestsSaidAddress}
	}
	said.withheld = shutBoxes(boxes, said.let)
	said.joined, said.cut = linkedApps(boxes, said.let)
	return said
}

// installed is a look as an install would leave it.
func (again *againCount) installed(pack Package, from source, said installAnswers) (outLook, error) {
	id := pack.Manifest.ID
	held, err := readLinks(again.ctx, again.service.records(), `caller_id = ? OR callee_id = ?`, id, id)
	if err != nil {
		return outLook{}, err
	}
	before, _ := again.service.app(pack.Manifest.Slug)
	next := &installed{whole: pack.Manifest, digest: pack.Digest, signedBy: pack.SignedBy, source: from}
	if before != nil {
		next.audience = before.audience
	}
	next.opened = said.opens(pack.Manifest, before)
	next.manifest = next.opened.lets(pack.Manifest)
	then, links := again.now.having(next), []link{}
	kept, _ := again.service.linksLeft(pack, held, said)
	others, err := again.now.links()
	for _, each := range append(slices.DeleteFunc(slices.Clone(others), func(each link) bool { return each.Caller == id || each.Callee == id }), kept...) {
		if each.On {
			links = append(links, each)
		}
	}
	if then = then.linked(false, links); said.guests != nil {
		then = then.taking(id, said.guests.Links)
	}
	return then, err
}

// installAsksAgain adds that line for an install, as a key's request for it
// opens the app: every box that starts empty left so.
func (service *Service) installAsksAgain(request *http.Request, pack Package, from source, language string, lines *[]string) error {
	ctx := request.Context()
	identity, _ := account.FromContext(ctx)
	said, refusal := installAnswered(request.URL.Query(), identity, pack)
	if refusal == nil {
		said, refusal = service.answeredFor(ctx, request.URL.Query(), identity, pack, from, said)
	}
	if refusal != nil {
		return *refusal
	}
	again := service.countsAgain(ctx)
	then, err := again.installed(pack, from, said)
	again.unread = errors.Join(again.unread, err)
	return again.sayTo(lines, again.count(then), language)
}
