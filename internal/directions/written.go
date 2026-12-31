package directions

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	writtenLink = regexp.MustCompile("(?i)[a-z][a-z0-9+.-]*:[/\\\\]{2}[^\\s<>\"'`]+")
	writtenMail = regexp.MustCompile("[^\\s<>()\\[\\],;:\"'`|=]+@[^\\s<>()\\[\\],;:\"'`|?]+")
	// What of an address goes on after the end of its host's name.
	writtenRest = regexp.MustCompile("^[/\\\\?#:][^\\s<>\"'`]*")
)

// hostsLookedFor is how many hosts that no link or address of mail has are
// looked for as they are written: more than any person is asked about at once,
// so that words that are nothing else don't take a reading of them all for each.
const hostsLookedFor = 1000

// Written are the places words say to go to or write to, each as far as it is
// written: a link and an address of mail whole, what stands after a domain with
// it, and a host alone where it is written so that only a reader sees it
// (Places). Each once, as they come; none is left out, so a person told these is
// told everywhere the words lead.
func Written(words string) []string {
	written, known, told := []string{}, map[string]bool{}, map[string]bool{}
	add := func(place string) {
		if known[place] {
			return
		}
		written, known[place] = append(written, place), true
		for _, host := range Places(place) {
			told[host] = true
		}
	}
	links := writtenLink.FindAllStringIndex(words, -1)
	for _, link := range links {
		add(words[link[0]:link[1]])
	}
	mails, within := []string{}, map[string]bool{}
	for _, at := range writtenMail.FindAllStringIndex(words, -1) {
		for len(links) > 0 && links[0][1] <= at[0] {
			links = links[1:]
		}
		mail := words[at[0]:at[1]]
		if len(links) > 0 && links[0][0] <= at[0] {
			within[mail] = true
		} else {
			mails = append(mails, mail)
		}
	}
	for _, mail := range mails {
		if !within[mail] {
			add(mail)
		}
	}
	small, looked := strings.ToLower(words), 0
	for _, host := range Places(words) {
		if told[host] {
			continue
		}
		place := host
		// Letters may be of another length in small, so where they differ the host stands alone.
		if len(small) == len(words) && looked < hostsLookedFor {
			looked++
			if at := strings.Index(small, host); at >= 0 {
				begins := len(strings.TrimRightFunc(words[:at], ofHosts))
				place = words[begins:at+len(host)] + writtenRest.FindString(words[at+len(host):])
			}
		}
		add(place)
	}
	return written
}

// ofHosts says whether a letter may stand in a host's name as it is written.
func ofHosts(letter rune) bool {
	return unicode.IsLetter(letter) || unicode.IsNumber(letter) || strings.ContainsRune("_.-", letter)
}
