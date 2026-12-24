package app

import "unicode/utf8"

// A page's search entry holds its first maxWorkspaceSearchBodyRunes
// characters, a line break between its parts counted: a longer page is found
// by those and marked partial, as a document whose words don't all fit is,
// and the search window says so. Refused whole, a page of 33 million
// characters had its entry fail each time and was read again every half
// minute while it waited, and its entry made whole before it was refused took
// a server of 512 MiB past its memory as the server started (2026-12-22).

// searchBodyRead counts a page's parts as they are read, so that those past
// what its entry holds aren't read at all.
type searchBodyRead struct{ runes int }

// full adds a part and says whether the body has reached what an entry holds.
func (read *searchBodyRead) full(part string) bool {
	read.runes += utf8.RuneCountInString(part) + 1
	return read.runes > maxWorkspaceSearchBodyRunes
}

// fitSearchBody keeps the parts that fit what an entry holds, the beginning
// of the one that doesn't, and none after it; partial notes a body cut.
func fitSearchBody(parts []string, partial *bool) []string {
	left := maxWorkspaceSearchBodyRunes
	for index, part := range parts {
		if index > 0 {
			left--
		}
		runes := utf8.RuneCountInString(part)
		if runes <= left {
			left -= runes
			continue
		}
		*partial = true
		if left <= 0 {
			return parts[:index]
		}
		parts[index] = string([]rune(part)[:left])
		return parts[:index+1]
	}
	return parts
}
