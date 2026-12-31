package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/directions"
)

// Every place that sends outside asks for itself, in its own words, and one
// made later may forget to. So whatever an agent that read what came from
// outside asks to change goes by one door more: all its request says, in any
// field at any depth, is read for where it says to go (internal/directions),
// and one that names a place no route asks about by itself is asked about
// here. Which fields only stay as words is what is written down
// (outside_last_door_ways.go), and which a route asks about: any other, one no
// one has thought of yet too, is asked about.

var outsideSaysNamed = mcpWords{"이 주소나 사람이 적힌 요청입니다. 여기 있는 것이 그쪽으로 나갈 수 있습니다: %s", "The request names this address or person, where what is here may go: %s"}

// A question tells every place it is about: where there are more than a person
// can read through, no one is asked, and the request goes back.
const (
	placesAskedMost = 100
	placesSaidMost  = 8_000
)

var errTooManyPlaces = fmt.Errorf("%w: this names more addresses and people elsewhere than your person can be asked about at once. Send fewer at a time, or have your person do it in Leafen", errMCPToolInvalid)

// goesWhereNamed are the places a request names that nothing asks about where
// it goes: neither this server's own, nor a person's who works here.
func goesWhereNamed(app core.App, person string, way doorWay, words []requestWord) ([]outsideGoing, error) {
	goings, own, told, kinds := []outsideGoing{}, map[string]bool(nil), 0, kindsSaid(words)
	for _, word := range slices.Concat(pathWords(words), words) {
		if word.Field == "" || way.bytes && !strings.HasPrefix(word.Field, "?") && word.Field != pathWord || way.stays(kinds, word) || len(placesOutside(word.Value)) == 0 || opensAsJSON(word.Value) {
			continue
		}
		if own == nil {
			own = serverOwnAddresses(app)
		}
		shown, letters := []string{}, 0
		for _, written := range placesWritten(word.Value) {
			if here, err := placeIsHere(app, person, way.service, own, written); err != nil {
				return nil, err
			} else if !here {
				shown = append(shown, written)
				if letters += len(written); letters > placesSaidMost {
					return nil, errTooManyPlaces
				}
			}
		}
		if len(shown) == 0 {
			continue
		}
		// An address goes there with all that follows it, spaces in it too.
		value := strings.TrimSpace(word.Value)
		first := strings.Fields(value)[0]
		if strings.Contains(first, "://") || strings.HasPrefix(first, "//") {
			shown = []string{value}
		}
		// One place alone is told apart as the route that goes there tells it, so a yes to it is one yes.
		going := outsideGoing{Kind: outsideWeb, Places: []string{addressAsAsked(value)}, named: true}
		if len(first) < len(value) || len(hostsBeside(value)) > 0 {
			going.Places = []string{value}
		}
		if name, address, mail := strings.Cut(shown[0], "@"); mail && len(shown) == 1 && !strings.ContainsAny(name+address, "/@: ") {
			going = outsideGoing{Kind: outsideMail, Places: []string{strings.ToLower(shown[0])}}
		}
		if slices.ContainsFunc(goings, func(other outsideGoing) bool { return other.Kind == going.Kind && other.Places[0] == going.Places[0] }) {
			continue
		}
		said := strings.Join(shown, ", ")
		if told += len(said); told > placesSaidMost || len(goings) >= placesAskedMost {
			return nil, errTooManyPlaces
		}
		going.Says = mcpWords{fmt.Sprintf(outsideSaysNamed[0], said), fmt.Sprintf(outsideSaysNamed[1], said)}
		goings = append(goings, going)
	}
	return goings, nil
}

// pathWords are the parts of a request's path, each a word of its own.
const pathWord = ":path"

func pathWords(words []requestWord) []requestWord {
	parts := []requestWord{}
	for _, word := range words {
		if word.Field == "" {
			for _, part := range strings.Split(word.Value, "/") {
				parts = append(parts, requestWord{pathWord, part})
			}
		}
	}
	return parts
}

// placesWritten are the places in a value as they are written there: all of one
// that is a word alone, and each in more.
func placesWritten(value string) []string {
	value = strings.TrimSpace(value)
	if len(strings.Fields(value)) <= 1 {
		return []string{value}
	}
	written, known := []string{}, map[string]bool{}
	for _, word := range strings.Fields(value) {
		word = strings.Trim(word, `<>()[]{}"'“”‘’,;`)
		if places := directions.Places(word); len(places) > 0 {
			written = append(written, word)
			for _, place := range places {
				known[place] = true
			}
		}
	}
	for _, place := range directions.Places(value) {
		if !known[place] {
			written = append(written, place)
		}
	}
	slices.Sort(written)
	return slices.Compact(written)
}

// ownThing is how the tools name what is here: a thing's kind for a scheme, and
// its ID where an address has its host.
var ownThing = regexp.MustCompile(`(?i)\b(?:(?:collection|view|database|discussion|user|group|teamspace|agent|template|file-upload|notion-file-block)://|leafen://page/)[^\s"'<>()\[\]{},;]+`)

