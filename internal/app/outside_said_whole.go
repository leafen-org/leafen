package app

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/directions"
	"leafen.org/leafen/internal/meant"
)

// A question before something goes outside is all its person has to go by, and
// their yes is to all it is about. Whoever wrote what the agent read may choose
// what stands beside a place in it, and how much of it: so where a thing goes
// and to whom is never cut nor counted, and a call with more of it than a person
// could be told isn't asked about but sent back, with nothing done.

// outsideSaidMost is how much of where one call goes a question says, in letters.
const outsideSaidMost = 4000

const errorCodeAskTooLong = "LEAFEN_ASK_TOO_LONG"

// refusesUntold is what the agent hears of such a call.
func refusesUntold() error {
	return refusedFor(http.StatusUnprocessableEntity, errorCodeAskTooLong, fmt.Sprintf("There is too much in this to ask your person about, so they "+
		"weren't asked and nothing was done: a question says all of where something goes and to whom, in at most %d letters. Do it in smaller parts, "+
		"each to fewer people and places and with only the fields it needs, or have your person do it themselves.", outsideSaidMost))
}

// untold refuses to ask about lines too long to be told; nil to ask.
func untold(lines ...string) error {
	letters := 0
	for _, line := range lines {
		letters += utf8.RuneCountInString(line)
	}
	if letters > outsideSaidMost {
		return refusesUntold()
	}
	return nil
}

// saidWhole is text on one line with nothing a person would see left out.
func saidWhole(text string) string { return meant.OneLine(text, math.MaxInt) }

// saidButPlaces is text on one line, cut past so many letters, and then every
// place the rest leads to: a long letter needn't be read whole, but for those.
func saidButPlaces(text string, most int) string {
	whole := saidWhole(text)
	if utf8.RuneCountInString(whole) <= most {
		return whole
	}
	shown := meant.OneLine(whole, most)
	left := slices.DeleteFunc(directions.Written(whole), func(place string) bool { return strings.Contains(shown, place) })
	if len(left) == 0 {
		return shown
	}
	return shown + " (" + strings.Join(left, ", ") + ")"
}

// addressesSaid are addresses as a question says them: each whole, where that
// is no longer than so many letters, and else every place they are at, with how
// many are there.
func addressesSaid(addresses []string, most int) string {
	said := make([]string, len(addresses))
	for index, address := range addresses {
		said[index] = saidWhole(address)
	}
	if whole := strings.Join(said, ", "); utf8.RuneCountInString(whole) <= most {
		return whole
	}
	places, there := []string{}, map[string][]string{}
	for _, address := range said {
		place := addressPlace(address)
		if there[place] == nil {
			places = append(places, place)
		}
		there[place] = append(there[place], address)
	}
	slices.Sort(places)
	for index, place := range places {
		if at := there[place]; len(at) > 1 || utf8.RuneCountInString(at[0]) > addressAloneMost {
			places[index] = fmt.Sprintf("%s (%d)", place, len(at))
		} else {
			places[index] = at[0]
		}
	}
	return strings.Join(places, ", ")
}

// addressAloneMost is how long the only address at a place is that is said whole.
const addressAloneMost = 200

// addressPlace is where an address is: its host with the first folder in it, as
// one host keeps many people's; the address itself where that can't be read.
func addressPlace(address string) string {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" {
		return address
	}
	if first, _, deeper := strings.Cut(strings.TrimPrefix(parsed.EscapedPath(), "/"), "/"); deeper && first != "" {
		return parsed.Host + "/" + first
	}
	return parsed.Host
}

// meantCounts says whether a question's lines only count some of whom they name.
func meantCounts(lines []meant.Line) bool { return slices.ContainsFunc(lines, meant.Line.Counts) }

// counts says whether what an action's question tells of what it changes does.
func (words mcpActionWords) counts() bool {
	return slices.ContainsFunc(words.Changes, func(change mcpActionChange) bool { return meantCounts(change.lines()) })
}
