package appturns

import (
	"cmp"
	"slices"
	"time"
)

// Next answers whose turn it is where a server keeps apps' actions running
// and has places for only so many of them: of those that wait, each with the
// moment it may begin from, as many as there are free places, the earliest
// first. One that ran its hour may begin again from the moment it ended, and
// so comes behind each that waited by then: none keeps its place from the
// rest, and with a place for each, none waits. The page plugins' and the app
// platform's go by it alike.
func Next[Key cmp.Ordered](due map[Key]time.Time, now time.Time, free int) []Key {
	line := []Key{}
	for key, from := range due {
		if !now.Before(from) {
			line = append(line, key)
		}
	}
	slices.SortFunc(line, func(one, other Key) int {
		return cmp.Or(due[one].Compare(due[other]), cmp.Compare(one, other))
	})
	return line[:min(max(free, 0), len(line))]
}
