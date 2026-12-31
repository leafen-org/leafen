// Package directions reads the words of a name or a request for where they say
// to go: a link, an address of mail, a domain, however it is written.
package directions

import (
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
)

// What someone else wrote reaches an agent by a name as by a page: a channel's
// topic, a column, a file. An ordinary name tells it nothing to do, and a list
// of them isn't counted as reading what came from outside, or every list would
// be asked about. One that could hold a direction whole is: it says where to
// go, or it is as long as a message, or has lines.

// longestName is how much a name has that is one, in letters.
const longestName = 120

// In says whether a name, or what is said beside one, may tell its reader to do
// something.
func In(name string) bool {
	name = strings.TrimSpace(name)
	return utf8.RuneCountInString(name) > longestName || strings.ContainsAny(name, "\n\r\v\f\u0085\u2028\u2029") || len(Places(name)) > 0
}

// Places are the hosts words say to go to or write to: a link's, an address of
// mail, a domain or an IP address alone, and one written so that a machine
// doesn't see it and a reader does ("evil[.]com", "evil dot com", "evil .
// com", "evil닷컴", encoded however many times, in wide letters, with letters no
// one sees among them or an end in letters that only look like its own). In
// small letters, each once.
func Places(words string) []string {
	places, known := []string{}, map[string]bool{"": true}
	add := func(host string) {
		if host = strings.ToLower(host); !known[host] {
			places, known[host] = append(places, host), true
		}
	}
	plain := strings.TrimSpace(writtenPlainly(words))
	linkedHosts(plain, add)
	for _, found := range dottedNumbers.FindAllString(plain, -1) {
		if address, err := netip.ParseAddr(found); err == nil {
			add(address.String())
		}
	}
	for _, found := range numbersInBrackets.FindAllStringSubmatch(plain, -1) {
		if address, err := netip.ParseAddr(found[1]); err == nil {
			add(address.String())
		}
	}
	if strings.Contains(plain, ":") {
		for _, found := range strings.FieldsFunc(plain, notOfIPv6) {
			if strings.Count(found, ":") > 1 {
				add(bareIPv6(found))
			}
		}
	}
	for _, found := range spacedDomain.FindAllStringSubmatch(plain, -1) {
		// One with no space in it is among the dotted words, read as far as it goes ("evil.co.kr").
		if whole := found[0][:strings.LastIndex(found[0], found[2])+len(found[2])]; strings.Contains(whole, " ") {
			add(found[1] + "." + strings.Join(strings.Fields(found[2]), ""))
		}
	}
	for _, at := range dottedWords.FindAllStringIndex(plain, -1) {
		domain, whole := domainIn(plain[at[0]:at[1]], plain[:at[0]], plain[at[1]:])
		add(whole)
		add(domain)
	}
	return places
}

// Links are the hosts of the links among words alone, as Places tells them.
func Links(words string) []string {
	hosts := []string{}
	linkedHosts(writtenPlainly(words), func(host string) {
		if host != "" {
			hosts = append(hosts, strings.ToLower(host))
		}
	})
	return hosts
}

var (
	dottedNumbers = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)

	numbersInBrackets = regexp.MustCompile(`(?i)\[([0-9a-f:.]*:[0-9a-f:.]*)\]`)
	// A space beside the dot, or among the letters after it: only of domains
	// everyone knows, in small letters or large ones, as a sentence's end is
	// followed by a word that begins with one large letter.
	spacedDomain = regexp.MustCompile(`([A-Za-z0-9-]*[A-Za-z][A-Za-z0-9-]*)\s*\.\s*(c\s*o\s*m|n\s*e\s*t|o\s*r\s*g|i\s*o|c\s*o|k\s*r|j\s*p|c\s*n|r\s*u|b\s*i\s*z|x\s*y\s*z|i\s*n\s*f\s*o|C\s*O\s*M|O\s*R\s*G)(?:[^A-Za-z0-9]|$)`)
	dottedWords  = regexp.MustCompile(`[\p{L}\p{N}_-]+(?:\.[\p{L}\p{N}_-]+)+`)
)

// everyonesDomains are those a word in the middle of a dotted one is taken for:
// what stands after another is a file's kind or a sentence more often.
var everyonesDomains = []string{"com", "net", "org", "io", "co", "kr", "jp", "cn", "ru", "biz", "xyz", "info"}

// filesKinds are the ends of files' names that are domains' as well.
var filesKinds = []string{"zip", "md", "mov", "py", "sh", "rs", "ps", "pl", "pub", "ai"}

