package app

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"
)

// databaseTextCollators order a sort's text as Unicode's root collation does,
// numbers within by their value (databaseCollationNumbers) and a letter's
// case aside — the order the public API gives a data source queried by its
// title ascending: "_x", "-dash", "(paren)", "0 intro", "0.5", "1.5", "2",
// "10", "１２", "a9", "a10", "Apple", "apple", "Ärger", "éclair", "Émile",
// "r1", "r2", "T1", "v0.9", "v1.0", "zebra", "Zeta", "Ω", "Б", "ㄱ자", "가나",
// "긴 제목", "나비", "カタカナ", "ひらがな", "漢字", then the empty title. A
// screen orders by its reader's language instead (querySortPolicy.ts
// textSortCollator). A collator isn't safe to share between goroutines, so
// each takes one of its own.
var databaseTextCollators = sync.Pool{New: func() any {
	return collate.New(language.Und, collate.IgnoreCase)
}}

// databaseCollationNumbers writes each run of decimal digits in text, of any
// script, so that a collator orders it by the number's value: a "0", then
// how many digits the count of its significant digits has, that count, and
// those digits in ASCII. Leading zeros don't count ("007" reads as "7"), but
// a run of zeros is the number zero, before one ("0 intro", "1 setup",
// "10 appendix"; "v0.9", "v1.0"; "0.5", "1"). The leading "0" puts every
// number before the signs that read as digits without being decimal digits
// ("x10" before "x²", "10" before "①" and "½"), and the same number in two
// scripts reads alike ("12", "１２", "١٢"). The collator's own numeric option
// isn't used: it drops a run made only of zeros, so "0 intro" sorted after
// "10 appendix".
func databaseCollationNumbers(text string) string {
	runes := []rune(text)
	var result strings.Builder
	result.Grow(len(text) + 8)
	for index := 0; index < len(runes); {
		if !unicode.IsDigit(runes[index]) {
			result.WriteRune(runes[index])
			index++
			continue
		}
		end := index
		for end < len(runes) && unicode.IsDigit(runes[end]) {
			end++
		}
		significant := index
		for significant < end-1 && decimalDigitValue(runes[significant]) == 0 {
			significant++
		}
		count := strconv.Itoa(end - significant)
		result.WriteByte('0')
		result.WriteString(strconv.Itoa(len(count)))
		result.WriteString(count)
		for _, digit := range runes[significant:end] {
			result.WriteByte(byte('0' + decimalDigitValue(digit)))
		}
		index = end
	}
	return result.String()
}

// decimalDigitValue is a decimal digit's value. Unicode encodes each
// script's decimal digits as a run of ten from zero up, and unicode.Digit
// keeps them in ranges of whole runs.
func decimalDigitValue(digit rune) int {
	if digit >= '0' && digit <= '9' {
		return int(digit - '0')
	}
	for _, digits := range unicode.Digit.R16 {
		if digit >= rune(digits.Lo) && digit <= rune(digits.Hi) {
			return int(digit-rune(digits.Lo)) % 10
		}
	}
	for _, digits := range unicode.Digit.R32 {
		if digit >= rune(digits.Lo) && digit <= rune(digits.Hi) {
			return int(digit-rune(digits.Lo)) % 10
		}
	}
	return 0
}

// databaseTextOrderKey is a text's sort key by databaseTextCollators, written
// as the natural keys are — each byte a token, a smaller terminal marker — so
// it joins the others (databaseQuerySortKey) and reverses (reverseDatabaseSortKey)
// as they do. Text alike over its first databaseNaturalOrderCharacters keeps
// its source order.
func databaseTextOrderKey(text string) string {
	runes := []rune(norm.NFC.String(text))
	if len(runes) > databaseNaturalOrderCharacters {
		runes = runes[:databaseNaturalOrderCharacters]
	}
	collator := databaseTextCollators.Get().(*collate.Collator)
	defer databaseTextCollators.Put(collator)
	var buffer collate.Buffer
	key := collator.KeyFromString(&buffer, databaseCollationNumbers(string(runes)))
	var result strings.Builder
	result.Grow(len(key)*3 + 1)
	for _, item := range key {
		fmt.Fprintf(&result, "1%02x", item)
	}
	result.WriteByte('0')
	return result.String()
}

func foldDatabaseNaturalText(value any) string {
	text := norm.NFC.String(databaseQueryValueText(value))
	return norm.NFC.String(strings.ToLower(text))
}

func asciiDatabaseDigit(value rune) bool {
	return value >= '0' && value <= '9'
}

// databaseNaturalOrderCharacters is how much of a value's folded text sorts
// it, here and in the Web compareNaturalText helper: a key holds 17 bytes a
// character, and a formula's value may be 10,000,000 characters. Values
// alike that far keep their source order.
const databaseNaturalOrderCharacters = 4096

// databaseNaturalOrderKey serializes the exact token stream owned by the Web
// compareNaturalText helper. Each token has a fixed-width sortable encoding;
// the smaller terminal marker preserves prefix order without locale services
// or numeric conversion.
func databaseNaturalOrderKey(value any) string {
	runes := make([]rune, 0, databaseNaturalOrderCharacters)
	for _, item := range foldDatabaseNaturalText(value) {
		if len(runes) == databaseNaturalOrderCharacters {
			break
		}
		runes = append(runes, item)
	}
	var result strings.Builder
	for index := 0; index < len(runes); {
		if asciiDatabaseDigit(runes[index]) {
			end := index
			for end < len(runes) && asciiDatabaseDigit(runes[end]) {
				end++
			}
			significant := index
			for significant < end && runes[significant] == '0' {
				significant++
			}
			writeDatabaseNaturalOrderToken(&result, uint64('0'))
			writeDatabaseNaturalOrderToken(&result, uint64(end-significant))
			for offset := significant; offset < end; offset++ {
				writeDatabaseNaturalOrderToken(&result, uint64(runes[offset]-'0'))
			}
			index = end
			continue
		}
		writeDatabaseNaturalOrderToken(&result, uint64(runes[index]))
		index++
	}
	result.WriteByte('0')
	return result.String()
}

func writeDatabaseNaturalOrderToken(result *strings.Builder, token uint64) {
	result.WriteByte('1')
	fmt.Fprintf(result, "%016x", token)
}

func reverseDatabaseSortKey(value string) string {
	var result strings.Builder
	result.Grow(len(value) * 2)
	for index := 0; index < len(value); index++ {
		fmt.Fprintf(&result, "%02x", 255-value[index])
	}
	return result.String()
}

// databaseStableSourceOrderKey matches the canonical source query's
// position/id order. It is appended only after every requested sort key is
// equal, preserving the incoming order required by the natural-sort contract.
func databaseStableSourceOrderKey(position, rowID string) string {
	return databaseCodePointOrderKey(position) + databaseCodePointOrderKey(rowID)
}

func databaseCodePointOrderKey(value string) string {
	var result strings.Builder
	for _, item := range value {
		writeDatabaseNaturalOrderToken(&result, uint64(item))
	}
	result.WriteByte('0')
	return result.String()
}
