package filetext

import (
	"encoding/binary"
	"io"
	"math"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

// A PDF's words, page by page, with each font's codes read as a reader
// should read them (PDF 32000-1, 9.10): the font's own ToUnicode map first;
// for a composite font without one, a predefined CMap whose codes are
// Unicode (the UCS-2 and UTF-16 ones Korean, Japanese and Chinese documents
// name, such as UniKS-UCS2-H) or a legacy one of those languages (EUC-KR and
// UHC, Shift JIS, GBK, Big5); then the letters of the character collection its
// codes are numbers of (pdf_letters.go); a simple font through the reader's own
// encodings. A composite font whose codes say nothing of their characters
// gives no words rather than wrong ones, and the page they stand on is noted
// as one not read whole (Reading.UnreadPages). The
// PDF library alone takes the font's encoding name before its ToUnicode,
// passes unknown CMaps' bytes through as text, and keeps one font per name
// across pages.

// pdfTextDecoder reads a font's codes as text; nil is that of a font whose
// codes can't be read.
type pdfTextDecoder func(raw string) string

// pdfText reads a PDF's words, page by page.
func pdfText(source io.ReaderAt, size int64, collected *textCollector) error {
	if err := pdfCheckCrossReferences(source, size, collected); err != nil {
		return err
	}
	reader, err := pdf.NewReader(source, size)
	if err != nil {
		return err
	}
	text, stopped := pdfPlainText(reader, collected, MaxRunes)
	collected.add(text)
	if stopped {
		collected.cut = true
	}
	return nil
}

// pdfPlainText is a PDF's words, at most limit of them, and whether it
// stopped short of the rest.
func pdfPlainText(reader *pdf.Reader, collected *textCollector, limit int) (string, bool) {
	var text strings.Builder
	runes, stopped, number := 0, false, 0
	pdfPages(reader, collected, func(page pdf.Value) {
		number++
		if runes >= limit {
			stopped = true
			return
		}
		unread := false
		defer func() {
			if unread {
				collected.unreadPage(number)
			}
		}()
		// A page the reader trips on is left out, the file read in part.
		defer func() {
			if recovered := recover(); recovered != nil {
				collected.cut, unread = true, true
			}
		}()
		contents := page.Key("Contents")
		if contents.Kind() == pdf.Null {
			return
		}
		fonts := pdfInherited(page, "Resources").Key("Font")
		decoders := map[string]pdfTextDecoder{}
		decode := pdfTextDecoder(func(string) string { return "" })
		lines := pdfTextLines{a: 1, d: 1}
		started := false
		// A TJ's strings are one run: they join as they stand but at a gap.
		show := func(raw string, continued bool) {
			if decode == nil {
				unread = unread || raw != ""
				return
			}
			words := decode(raw)
			if words == "" {
				return
			}
			if count := utf8.RuneCountInString(words); runes+count > limit {
				words, stopped = string([]rune(words)[:max(limit-runes, 0)]), true
			}
			switch {
			case !started:
				if text.Len() > 0 {
					text.WriteByte('\n')
				}
			case lines.moved():
				text.WriteByte('\n')
			case lines.gap || !continued && pdfRunsNeedSpace(text.String(), words):
				if !pdfEndsInSpace(text.String()) && !strings.HasPrefix(words, " ") {
					text.WriteByte(' ')
				}
			}
			started, lines.gap = true, false
			lines.shown()
			runes += utf8.RuneCountInString(words)
			text.WriteString(words)
		}
		streams := &pdfContentReader{contents: contents, collected: collected}
		defer func() { unread = unread || streams.missed }()
		content := collected.part(streams)
		pdfInterpret(content, collected, func(op string, args []pdfOperand) bool {
			switch op {
			case "BT":
				lines.begin()
			case "Td", "TD":
				if len(args) == 2 {
					lines.move(args[0].number, args[1].number, op == "TD")
				}
			case "Tm":
				if len(args) == 6 {
					lines.set(args[0].number, args[1].number, args[2].number, args[3].number, args[4].number, args[5].number)
				}
			case "TL":
				if len(args) == 1 {
					lines.leading = args[0].number
				}
			case "T*":
				lines.next()
			case "Tf":
				if len(args) != 2 {
					return true
				}
				name := args[0].text
				if _, read := decoders[name]; !read {
					decoders[name] = pdfFontDecoder(pdf.Font{V: fonts.Key(name)}, collected, func() { unread = true })
				}
				decode = decoders[name]
			case "Tj":
				if len(args) == 1 {
					show(args[0].text, false)
				}
			case "'":
				lines.next()
				if len(args) == 1 {
					show(args[0].text, false)
				}
			case "\"":
				lines.next()
				if len(args) == 3 {
					show(args[2].text, false)
				}
			case "TJ":
				if len(args) == 1 {
					for index, part := range args[0].items {
						switch part.kind {
						case pdfString:
							show(part.text, index > 0)
						case pdfNumber:
							// A move back of more than a quarter of the font's
							// size is a gap between words.
							if part.number < -250 {
								lines.gap = true
							}
						}
					}
				}
			}
			if runes >= limit {
				stopped = true
			}
			return !stopped
		})
	})
	return text.String(), stopped
}

// A PDF writes a line's words as runs, each at its own place — LibreOffice a
// run for every font, so a period in another font is a run of its own — and
// spaces as glyphs within the runs. A new line starts where the baseline
// moves, and a line's runs join as they stand; a space goes between runs only
// where two words would otherwise touch (2026-10-16: a text object a line
// put each run on a line of its own, read as "있습니다 . 둘째 문단 :").
type pdfTextLines struct {
	a, b, c, d, e, f float64
	leading          float64
	lastY            float64
	gap              bool
}

func (lines *pdfTextLines) begin() {
	lines.a, lines.b, lines.c, lines.d, lines.e, lines.f = 1, 0, 0, 1, 0, 0
}

func (lines *pdfTextLines) set(a, b, c, d, e, f float64) {
	lines.a, lines.b, lines.c, lines.d, lines.e, lines.f = a, b, c, d, e, f
}

func (lines *pdfTextLines) move(tx, ty float64, setLeading bool) {
	if setLeading {
		lines.leading = -ty
	}
	lines.e, lines.f = tx*lines.a+ty*lines.c+lines.e, tx*lines.b+ty*lines.d+lines.f
}

func (lines *pdfTextLines) next() { lines.move(0, -lines.leading, false) }

// moved says the baseline is not where the last run stood.
func (lines *pdfTextLines) moved() bool { return math.Abs(lines.f-lines.lastY) > 2 }

func (lines *pdfTextLines) shown() { lines.lastY = lines.f }

func pdfEndsInSpace(text string) bool {
	last, _ := utf8.DecodeLastRuneInString(text)
	return unicode.IsSpace(last)
}

// pdfRunsNeedSpace says two runs on a line would join two words: a run
// starting with closing punctuation, or after opening punctuation, joins.
func pdfRunsNeedSpace(before, run string) bool {
	last, _ := utf8.DecodeLastRuneInString(before)
	first, _ := utf8.DecodeRuneInString(run)
	if unicode.IsSpace(last) || unicode.IsSpace(first) {
		return false
	}
	if strings.ContainsRune(".,:;!?)]}%»”’」』】〉》、。，．：；！？）…", first) || strings.ContainsRune("([{«“‘「『【〈《", last) {
		return false
	}
	return true
}

// pdfFontDecoder reads a font's codes as text; nil for a font whose codes
// say nothing of their letters. missed is told of a code that says none among
// others that do.
func pdfFontDecoder(font pdf.Font, collected *textCollector, missed func()) pdfTextDecoder {
	toUnicode := font.V.Key("ToUnicode")
	if toUnicode.Kind() == pdf.Stream {
		// A map that names no letter is as good as none.
		if cmap := readPDFToUnicode(toUnicode, collected); cmap != nil && len(cmap.chars)+len(cmap.ranges) > 0 {
			return cmap.decode
		}
	}
	if font.V.Key("Subtype").Name() != "Type0" {
		return pdfSimpleFontDecoder(font, toUnicode.Kind() == pdf.Stream)
	}
	name := font.V.Key("Encoding").Name()
	switch {
	case strings.HasPrefix(name, "Uni") && (strings.Contains(name, "UCS2") || strings.Contains(name, "UTF16")):
		return pdfUTF16Text
	case strings.HasPrefix(name, "Uni") && strings.Contains(name, "UTF32"):
		return pdfUTF32Text
	case strings.HasPrefix(name, "Uni") && strings.Contains(name, "UTF8"):
		return func(raw string) string { return strings.ToValidUTF8(raw, "") }
	}
	// Johab is Korean in another order than the rest of KSC's.
	if strings.HasPrefix(name, "KSC-Johab") {
		return nil
	}
	for prefix, legacy := range map[string]encoding.Encoding{
		"KSC": korean.EUCKR, "90ms-RKSJ": japanese.ShiftJIS, "90pv-RKSJ": japanese.ShiftJIS, "EUC-": japanese.EUCJP,
		"GBK": simplifiedchinese.GBK, "GBpc-EUC": simplifiedchinese.GBK, "GB-EUC": simplifiedchinese.GBK,
		"B5": traditionalchinese.Big5, "ETen": traditionalchinese.Big5, "HKscs-B5": traditionalchinese.Big5,
	} {
		if strings.HasPrefix(name, prefix) {
			decoder := legacy.NewDecoder()
			return func(raw string) string {
				text, err := decoder.String(raw)
				if err != nil {
					return ""
				}
				return text
			}
		}
	}
	return pdfCollectionDecoder(font.V, name, missed)
}

// pdfSimpleFontDecoder reads a simple font's one-byte codes through the
// reader's own encodings. Where the reader would read the font's ToUnicode
// map itself — one this package could not read — with no bound of its own,
// the font isn't read; differences are read once into a table, not again
// for every byte.
func pdfSimpleFontDecoder(font pdf.Font, unreadMap bool) pdfTextDecoder {
	encoding := font.V.Key("Encoding")
	switch {
	case unreadMap && (encoding.Kind() == pdf.Null || encoding.Kind() == pdf.Name && encoding.Name() == "Identity-H"):
		return nil
	case encoding.Kind() == pdf.Dict:
		if encoding.Key("Differences").Len() > pdfMaxDifferences {
			return nil
		}
		encoder := font.Encoder()
		var table [256]string
		for code := range table {
			table[code] = encoder.Decode(string([]byte{byte(code)}))
		}
		return func(raw string) string {
			var text strings.Builder
			for index := 0; index < len(raw); index++ {
				text.WriteString(table[raw[index]])
			}
			return text.String()
		}
	}
	encoder := font.Encoder()
	return encoder.Decode
}

// pdfMaxDifferences is the longest differences array read: a real one names
// at most the 256 codes with a number before each run of them.
const pdfMaxDifferences = 1 << 10

func pdfUTF16Text(raw string) string {
	units := make([]uint16, 0, len(raw)/2)
	for index := 0; index+1 < len(raw); index += 2 {
		units = append(units, binary.BigEndian.Uint16([]byte(raw[index:index+2])))
	}
	return string(utf16.Decode(units))
}

func pdfUTF32Text(raw string) string {
	var text strings.Builder
	for index := 0; index+3 < len(raw); index += 4 {
		if r := rune(binary.BigEndian.Uint32([]byte(raw[index : index+4]))); utf8.ValidRune(r) {
			text.WriteRune(r)
		}
	}
	return text.String()
}
