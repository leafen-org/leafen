package filetext

import (
	"container/heap"
	"encoding/binary"
	"encoding/hex"
	"io"
	"sort"
	"strings"

	"github.com/ledongthuc/pdf"
)

// pdfToUnicode is a ToUnicode CMap: the code lengths its code space ranges
// allow, and each code's or range of codes' text.
type pdfToUnicode struct {
	spaces [4][][2]string
	chars  map[string]string
	ranges []pdfToUnicodeRange
	// spans find a code's range, by the code's length.
	spans [4]pdfRangeSpans
}

type pdfToUnicodeRange struct {
	low, high string
	// The first code's text, counting up through the range, or each code's.
	start string
	each  []string
}

// readPDFToUnicode reads a ToUnicode CMap's code space ranges and its
// codes' text from the stream's own words, as a CMap writes them: hex
// strings, arrays of them, and the begin…end sections that hold them.
func readPDFToUnicode(stream pdf.Value, collected *textCollector) (cmap *pdfToUnicode) {
	defer func() {
		if recover() != nil {
			cmap = nil
		}
	}()
	reader, ok := pdfStreamReader(stream)
	if !ok {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(reader, pdfToUnicodeMaxBytes+1))
	collected.spend(len(data))
	if err != nil {
		return nil
	}
	// A map past its bound is read as far as it goes, the file read in part.
	if len(data) > pdfToUnicodeMaxBytes {
		data, collected.cut = data[:pdfToUnicodeMaxBytes], true
	}
	cmap = &pdfToUnicode{chars: map[string]string{}}
	section := ""
	// The section's entries: a code, or an array of them.
	var entries []pdfCMapEntry
	var array []string
	inArray := false
	for _, token := range pdfCMapTokens(string(data)) {
		switch {
		case token.hex:
			if inArray {
				array = append(array, token.text)
			} else {
				entries = append(entries, pdfCMapEntry{code: token.text})
			}
		case token.text == "[":
			inArray, array = true, nil
		case token.text == "]":
			inArray = false
			entries = append(entries, pdfCMapEntry{array: array, isArray: true})
		case token.text == "begincodespacerange" || token.text == "beginbfchar" || token.text == "beginbfrange":
			section, entries = token.text, nil
		case token.text == "endcodespacerange" && section == "begincodespacerange":
			for index := 0; index+1 < len(entries); index += 2 {
				low, high := entries[index].code, entries[index+1].code
				if len(low) >= 1 && len(low) <= 4 && len(low) == len(high) && len(cmap.spaces[len(low)-1]) < pdfMaxCodeSpaces {
					cmap.spaces[len(low)-1] = append(cmap.spaces[len(low)-1], [2]string{low, high})
				}
			}
			section = ""
		case token.text == "endbfchar" && section == "beginbfchar":
			for index := 0; index+1 < len(entries); index += 2 {
				cmap.chars[entries[index].code] = pdfUTF16Text(entries[index+1].code)
			}
			section = ""
		case token.text == "endbfrange" && section == "beginbfrange":
			for index := 0; index+2 < len(entries); index += 3 {
				span := pdfToUnicodeRange{low: entries[index].code, high: entries[index+1].code}
				if target := entries[index+2]; target.isArray {
					for _, each := range target.array {
						span.each = append(span.each, pdfUTF16Text(each))
					}
				} else {
					span.start = target.code
				}
				cmap.ranges = append(cmap.ranges, span)
			}
			section = ""
		}
	}
	if len(cmap.chars) == 0 && len(cmap.ranges) == 0 {
		return nil
	}
	for length := range cmap.spans {
		cmap.spans[length] = pdfIndexRanges(cmap.ranges, length+1)
	}
	return cmap
}

const (
	pdfToUnicodeMaxBytes = 4 << 20
	// pdfMaxCodeSpaces are the most code space ranges of a length read; a
	// real CMap has a few.
	pdfMaxCodeSpaces = 1 << 8
)

type pdfCMapEntry struct {
	code    string
	array   []string
	isArray bool
}

type pdfCMapToken struct {
	text string
	// A hex string, its bytes in text.
	hex bool
}

// pdfCMapTokens splits a CMap into its hex strings, array brackets and
// words, leaving out comments, names' slashes and dictionaries' brackets.
func pdfCMapTokens(data string) []pdfCMapToken {
	tokens := []pdfCMapToken{}
	for index := 0; index < len(data); {
		switch ch := data[index]; {
		case ch == '%':
			for index < len(data) && data[index] != '\n' && data[index] != '\r' {
				index++
			}
		case ch == '<' && index+1 < len(data) && data[index+1] == '<':
			index += 2
		case ch == '>':
			index++
		case ch == '<':
			end := strings.IndexByte(data[index:], '>')
			if end < 0 {
				return tokens
			}
			digits := strings.Join(strings.Fields(data[index+1:index+end]), "")
			if len(digits)%2 == 1 {
				digits += "0"
			}
			decoded, err := hex.DecodeString(digits)
			if err == nil {
				tokens = append(tokens, pdfCMapToken{text: string(decoded), hex: true})
			}
			index += end + 1
		case ch == '[' || ch == ']':
			tokens = append(tokens, pdfCMapToken{text: string(ch)})
			index++
		case ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '\f' || ch == 0 || ch == '/' || ch == '(' || ch == ')' || ch == '{' || ch == '}':
			index++
		default:
			start := index
			for index < len(data) && !strings.ContainsRune(" \t\n\r\f\x00/<>[](){}%", rune(data[index])) {
				index++
			}
			tokens = append(tokens, pdfCMapToken{text: data[start:index]})
		}
	}
	return tokens
}

