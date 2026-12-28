package app

import (
	"fmt"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/unicode/norm"
)

// databaseReaderTextOrder orders a sort's text as a screen in one language
// does (querySortPolicy.ts textSortCollator), where databaseTextOrderKey
// orders it as the public API does, in no language: a language puts its own
// letters before the others' (on a Korean screen "가위", "의자", then "A4"),
// wherever in the text they stand. What is written for a reader in the order
// of their screen, an export of a view, goes by it.
//
// It is one reader's, for one goroutine at a time.
type databaseReaderTextOrder struct {
	places   *peopleNameOrder
	collator *collate.Collator
	buffer   collate.Buffer
	// letters are the characters met so far, each as its key is written.
	letters map[rune]string
}

func newDatabaseReaderTextOrder(language string) *databaseReaderTextOrder {
	places := newPeopleNameOrder(language)
	return &databaseReaderTextOrder{places: places, collator: collate.New(places.tag, collate.Loose), letters: map[rune]string{}}
}

// key is a text's sort key, written as databaseTextOrderKey writes one, which
// follows it to tell apart what differs by an accent alone. None orders text
// as the public API does.
func (order *databaseReaderTextOrder) key(text string) string {
	if order == nil {
		return databaseTextOrderKey(text)
	}
	runes := []rune(norm.NFC.String(text))
	if len(runes) > databaseNaturalOrderCharacters {
		runes = runes[:databaseNaturalOrderCharacters]
	}
	var result strings.Builder
	for _, character := range databaseCollationNumbers(string(runes)) {
		result.WriteString(order.letter(character))
	}
	result.WriteByte('0')
	return result.String() + databaseTextOrderKey(text)
}

// letter is a character's part of a key: each of its weights after the place
// its script has for the reader. A weight is two bytes, or three where the
// first has its highest bit; a mark that joins a letter has none.
func (order *databaseReaderTextOrder) letter(character rune) string {
	written, met := order.letters[character]
	if met {
		return written
	}
	order.buffer.Reset()
	weights, place := order.collator.KeyFromString(&order.buffer, string(character)), order.places.place(character)+1
	var result strings.Builder
	for len(weights) > 1 {
		size := 2
		if weights[0]&0x80 != 0 {
			size = 3
		}
		size = min(size, len(weights))
		for _, item := range append([]byte{byte(place)}, weights[:size]...) {
			fmt.Fprintf(&result, "1%02x", item)
		}
		weights = weights[size:]
	}
	order.letters[character] = result.String()
	return order.letters[character]
}
