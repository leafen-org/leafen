package app

import (
	"iter"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Which of a number's marks is its decimal mark, as the screen reads it
// (web/src/lib/decimalMark.ts). A point and a comma are each the decimal mark
// for some and part the thousands for others, so "1.234" is 1.234 or 1234 by
// who wrote it. Most numbers say it themselves: a mark that can't part
// thousands ("0.125", "3.14159", "1234,5") is the decimal mark, one that
// stands more than once in groups of three ("1.234.567") parts them. Only the
// rest are read the way the reader writes numbers.

const (
	decimalPoint = '.'
	decimalComma = ','
)

// numberMarks is how numbers written together read: as the reader writes
// them — with a decimal comma, the thousands parted by spaces rather than by
// points — and the decimal mark they agree on, zero where none shows one or
// they don't agree.
type numberMarks struct {
	decimalComma, spacedThousands bool
	settled                       rune
}

var (
	// numberWordPoint is a point right after a letter, which ends a shortened
	// word ("kr.500") and is no mark of the number after it.
	numberWordPoint = regexp.MustCompile(`(\p{L})\.`)
	numberStart     = regexp.MustCompile(`^-?([\d.,]*)([eE]-?\d)?`)
	numberTwoWays   = regexp.MustCompile(`^[1-9]\d{0,2}[.,]\d{3}$`)
	// Thousands parted by points, and by commas, the two digits between an
	// Indian lakh's too ("12,34,567").
	numberPointGroups = regexp.MustCompile(`^\d{1,3}(?:\.\d{3})+$`)
	numberCommaGroups = regexp.MustCompile(`^\d{1,3}(?:(?:,\d{3})*|(?:,\d{2})+),\d{3}$`)
	numberMarksSwap   = strings.NewReplacer(".", ",", ",", ".")
)

// languagesOfDecimalComma are the languages Leafen speaks that write numbers
// with a decimal comma, true where they part thousands with spaces ("1 234,5")
// and false where with points ("1.234,5"); the others write a point.
var languagesOfDecimalComma = map[string]bool{
	"az": false, "da": false, "de": false, "el": false, "es": false, "hr": false, "id": false, "it": false, "nl": false,
	"pt-BR": false, "ro": false, "sl": false, "sr": false, "tr": false, "vi": false,
	"af": true, "bg": true, "cs": true, "fi": true, "fr": true, "hu": true, "kk": true, "nb": true, "pl": true,
	"pt-PT": true, "ru": true, "sk": true, "sv": true, "uk": true, "uz": true,
}

// personNumberMarks is how a person writes numbers: as their account's number
// format says, else as their language does.
func personNumberMarks(app core.App, personID string) (numberMarks, error) {
	preferences, err := loadAccountDisplayPreferences(app, personID)
	if err != nil {
		return numberMarks{}, err
	}
	switch preferences.NumberFormat {
	case accountNumberFormatPoint:
		return numberMarks{}, nil
	case accountNumberFormatComma:
		return numberMarks{decimalComma: true}, nil
	}
	spaced, comma := languagesOfDecimalComma[personLanguageCode(app, personID, nil)]
	return numberMarks{decimalComma: comma, spacedThousands: spaced}, nil
}

// decimalMarkIn is the decimal mark a number's text shows by itself, its unit
// and its signs in it or not: zero where it has none ("1234"), where its
// marks fit either reading ("1.234") and where they fit neither ("1.2.3").
func decimalMarkIn(number string) rune {
	start := numberStart.FindStringSubmatch(ofWrittenNumber(numberWordPoint.ReplaceAllString(number, "$1")))
	// A point after the digits ends a sentence.
	digits := strings.TrimRight(start[1], ".,")
	last := strings.LastIndexAny(digits, ".,")
	if last < 0 {
		return 0
	}
	mark, other, groups, otherGroups := decimalPoint, decimalComma, numberPointGroups, numberCommaGroups
	if digits[last] == decimalComma {
		mark, other, groups, otherGroups = decimalComma, decimalPoint, numberCommaGroups, numberPointGroups
	}
	switch before := digits[:last]; {
	case strings.ContainsRune(before, other):
		if otherGroups.MatchString(before) {
			return mark
		}
		return 0
	case strings.ContainsRune(before, mark):
		if groups.MatchString(digits) && digits[0] != '0' {
			return other
		}
		return 0
	}
	if start[2] != "" || !numberTwoWays.MatchString(digits) {
		return mark
	}
	return 0
}

// in is the marks with the decimal mark the numbers agree on.
func (marks numberMarks) in(numbers iter.Seq[string]) numberMarks {
	marks.settled = 0
	for number := range numbers {
		mark := decimalMarkIn(number)
		if mark == 0 || mark == marks.settled {
			continue
		}
		if marks.settled != 0 {
			marks.settled = 0
			break
		}
		marks.settled = mark
	}
	return marks
}

// commaIsDecimal is whether a comma is a number's decimal mark: as its own
// text shows, else as those beside it do, else as the reader writes. For one
// who parts thousands with spaces a point is never theirs, so it is a decimal
// mark from another program.
func (marks numberMarks) commaIsDecimal(number string) bool {
	shown := decimalMarkIn(number)
	if shown == 0 {
		shown = marks.settled
	}
	if shown != 0 {
		return shown == decimalComma
	}
	return marks.decimalComma && (!marks.spacedThousands || !strings.ContainsRune(number, decimalPoint))
}