// placesOutside are the places in words but for what is here, named so.
func placesOutside(words string) []string {
	if !strings.Contains(words, "://") {
		return directions.Places(words)
	}
	return directions.Places(ownThing.ReplaceAllStringFunc(words, func(named string) string {
		if _, id, _ := strings.Cut(named, "://"); strings.ContainsAny(id, ".@:%\\") {
			return named
		}
		return " "
	}))
}

// placeIsHere says whether a place is this server, what is on it, or a person
// who works where the agent's person does: a member, not a guest. To a service
// beside the documents that is anyone of the company it belongs to
// (account.Account.Guest).
func placeIsHere(app core.App, person string, service bool, own map[string]bool, written string) (bool, error) {
	if len(placesOutside(written)) == 0 {
		return true, nil
	}
	if address, err := url.Parse(written); err == nil && address.Host != "" {
		if address.Scheme == "" {
			address.Scheme = "https"
		}
		return own[addressKey(address.Scheme+"://"+address.Host)] && hostsAreHere(own, hostsBeside(written)), nil
	}
	if strings.Contains(written, "@") {
		mail := strings.ToLower(strings.TrimPrefix(written, "mailto:"))
		if service {
			named, found, err := accountNamedByEmail(context.Background(), app, mail)
			if err != nil || !found || named == person {
				return found && err == nil, err
			}
			guests, err := guestsOfServer(context.Background(), app, []string{named})
			return !guests[named], err
		}
		works := false
		_, err := queryRow(app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{users}} [[one]] WHERE lower([[one]].[[email]]) = {:mail} AND ([[one]].[[id]] = {:person} OR EXISTS (
			SELECT 1 FROM {{leafen_workspace_memberships}} [[theirs]] JOIN {{leafen_workspace_memberships}} [[mine]] ON [[mine]].[[workspace_id]] = [[theirs]].[[workspace_id]]
			WHERE [[theirs]].[[user_id]] = [[one]].[[id]] AND [[mine]].[[user_id]] = {:person} AND [[theirs]].[[role]] != {:guest})))`).
			Bind(dbx.Params{"mail": mail, "person": person, "guest": workspaceRoleGuest}), &works)
		return works, err
	}
	return hostsAreHere(own, directions.Places(written)), nil
}

// hostsAreHere says whether hosts are all this server's.
func hostsAreHere(own map[string]bool, hosts []string) bool {
	for _, host := range hosts {
		if !slices.ContainsFunc(slices.Collect(maps.Keys(own)), func(address string) bool {
			ours, err := url.Parse(address)
			return err == nil && ours.Hostname() == host
		}) {
			return false
		}
	}
	return true
}

// hostsBeside are the hosts a link names besides its own: another link's within
// it, and any after what parts it from more ("https://ours.com/a,evil.com/b").
func hostsBeside(link string) []string {
	_, rest, _ := strings.Cut(link, "//")
	at := strings.IndexAny(rest, "/?#,;|")
	if at < 0 {
		return nil
	}
	hosts := directions.Links(rest[at:])
	if at = strings.IndexAny(rest, ",;|"); at >= 0 {
		hosts = append(hosts, directions.Places(rest[at:])...)
	}
	return hosts
}

// kindsSaid are the kinds of things a request says, each by its field.
func kindsSaid(words []requestWord) map[string]string {
	kinds := map[string]string{}
	for _, word := range words {
		if strings.HasSuffix(word.Field, "/type") {
			kinds[word.Field] = word.Value
		}
	}
	return kinds
}

// stays says whether what a field holds stays there as words, or is asked
// about by the route itself. kinds are the request's (kindsSaid).
func (way doorWay) stays(kinds map[string]string, word requestWord) bool {
	if word.Field == pathWord {
		return way.service || slices.Contains(way.asks, pathWord)
	}
	if strings.HasSuffix(word.Field, ":bytes") {
		return true
	}
	names := slices.DeleteFunc(strings.FieldsFunc(word.Field, func(letter rune) bool { return letter == '/' || letter == '?' }), func(part string) bool {
		_, err := strconv.Atoi(part)
		return err == nil
	})
	if len(names) > 1 && names[0] == "inTurn" {
		// A turn holds what a change of its own does.
		names = names[1:]
	}
	if at := strings.Join(names, "/") + "/"; slices.ContainsFunc(way.asks, func(asks string) bool { return strings.HasPrefix(at, asks+"/") }) {
		return true
	}
	name := ""
	if len(names) > 0 {
		name = strings.TrimSuffix(names[len(names)-1], ":name")
	}
	if pressed := name == "link" || name == "href"; bringin.Pressed[name] && (way.content || !pressed) || doorWords[name] || way.content && doorContentWords[name] {
		return true
	}
	if !way.content || name != "value" && name != "url" {
		return false
	}
	// A cell's value and a link among words are of a kind beside them.
	kind := kinds[word.Field[:strings.LastIndexByte(word.Field, '/')]+"/type"]
	return name == "value" && doorCells[kind] || name == "url" && kind == "link"
}

// heldAtLastDoor stops a request where it names a place no one asks about.
func heldAtLastDoor(event *core.RequestEvent, request *http.Request, turn *outsideTurn, way doorWay) (bool, error) {
	goings, err := requestGoesWhereNamed(event.App, request, turn.authority.owner(), way)
	if err != nil {
		return true, refusePlacesNamed(event, err)
	}
	return heldBeforeOutside(event, goings...)
}

// refusePlacesNamed answers a request whose places couldn't be asked about.
func refusePlacesNamed(event *core.RequestEvent, err error) error {
	if !errors.Is(err, errTooManyPlaces) {
		return refuseUserKeyUnchecked(event, err)
	}
	_, says, _ := strings.Cut(errTooManyPlaces.Error(), ": this ")
	return refuseUserKey(event, http.StatusForbidden, errorCodeMadeWayOutside, "This "+says+".")
}

// askingNoOne is where a handler that checked its request found nothing in
// it that can't be taken back — a hook's first secret, which only a second
// making ends, as the screen asks only for that one — so a key's call goes
// on without its person's yes, and nothing acted unasked; but for the places
// it names, which no question told of then (true once it is answered).
func askingNoOne(event *core.RequestEvent) (bool, error) {
	pending, ok := event.Request.Context().Value(userKeyPendingAskKey{}).(*userKeyPendingAsk)
	if !ok || pending.asked {
		return false, nil
	}
	pending.asked = true
	turn := outsideTurnOf(event.Request.Context())
	if way, changes := requestDoorWay(event.Request); turn != nil && changes {
		return heldAtLastDoor(event, withBody(event.Request, pending.body), turn, way)
	}
	return false, nil
}

// personAskedOf says whether the key's person is asked about the request by its
// rule, before it or where its handler acts, with the places it names in the
// question (sayPlacesNamed).
func personAskedOf(event *core.RequestEvent, key userKeyAuthority, rule userKeyRule, asks bool) (bool, error) {
	if !asks || rule.everyTime {
		return asks, nil
	}
	persons, _, err := mcpConnectionAsks(event.App, key.ConnectionID, mcpAskedKind(event.Request.Method+" "+rule.path))
	return persons, err
}

func requestGoesWhereNamed(app core.App, request *http.Request, person string, way doorWay) ([]outsideGoing, error) {
	words, _, err := requestWords(request)
	if err != nil {
		return nil, err
	}
	goings, err := goesWhereNamed(app, person, way, words)
	if err != nil || !way.readers {
		return goings, err
	}
	readers, err := goesToReadersNamed(app, person, words)
	return append(goings, readers...), err
}

// namedInQuestion are the places a request names that the question asked about
// it doesn't: a yes is to what is asked, and one that tells of no place is a
// yes to none. Only an agent's that read what came from outside.
func namedInQuestion(event *core.RequestEvent, authority mcpAuthority, body []byte) ([]outsideGoing, error) {
	way, changes := requestDoorWay(event.Request)
	if _, holds, err := outsideReadOf(event.App, authority.ConnectionID); err != nil || !holds || !changes {
		return nil, err
	}
	way.asks = way.tells
	goings, err := requestGoesWhereNamed(event.App, withBody(event.Request, body), authority.owner(), way)
	if pending, ok := event.Request.Context().Value(userKeyPendingAskKey{}).(*userKeyPendingAsk); ok {
		goings = append(goings, pending.goes...)
	}
	return goings, err
}

// sayGoesTo has the question asked about a request tell of these places too,
// which it doesn't name and what it does goes to by itself.
func sayGoesTo(event *core.RequestEvent, goings ...outsideGoing) {
	if pending, ok := event.Request.Context().Value(userKeyPendingAskKey{}).(*userKeyPendingAsk); ok {
		pending.goes = append(pending.goes, goings...)
	}
}

// withBody is a request whose handler read its body already.
func withBody(request *http.Request, body []byte) *http.Request {
	again := request.Clone(request.Context())
	again.Body = io.NopCloser(bytes.NewReader(body))
	return again
}

// tellsPlace says whether a question tells a place whole, not as part of
// another's name or address.
func tellsPlace(question, place string) bool {
	told, err := regexp.MatchString(`(^|[\s,(<"“‘'·:;])`+regexp.QuoteMeta(place)+`($|[\s,)>"”’'·;]|\p{Hangul}|\.(\s|$))`, question)
	return err == nil && told
}

// sayPlacesNamed adds them to it.
func sayPlacesNamed(ask personAsk, goings []outsideGoing) personAsk {
	for _, going := range goings {
		if !slices.ContainsFunc(going.Places, func(place string) bool { return tellsPlace(ask.Question, place) }) {
			ask.Question += "\n" + going.Says.in(ask.Language)
		}
	}
	return ask
}
