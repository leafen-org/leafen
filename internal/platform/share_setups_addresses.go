package platform

import (
	"encoding/json"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/idna"

	"leafen.org/leafen/internal/outbound"
)

// How an address outside is found in what a setup brings, and told in what its
// app sends (share_setups_held.go). Whoever wrote the setup wrote the address
// so that it wouldn't be found, for all this knows: with a mark at its end that
// ends an address in someone's words, a space in it, no scheme, or the slashes
// the other way, as a browser takes them. So one found is told by how it
// begins, and all that begins as it does is shut with it.

var (
	schemeBegins = regexp.MustCompile(`(?i)(?:https?|wss?):[\\/]*`)
	schemeBefore = regexp.MustCompile(`(?i)(?:https?|wss?):[\\/]*$`)
	addressWhole = regexp.MustCompile(`(?is)^(https?|wss?)://([^/?#]*)([^?#]*)(?:\?([^#]*))?`)
	// endsAddress is where people's words, or HTML's, end one.
	endsAddress = regexp.MustCompile("[\\s\"'<>\\\\^`{|}]")
	mailPattern = regexp.MustCompile(`([\p{L}\p{N}._%+'\-]*)@(\[[^\s\]]*\]|[^\s<>()\[\]:;@\\,"'?/&=]+)`)
)

const mailScheme = "mailto"

// sentTo is an address as two of one place compare: its host as the network
// names it, its path with nothing in it to walk by, and what it asks after
// that: one host has the webhooks of many. A mail address's is its whole self.
type sentTo struct {
	scheme, host, path string
	asks               url.Values
	// written is its path and what it asks, as it is written.
	written string
}

func sentToURL(address *url.URL) sentTo {
	scheme, host, port := strings.ToLower(address.Scheme), strings.TrimSuffix(strings.ToLower(address.Hostname()), "."), address.Port()
	scheme = strings.Replace(scheme, "ws", "http", 1)
	if named, err := idna.Lookup.ToASCII(host); err == nil {
		host = named
	}
	if port != "" && !(scheme == "https" && port == "443" || scheme == "http" && port == "80") {
		host += ":" + port
	}
	at := sentTo{scheme: scheme, host: host, path: path.Clean("/" + address.Path), asks: address.Query()}
	at.written = at.path
	if address.RawQuery != "" {
		at.written += "?" + address.RawQuery
	}
	return at
}

// sentToText reads an address as a browser does, which reads more as one than a call takes.
func sentToText(address string) (sentTo, bool) {
	parts := addressWhole.FindStringSubmatch(address)
	if parts == nil {
		return sentTo{scheme: mailScheme, host: strings.ToLower(address)}, strings.Contains(address, "@")
	}
	unescaped := func(text string) string {
		if read, err := url.PathUnescape(text); err == nil {
			return read
		}
		return text
	}
	host := unescaped(parts[2][strings.LastIndex(parts[2], "@")+1:])
	return sentToURL(&url.URL{Scheme: parts[1], Host: host, Path: unescaped(parts[3]), RawQuery: parts[4]}), host != ""
}

// covers says whether what is sent to an address goes to this place, or below
// it: with all this one asks, and more. A host may be any under a domain ("*.").
func (at sentTo) covers(to sentTo) bool {
	if at.scheme != to.scheme || !outbound.HostMatches(at.host, to.host) || at.path != to.path && at.path != "/" && !strings.HasPrefix(to.path, at.path+"/") {
		return false
	}
	for name, values := range at.asks {
		for _, value := range values {
			if !slices.Contains(to.asks[name], value) {
				return false
			}
		}
	}
	return true
}

// holds is covers for one a setup brought: what is sent is held by it too where
// it begins as this does, as an address does whose end wasn't told as its own.
// Of a mail address it is the end that says whose it is.
func (at sentTo) holds(to sentTo) bool {
	if at.scheme == mailScheme {
		return to.scheme == mailScheme && strings.HasSuffix(to.host, at.host)
	}
	return at.covers(to) || at.scheme == to.scheme && at.host == to.host && strings.HasPrefix(to.written, at.written)
}

// reachedOutside is where an app may send: at these, anywhere, or to any mail address.
type reachedOutside struct {
	at       []sentTo
	anywhere bool
	mails    bool
}