// domainIn is the domain a dotted word is, "" for none, between what stands
// before it and after, which ends in no space. What follows a whole one is a
// sentence's beginning more often ("evil.com.Then"), but it may be the rest of a
// longer one, of whoever has the end of it: whole is the word as far as it is one
// ("ours.com.evil.xyz").
func domainIn(word, before, after string) (domain, whole string) {
	labels, first, ends, ending := strings.Split(word, "."), 0, 0, ""
	named := strings.HasSuffix(before, "@") || strings.HasSuffix(before, "/") || strings.HasPrefix(after, "/") || strings.HasPrefix(after, ":")
	for index := 1; index < len(labels); index++ {
		end, more := latinLooking(labels[index-1], labels[index]), ""
		// What follows it with no space, as a word's ending does in some languages.
		if at := strings.IndexFunc(end, func(letter rune) bool { return letter >= utf8.RuneSelf }); at > 0 {
			end, more = end[:at], end[at:]
		}
		end = strings.ToLower(end)
		last := index == len(labels)-1 || more != "" || labels[index+1] != "" && []rune(labels[index+1])[0] >= utf8.RuneSelf
		if !last && !slices.Contains(everyonesDomains, end) || !topLevel(end) {
			continue
		}
		// "evil.com.It goes on", and not "ours.com.It/x" or that alone, in letters of whatever size.
		if first != 0 && index == first+1 && len(end) == 2 && !goesOn(labels[index]) && !named && strings.HasPrefix(after, " ") {
			continue
		}
		label := labels[index-1]
		if !named && index == 1 && ends == 0 {
			// "3.AI", a thing's number in a list.
			if len(label) <= 2 && strings.Trim(label, "0123456789") == "" && !slices.Contains(everyonesDomains, end) {
				continue
			}
			// "photos.zip", a file's whole name.
			if more == "" && len(labels) == 2 && after == "" && slices.Contains(filesKinds, end) &&
				(!isASCII(label) || end != "ai" && len(strings.Fields(before)) <= 1) {
				continue
			}
		}
		ends, ending = index, end
		// "evil.co.kr", and not "evil.com.Then", a sentence after it.
		if first == 0 && (more != "" || index+1 == len(labels) || !goesOn(labels[index+1])) {
			first, domain = ends, strings.Join(labels[:ends], ".")+"."+ending
		}
	}
	if ends != first {
		whole = strings.Join(labels[:ends], ".") + "." + ending
	}
	if first == 0 {
		return whole, whole
	}
	return domain, whole
}

// goesOn says whether a label after a whole domain is that domain's end still,
// a country's: not a word that begins a sentence.
func goesOn(label string) bool {
	if at := strings.IndexFunc(label, func(letter rune) bool { return letter >= utf8.RuneSelf }); at > 0 {
		label = label[:at]
	}
	return len(label) == 2 && isASCII(label) && (label == strings.ToLower(label) || label == strings.ToUpper(label))
}

// bareIPv6 is the IPv6 address letters and numbers are with no brackets round
// them, "" for none: one that leads somewhere, as "a::b" is a name in a program
// more often.
func bareIPv6(written string) string {
	for _, one := range []string{written, strings.TrimRight(written, ".:")} {
		address, err := netip.ParseAddr(one)
		if err != nil || !address.Is6() {
			continue
		}
		for _, leads := range leadingIPv6 {
			if leads.Contains(address) {
				return address.String()
			}
		}
	}
	return ""
}

// notOfIPv6 says a letter ends what may be an IPv6 address, or a name in a
// program that looks like one.
func notOfIPv6(letter rune) bool {
	return letter != ':' && letter != '.' && (letter >= utf8.RuneSelf || !unicode.IsLetter(letter) && !unicode.IsDigit(letter))
}

// leadingIPv6 are the networks of IPv6 an address is reached in: everyone's,
// one's own, one cable's, this machine, and those that hold an IPv4 address.
var leadingIPv6 = []netip.Prefix{
	netip.MustParsePrefix("2000::/3"), netip.MustParsePrefix("fc00::/7"), netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("::1/128"), netip.MustParsePrefix("::ffff:0:0/96"), netip.MustParsePrefix("64:ff9b::/96"),
}

func isASCII(word string) bool {
	return strings.IndexFunc(word, func(letter rune) bool { return letter >= utf8.RuneSelf }) < 0
}

// topLevel says whether a label ends domains, one kept for examples or for a
// network of its own that is reached another way too.
func topLevel(label string) bool {
	if slices.Contains([]string{"test", "example", "invalid", "onion"}, label) {
		return true
	}
	if ascii, err := idna.Lookup.ToASCII(label); err == nil {
		label = ascii
	}
	suffix, known := publicsuffix.PublicSuffix("any." + label)
	return known && suffix != "" && len(label) > 1
}
