package filetext

import (
	"embed"
	"strings"
	"sync"

	"github.com/ledongthuc/pdf"
)

// A composite font may name its letters by their numbers in one of Adobe's
// character collections alone — Identity-H for its encoding and no ToUnicode,
// as a Mac saves a Korean one. Which letter a number is, Adobe publishes for
// each collection (Adobe-Korea1-UCS2 and the like), and the tables here are
// those (scripts/generate-pdf-letters.mjs, which says where they come from
// and under what license): a letter a line, the first line's number 0, an
// empty line for a number that is no letter of Unicode's.
//
//go:embed pdfletters/Adobe-*.txt
var pdfLetterTables embed.FS

var pdfCollections = map[string]func() []string{
	"Korea1": pdfCollection("Korea1"), "Japan1": pdfCollection("Japan1"),
	"GB1": pdfCollection("GB1"), "CNS1": pdfCollection("CNS1"),
}

// pdfBlockFill are the bytes a string is filled up to a block of 16 with.
const pdfBlockFill = "\x01\x02\x03\x04\x05\x06\x07\x08\t\n\v\f\r\x0e\x0f\x10"

// PDFLetters is a collection's table as it is kept, by the collection's name
// (Korea1, Japan1, GB1 or CNS1).
func PDFLetters(collection string) ([]byte, error) {
	return pdfLetterTables.ReadFile("pdfletters/Adobe-" + collection + ".txt")
}

// pdfCollection reads a collection's letters when a font first asks for them.
func pdfCollection(name string) func() []string {
	return sync.OnceValue(func() []string {
		table, _ := PDFLetters(name)
		return strings.Split(string(table), "\n")
	})
}

// pdfCollectionDecoder reads the codes of a composite font whose encoding
// makes each two bytes a character's number, by its collection's letters; nil
// for another encoding, and for a font of no collection with letters known
// here, whose numbers are its own glyphs'. A number the collection has no
// letter for, a glyph the font has beside the collection's, is left out and
// told to missed; 0 is where the font itself had no glyph.
func pdfCollectionDecoder(font pdf.Value, encoding string, missed func()) pdfTextDecoder {
	if encoding != "Identity-H" && encoding != "Identity-V" {
		return nil
	}
	system := font.Key("DescendantFonts").Index(0).Key("CIDSystemInfo")
	// The PDF reader leaves a locked file's strings filled up to the lock's
	// blocks, with bytes that say how many they are.
	said := func(key string) string { return strings.TrimRight(system.Key(key).RawString(), pdfBlockFill) }
	collection, known := pdfCollections[said("Ordering")]
	if !known || said("Registry") != "Adobe" {
		return nil
	}
	letters := collection()
	return func(raw string) string {
		var text strings.Builder
		for index := 0; index+1 < len(raw); index += 2 {
			number := int(raw[index])<<8 | int(raw[index+1])
			if number < len(letters) && letters[number] != "" {
				text.WriteString(letters[number])
			} else if number != 0 {
				missed()
			}
		}
		return text.String()
	}
}
