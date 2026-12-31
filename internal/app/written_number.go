package app

import (
	"iter"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// writtenNumberStart is the number a text of digits, points, minus signs and
// the letter e starts with, as JavaScript's parseFloat reads one.
var writtenNumberStart = regexp.MustCompile(`^-?(?:\d+\.?\d*|\.\d+)(?:[eE]-?\d+)?`)

var writtenNumberDashes = strings.NewReplacer("−", "-", "–", "-")

var (
	writtenNumberGrouped   = regexp.MustCompile(`^\d{1,3}(?:\.\d{3})+$|^\d{1,3}(?:,\d{3})+$`)
	writtenNumberFewDigits = regexp.MustCompile(`^\d{1,2}$`)
	writtenNumberDigits    = regexp.MustCompile(`^\d*$`)
)

// writtenNumber reads the number a person's words hold as a number cell reads
// what is typed or pasted into it (web/src/lib/writtenNumber.ts), where a text
// property becomes a number and an automation sets one to words. Nobody's own
// marks are known there, so every comma but one before one or two last digits
// parts thousands.
func writtenNumber(text string) (float64, bool) {
	return readWrittenNumber(text, func(string) bool { return false })
}

// read is writtenNumber for words whose marks are known.
func (marks numberMarks) read(text string) (float64, bool) {
	return readWrittenNumber(text, marks.commaIsDecimal)
}

// writtenNumberTexts are the texts of the numbers in a person's words, their
// digits in any script (asciiDigitsText): one, or two with a slash between
// them, a slash otherwise left out; none without a digit.
func writtenNumberTexts(text string) iter.Seq[string] {
	text = writtenNumberDashes.Replace(asciiDigitsText(text))
	return func(yield func(string) bool) {
		if !strings.ContainsAny(text, "0123456789") {
			return
		}
		top, bottom, two := strings.Cut(text, "/")
		if two && !strings.Contains(bottom, "/") {
			_ = yield(top) && yield(bottom)
			return
		}
		yield(strings.ReplaceAll(text, "/", ""))
	}
}

// readWrittenNumber reads one number's text (oneWrittenNumber), or two with a
// slash between them, the first over the second ("1/2" 0.5, "1,000/4" 250,
// "1/0" no number), a slash otherwise left out ("1/2/4" 124). Where
// commaIsDecimal says so of a number's text its point and its comma swap
// roles first ("1.234,5" 1234.5, "1,234" 1.234). Words with no number in them
// are none.
func readWrittenNumber(text string, commaIsDecimal func(string) bool) (float64, bool) {
	texts := slices.Collect(writtenNumberTexts(text))
	if len(texts) == 2 {
		over, overRead := oneWrittenNumber(texts[0], commaIsDecimal)
		under, underRead := oneWrittenNumber(texts[1], commaIsDecimal)
		if overRead && underRead {
			return finiteWrittenNumber(over / under)
		}
	}
	return oneWrittenNumber(strings.Join(texts, ""), commaIsDecimal)
}

// ofWrittenNumber is a text's digits, points, commas, minus signs and letters
// e.
func ofWrittenNumber(text string) string {
	return strings.Map(func(character rune) rune {
		if character >= '0' && character <= '9' || strings.ContainsRune(".,-eE", character) {
			return character
		}
		return -1
	}, text)
}

// oneWrittenNumber keeps what is of a number in a text (ofWrittenNumber) and
// reads the number it starts with (writtenNumberText): "12 apples" 12,
// "abc 12" 12, "-0.5kg" -0.5, "₩1,200" 1200, "12,5" 12.5, "1 000" 1000,
// "1.2.3" 1.2, "1e3" 1000, "5+5+1" 551, "1-2+3" 1, "a@b.c 4" 0.4, while
// "page 1", a web address or a file's name keep an e or a point before their
// digits and are no number.
func oneWrittenNumber(text string, commaIsDecimal func(string) bool) (float64, bool) {
	kept := ofWrittenNumber(text)
	if commaIsDecimal(text) {
		kept = numberMarksSwap.Replace(kept)
	}
	written, ok := writtenNumberText(kept)
	if !ok {
		return 0, false
	}
	number, err := strconv.ParseFloat(writtenNumberStart.FindString(written), 64)
	if err != nil {
		return 0, false
	}
	return finiteWrittenNumber(number)
}

// writtenNumberText is a number's text with a point for its decimal mark and
// no thousands marks; false for none. A comma is the decimal mark before its
// last one or two digits, the whole number before it digits alone or grouped
// in threes by points or by commas ("1,234,56" 1234.56), or before more
// digits after a whole number grouped by points ("1.234,567" 1234.567);
// before one or two digits after a whole number grouped otherwise it is no
// number ("12,3456,78"); any other comma is a thousands mark left out
// ("1,234" 1234).
func writtenNumberText(text string) (string, bool) {
	sign := ""
	if strings.HasPrefix(text, "-") {
		sign, text = "-", text[1:]
	}
	if comma := strings.LastIndex(text, ","); comma >= 0 {
		whole, fraction := text[:comma], text[comma+1:]
		grouped := writtenNumberInThrees(whole)
		decimal := sign + strings.NewReplacer(".", "", ",", "").Replace(whole) + "." + fraction
		if writtenNumberFewDigits.MatchString(fraction) {
			return decimal, grouped
		}
		if fraction != "" && writtenNumberDigits.MatchString(fraction) && strings.Contains(whole, ".") && grouped {
			return decimal, true
		}
	}
	return sign + strings.ReplaceAll(text, ",", ""), true
}

// writtenNumberInThrees is whether a whole number is digits alone, or one to
// three digits then groups of three, all parted by points or all by commas.
func writtenNumberInThrees(whole string) bool {
	if !strings.ContainsAny(whole, ".,") {
		return writtenNumberDigits.MatchString(whole)
	}
	return writtenNumberGrouped.MatchString(whole)
}

// finiteWrittenNumber is a number a cell can hold, a minus zero as zero.
func finiteWrittenNumber(number float64) (float64, bool) {
	if math.IsInf(number, 0) || math.IsNaN(number) {
		return 0, false
	}
	return number + 0, true
}