// more says whether an address is one the app could send to, and says more
// than where it is let reach: that much its administrator read.
func (reached reachedOutside) more(to sentTo) bool {
	return !slices.ContainsFunc(reached.at, func(at sentTo) bool { return to.covers(at) }) &&
		(reached.anywhere || slices.ContainsFunc(reached.at, func(at sentTo) bool { return at.covers(to) }))
}

// addressesIn are the addresses in what a setup brings that its app could send to.
func (reached reachedOutside) addressesIn(data json.RawMessage) []string {
	// One with no scheme is one all the same, at a host the app reaches.
	bare := []*regexp.Regexp{}
	for _, at := range reached.at {
		host := strings.Replace(regexp.QuoteMeta(at.host), `\*`, `[\p{L}\p{N}_\-]+`, 1)
		bare = append(bare, regexp.MustCompile(`(?i)(?:^|[^.@\p{L}\p{N}\-/\\]|(?:^|[^:\\/])[\\/]{2,})(`+host+`[/\\?][^\s]*)`))
	}
	found, seen := []string{}, map[string]bool{}
	keep := func(address string) {
		if !seen[address] {
			seen[address], found = true, append(found, address)
		}
	}
	// It is kept as people's words would end it, and whole where that says no more than the place,
	// but in a text that is JSON of its own: the words in that are looked in by themselves.
	inJSON := false
	either := func(scheme, body string) {
		short := body
		if end := endsAddress.FindStringIndex(short); end != nil {
			short = short[:end[0]]
		}
		short = strings.TrimRight(short, ".,;:!?)]")
		place, asks, asked := strings.Cut(strings.TrimSpace(body), "?")
		if place = strings.ReplaceAll(place, `\`, "/"); asked {
			place += "?" + asks
		}
		ways := []string{short, place}
		if inJSON {
			ways = ways[:1]
		}
		for _, each := range ways {
			address := scheme + "://" + each
			if to, read := sentToText(address); read && reached.more(to) {
				keep(address)
				return
			}
		}
	}
	look := func(text string) {
		for _, at := range schemeBegins.FindAllStringIndex(text, -1) {
			scheme, _, _ := strings.Cut(text[at[0]:at[1]], ":")
			body := text[at[1]:]
			// A text that begins with one may be it, whole; in others it ends with the word.
			if at[0] > 0 {
				body = untilSpace(body)
			}
			either(scheme, body)
		}
		for index, at := range reached.at {
			for _, match := range bare[index].FindAllStringSubmatchIndex(text, -1) {
				if !schemeBefore.MatchString(text[:match[2]]) {
					either(at.scheme, text[match[2]:match[3]])
				}
			}
		}
	}
	for _, text := range wordsOf(data) {
		before := len(found)
		inJSON = readsAsJSON(text)
		if look(strings.TrimSpace(text)); len(found) == before && strings.ContainsAny(text, "\t\r\n") {
			// A browser reads one past the ends of lines in it.
			look(strings.TrimSpace(strings.NewReplacer("\t", "", "\r", "", "\n", "").Replace(text)))
		}
		if !reached.mails {
			continue
		}
		for _, match := range mailPattern.FindAllStringSubmatchIndex(text, -1) {
			domain := strings.TrimRight(text[match[4]:match[5]], ".!")
			// What stands before the @ with no space is of its name, whatever letters it has.
			named := match[2] < match[3] || match[0] > 0 && strings.TrimSpace(text[match[0]-1:match[0]]) != ""
			if domain != "" && named {
				keep(text[match[2]:match[4]] + domain)
			}
		}
	}
	return found
}

func untilSpace(text string) string {
	if at := strings.IndexAny(text, " \t\r\n\u00a0\u3000"); at >= 0 {
		return text[:at]
	}
	return text
}

// wordsOf are the words in a JSON value, its keys too, and those of a text
// that is JSON of its own.
func wordsOf(raw json.RawMessage) (words []string) {
	value := any(nil)
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	var read func(any)
	read = func(value any) {
		switch value := value.(type) {
		case string:
			words = append(words, value)
			if readsAsJSON(value) {
				words = append(words, wordsOf(json.RawMessage(value))...)
			}
		case []any:
			for _, each := range value {
				read(each)
			}
		case map[string]any:
			for key, each := range value {
				words = append(words, key)
				read(each)
			}
		}
	}
	read(value)
	slices.Sort(words)
	return words
}
