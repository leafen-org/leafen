package app

import "strconv"

// fullYear is the year a date's written digits stand for, as every date read
// from text takes them (a CSV's cell, a text cell made a date): two digits
// from 61 are the last century's ("12/31/99" is 1999), those to 60 this one's
// ("12/31/60" is 2060); a year of more digits is as written. The screen reads
// a pasted cell, a date field and the import's preview by the same rule
// (web/src/lib/fullYear.ts).
func fullYear(written string) int {
	year, _ := strconv.Atoi(written)
	switch {
	case len(written) != 2:
		return year
	case year > 60:
		return 1900 + year
	}
	return 2000 + year
}