func (cmap *pdfToUnicode) decode(raw string) string {
	var text strings.Builder
	for len(raw) > 0 {
		length := cmap.codeLength(raw)
		text.WriteString(cmap.textOf(raw[:length]))
		raw = raw[length:]
	}
	return text.String()
}

// codeLength is how many bytes the next code takes: the shortest a code
// space range holds, else two bytes when ranges say nothing, as most
// composite fonts' codes are.
func (cmap *pdfToUnicode) codeLength(raw string) int {
	for length := 1; length <= 4 && length <= len(raw); length++ {
		for _, space := range cmap.spaces[length-1] {
			if space[0] <= raw[:length] && raw[:length] <= space[1] {
				return length
			}
		}
	}
	for length := 1; length <= 4; length++ {
		if len(cmap.spaces[length-1]) > 0 {
			return min(length, len(raw))
		}
	}
	return min(2, len(raw))
}

func (cmap *pdfToUnicode) textOf(code string) string {
	if text, found := cmap.chars[code]; found {
		return text
	}
	if len(code) < 1 || len(code) > 4 {
		return ""
	}
	if found := cmap.spans[len(code)-1].find(pdfCodeValue(code)); found >= 0 {
		span := cmap.ranges[found]
		offset := 0
		for index := 0; index < len(code); index++ {
			offset = offset<<8 + int(code[index]) - int(span.low[index])
		}
		if span.each != nil {
			if offset < len(span.each) {
				return span.each[offset]
			}
			return ""
		}
		// The last unit of the start's text counts up through the range.
		units := []byte(span.start)
		if len(units) < 2 {
			return ""
		}
		last := int(binary.BigEndian.Uint16(units[len(units)-2:])) + offset
		binary.BigEndian.PutUint16(units[len(units)-2:], uint16(last))
		return pdfUTF16Text(string(units))
	}
	return ""
}

// pdfRangeSpans find the first range, in the CMap's order, that holds a
// code of one length: the codes are cut into spans over which that range
// stays the same, so a character costs a search among the spans rather than
// a walk of every range — a map may hold hundreds of thousands.
type pdfRangeSpans struct {
	// starts are each span's first code, ascending; ranges each span's
	// range, -1 for none.
	starts []uint64
	ranges []int
}

func (spans pdfRangeSpans) find(code uint64) int {
	index := sort.Search(len(spans.starts), func(index int) bool { return spans.starts[index] > code }) - 1
	if index < 0 {
		return -1
	}
	return spans.ranges[index]
}

// pdfIndexRanges cuts the codes of a length into spans. A range's high end
// compares with a code as the bytes stand, as when the two differ in length.
func pdfIndexRanges(ranges []pdfToUnicodeRange, length int) pdfRangeSpans {
	intervals := pdfIntervals{}
	bounds := []uint64{}
	for index, span := range ranges {
		if len(span.low) != length {
			continue
		}
		low, high := pdfCodeValue(span.low), uint64(0)
		switch size := len(span.high); {
		case size == length:
			high = pdfCodeValue(span.high)
		case size > length:
			high = pdfCodeValue(span.high[:length])
		case size == 0:
			continue
		default:
			shifted := pdfCodeValue(span.high) << (8 * (length - size))
			if shifted == 0 {
				continue
			}
			high = shifted - 1
		}
		if high < low {
			continue
		}
		intervals = append(intervals, pdfInterval{low: low, high: high, index: index})
		bounds = append(bounds, low, high+1)
	}
	spans := pdfRangeSpans{}
	if len(intervals) == 0 {
		return spans
	}
	sort.Slice(bounds, func(left, right int) bool { return bounds[left] < bounds[right] })
	byLow := append(pdfIntervals(nil), intervals...)
	sort.Slice(byLow, func(left, right int) bool { return byLow[left].low < byLow[right].low })
	// The ranges holding the codes at a bound, the first in the map's order
	// on top; one that ended before the bound leaves when it comes up.
	active := &pdfIntervals{}
	next := 0
	for at, bound := range bounds {
		if at > 0 && bound == bounds[at-1] {
			continue
		}
		for next < len(byLow) && byLow[next].low <= bound {
			heap.Push(active, byLow[next])
			next++
		}
		for active.Len() > 0 && (*active)[0].high < bound {
			heap.Pop(active)
		}
		found := -1
		if active.Len() > 0 {
			found = (*active)[0].index
		}
		if count := len(spans.ranges); count > 0 && spans.ranges[count-1] == found {
			continue
		}
		spans.starts, spans.ranges = append(spans.starts, bound), append(spans.ranges, found)
	}
	return spans
}

type pdfInterval struct {
	low, high uint64
	index     int
}

// pdfIntervals is a heap of ranges by their place in the map.
type pdfIntervals []pdfInterval

func (intervals pdfIntervals) Len() int { return len(intervals) }
func (intervals pdfIntervals) Less(left, right int) bool {
	return intervals[left].index < intervals[right].index
}
func (intervals pdfIntervals) Swap(left, right int) {
	intervals[left], intervals[right] = intervals[right], intervals[left]
}
func (intervals *pdfIntervals) Push(item any) { *intervals = append(*intervals, item.(pdfInterval)) }
func (intervals *pdfIntervals) Pop() any {
	old := *intervals
	item := old[len(old)-1]
	*intervals = old[:len(old)-1]
	return item
}

// pdfCodeValue is a code's bytes as a number.
func pdfCodeValue(code string) uint64 {
	value := uint64(0)
	for index := 0; index < len(code); index++ {
		value = value<<8 | uint64(code[index])
	}
	return value
}
