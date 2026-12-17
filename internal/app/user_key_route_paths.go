package app

import (
	"strings"
	"unicode/utf8"
)

// userKeyPath is a route's path as a call's path is matched to it, as the
// route is written: {name} stands for one segment's value — at least one
// character, none a slash — and {name...} for the rest of the path, any
// characters but a line break, none too; a name is letters only, and
// anything else is matched as written. A rule keeps its path as these few
// parts rather than a compiled expression: some eight hundred rules are
// made as the server starts, and their expressions held 3.4 MB of the heap
// for as long as it ran.
type userKeyPath []userKeyPathPart

// userKeyPathPart is a word as written (text), or a value, or the rest of
// the path (rest).
type userKeyPathPart struct {
	text string
	rest bool
}

func newUserKeyPath(pattern string) userKeyPath {
	path := userKeyPath{}
	written := strings.Builder{}
	for pattern != "" {
		rest, length := userKeyPathValueAt(pattern)
		if length == 0 {
			written.WriteByte(pattern[0])
			pattern = pattern[1:]
			continue
		}
		if written.Len() > 0 {
			path = append(path, userKeyPathPart{text: written.String()})
			written.Reset()
		}
		path = append(path, userKeyPathPart{rest: rest})
		pattern = pattern[length:]
	}
	if written.Len() > 0 {
		path = append(path, userKeyPathPart{text: written.String()})
	}
	return path
}

// userKeyPathValueAt is how long the value a pattern starts with is
// written, {name} or {name...}, and whether it is the rest; 0 when it
// starts with none.
func userKeyPathValueAt(pattern string) (rest bool, length int) {
	if !strings.HasPrefix(pattern, "{") {
		return false, 0
	}
	end := 1
	for end < len(pattern) && ('A' <= pattern[end] && pattern[end] <= 'Z' || 'a' <= pattern[end] && pattern[end] <= 'z') {
		end++
	}
	switch {
	case end == 1:
		return false, 0
	case strings.HasPrefix(pattern[end:], "}"):
		return false, end + 1
	case strings.HasPrefix(pattern[end:], "...}"):
		return true, end + 4
	}
	return false, 0
}

// MatchString is whether a call's path is the route's.
func (path userKeyPath) MatchString(called string) bool {
	for index, part := range path {
		if part.text != "" {
			if !strings.HasPrefix(called, part.text) {
				return false
			}
			called = called[len(part.text):]
			continue
		}
		// A value takes characters up to the next slash, at least one; the
		// rest, up to a line break, any number.
		stop, least := byte('/'), 1
		if part.rest {
			stop, least = '\n', 0
		}
		end := strings.IndexByte(called, stop)
		if end < 0 {
			end = len(called)
		}
		after := path[index+1:]
		switch {
		case len(after) == 0:
			return end == len(called) && end >= least
		case !part.rest && strings.HasPrefix(after[0].text, "/"):
			// Only the whole segment is followed by a slash.
			return end >= least && after.MatchString(called[end:])
		}
		// Elsewhere it may end after any of its characters, the most tried
		// first, as long as the parts after it still match.
		cuts := make([]int, 0, 16)
		if part.rest {
			cuts = append(cuts, 0)
		}
		for at := 0; at < end; {
			_, width := utf8.DecodeRuneInString(called[at:end])
			at += width
			cuts = append(cuts, at)
		}
		for cut := len(cuts) - 1; cut >= 0; cut-- {
			if after.MatchString(called[cuts[cut]:]) {
				return true
			}
		}
		return false
	}
	return called == ""
}
