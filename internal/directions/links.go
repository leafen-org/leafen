package directions

import (
	"regexp"
	"strings"
)

var (
	linkBegins = regexp.MustCompile(`(?i):[/\\]{2}|\bhttps?:[/\\]*|\bmailto:[/\\]*`)
	linkHost   = regexp.MustCompile(`(?i)^(?:[^\s/\\?#:"'<>()\[\]]+|\[[0-9a-f:.]+\])`)
)

const spaces = " \t\n\f\r"

// linkedHosts are the hosts of the links and addresses of mail in words. What a
// link goes to stands after the last @ of its who and where: that is looked for
// once however many links begin within it, so words that are nothing else
// ("http:http:http:…") are read once as well.
func linkedHosts(words string, add func(host string)) {
	web, mail, name := linkWho{}, linkWho{}, -1
	for _, at := range linkBegins.FindAllStringIndex(words, -1) {
		from := at[1]
		if words[at[0]]|0x20 != 'm' {
			add(web.host(words, from))
			continue
		}
		// Whom at that host it is for may be written with what ends a host.
		if name < from {
			name = firstOf(words, from, spaces+"@?")
		}
		if name < len(words) && words[name] == '@' {
			from = name + 1
		}
		add(mail.host(words, from))
	}
}

// linkWho is the who and where of the links read last, none of which begins
// before the one read before it: till is where it ends, at is after its last @,
// and there is what stands there once that was told.
type linkWho struct {
	from, till, at int
	told           bool
	there          string
}

// host is the host of a link whose who and where begins there, "" where it was
// told before. A link with none after its @ goes nowhere, and what it names
// before that is told instead.
func (who *linkWho) host(words string, from int) string {
	if from == who.from {
		return ""
	}
	who.from = from
	if from >= who.till {
		who.till, who.told = firstOf(words, from, spaces+`/\?#`), false
		who.at = from + strings.LastIndexByte(words[from:who.till], '@') + 1
	}
	if from < who.at {
		if !who.told {
			who.told, who.there = true, linkHost.FindString(words[who.at:])
			if who.there != "" {
				return who.there
			}
		} else if who.there != "" {
			return ""
		}
	}
	return linkHost.FindString(words[from:])
}

// firstOf is where the first of some letters is in words from there on, their
// end where none is.
func firstOf(words string, from int, letters string) int {
	if at := strings.IndexAny(words[from:], letters); at >= 0 {
		return from + at
	}
	return len(words)
}
