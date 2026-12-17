package store

import (
	"database/sql/driver"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"
	"modernc.org/sqlite"
)

// A list by name reads as a person sorts names: signs before numbers,
// numbers by their value ("2" before "10"), then letters, case aside and an
// accent only between names otherwise alike — and the letters of the
// reader's own script before Latin ones where their language has it so, as
// Korean does (Google's does the same). files.name_key keeps each name
// as text that sorts so, made by NameKey as the name is written, and the
// lists read by its indexes.
//
// Each character is its group's mark and then its weight in Unicode's
// collation: "1" a space or a sign, "2" a number, OtherScripts a letter that
// isn't Latin, "M" a Latin one. The key sorts other scripts first;
// LatinFirst, the same key with that mark changed, after Latin.

// OtherScripts marks a letter of a script other than Latin.
const OtherScripts = "K"

// LatinFirst is a files.name_key in SQL for a reader whose language puts
// Latin letters first. An index keeps it in these very words.
const LatinFirst = `replace(f.name_key, 'K', 'Z')`

// nameKeyMost is how many characters of a name its key holds.
const nameKeyMost = 160

// nameKeys makes keys, remembering each letter's weight; a collator is one
// goroutine's at a time.
type nameKeys struct {
	collator *collate.Collator
	buffer   collate.Buffer
	weights  map[rune]string
}

var nameKeyMakers = sync.Pool{New: func() any {
	return &nameKeys{collator: collate.New(language.Und, collate.Loose), weights: map[rune]string{}}
}}

// NameKey is the text a name sorts by, for files.name_key.
func NameKey(name string) string {
	maker := nameKeyMakers.Get().(*nameKeys)
	defer nameKeyMakers.Put(maker)
	var key, marks strings.Builder
	runes := []rune(norm.NFD.String(name))
	for at, held := 0, 0; at < len(runes) && held < nameKeyMost; held++ {
		letter := runes[at]
		if unicode.IsDigit(letter) {
			end := at
			for end < len(runes) && unicode.IsDigit(runes[end]) {
				end++
			}
			key.WriteString("2" + numberKey(runes[at:end]))
			at = end
			continue
		}
		at++
		weight := maker.weight(letter)
		switch {
		case weight == "":
			// An accent has no weight of its own: it tells names alike apart.
			fmt.Fprintf(&marks, "%03x%04x", held, letter)
		case unicode.Is(unicode.Latin, letter):
			key.WriteString("M" + weight)
		case unicode.IsLetter(letter) || unicode.IsMark(letter):
			key.WriteString(OtherScripts + weight)
		default:
			key.WriteString("1" + weight)
		}
	}
	if marks.Len() > 0 {
		key.WriteString("!" + marks.String())
	}
	return key.String()
}

// weight is a letter's primary weight in Unicode's collation, "" for what
// has none.
func (maker *nameKeys) weight(letter rune) string {
	if weight, known := maker.weights[letter]; known {
		return weight
	}
	maker.buffer.Reset()
	weight := hex.EncodeToString(maker.collator.KeyFromString(&maker.buffer, string(letter)))
	if len(maker.weights) < 20000 {
		maker.weights[letter] = weight
	}
	return weight
}

// numberKey sorts numbers by their value, whatever digits they are in: how
// many digits, then they.
func numberKey(digits []rune) string {
	var text strings.Builder
	for _, digit := range digits {
		value := 0
		// Every script's decimal digits stand in a row from its zero.
		for value < 9 && unicode.IsDigit(digit-rune(value)-1) && sameTen(digit, digit-rune(value)-1) {
			value++
		}
		text.WriteByte('0' + byte(value))
	}
	number := strings.TrimLeft(text.String(), "0")
	count := strconv.Itoa(len(number))
	return strconv.Itoa(len(count)) + count + number
}

// sameTen says whether two digits are of one script's ten.
func sameTen(one, other rune) bool {
	for _, digits := range unicode.Nd.R16 {
		if rune(digits.Lo) <= one && one <= rune(digits.Hi) {
			return rune(digits.Lo) <= other && (one-rune(digits.Lo))/10 == (other-rune(digits.Lo))/10
		}
	}
	for _, digits := range unicode.Nd.R32 {
		if rune(digits.Lo) <= one && one <= rune(digits.Hi) {
			return rune(digits.Lo) <= other && (one-rune(digits.Lo))/10 == (other-rune(digits.Lo))/10
		}
	}
	return false
}

// latinAfter are the languages that put letters of other scripts, their own
// first, before Latin ones.
var latinAfter = map[string]bool{
	"am": true, "ar": true, "bg": true, "bn": true, "el": true, "fa": true, "gu": true, "he": true, "hi": true, "kk": true, "km": true,
	"kn": true, "ko": true, "ml": true, "mr": true, "my": true, "ne": true, "pa": true, "ru": true, "si": true, "sr": true, "ta": true,
	"te": true, "th": true, "uk": true, "ur": true, "zh": true,
}

// LatinAfter says whether a reader of a language reads Latin names after
// those in other scripts.
func LatinAfter(tag string) bool {
	base, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(tag, "_", "-")), "-")
	return latinAfter[base]
}

// leafen_name_key is NameKey for the migration that fills the column.
func init() {
	sqlite.MustRegisterDeterministicScalarFunction("leafen_name_key", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		name, _ := args[0].(string)
		return NameKey(name), nil
	})
}
