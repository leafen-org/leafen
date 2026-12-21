package filetext

import (
	"bufio"
	"encoding/hex"
	"io"
	"strconv"
	"strings"
)

// A page's content is read token by token (PDF 32000-1, 7.2 and 7.8.2):
// numbers, strings, names, arrays and dictionaries as operands, and the
// operators that take them. Inline images' bytes are passed over. What a
// page may make the reading keep is bounded: the operands waiting for their
// operator, an array's items and nesting, a word's length.

const (
	pdfMaxOperands   = 64
	pdfMaxArrayItems = 1 << 16
	pdfMaxNesting    = 32
	pdfMaxWordBytes  = 1 << 10
)

type pdfOperandKind byte

const (
	pdfOther pdfOperandKind = iota
	pdfNumber
	pdfString
	pdfName
	pdfArray
)

type pdfOperand struct {
	kind   pdfOperandKind
	number float64
	// text is a string's bytes or a name.
	text  string
	items []pdfOperand
}

type pdfTokenKind byte

const (
	pdfEnd pdfTokenKind = iota
	pdfValue
	pdfOperator
	pdfArrayOpen
	pdfArrayClose
	pdfDictionaryOpen
	pdfDictionaryClose
)

type pdfLexer struct {
	in        *bufio.Reader
	collected *textCollector
}

// pdfInterpret calls do for each of a content's operators with its
// operands, until the content ends, the budget runs out or do says to stop.
func pdfInterpret(content io.Reader, collected *textCollector, do func(op string, args []pdfOperand) bool) {
	lexer := &pdfLexer{in: bufio.NewReader(content), collected: collected}
	stack := make([]pdfOperand, 0, pdfMaxOperands)
	for !collected.done() {
		kind, value, word := lexer.token()
		switch kind {
		case pdfEnd:
			return
		case pdfOperator:
			switch word {
			case "true", "false", "null":
				value = pdfOperand{}
			case "BI":
				lexer.skipInlineImage()
				stack = stack[:0]
				continue
			default:
				if !do(word, stack) {
					return
				}
				stack = stack[:0]
				continue
			}
		case pdfArrayOpen:
			value = lexer.array(0)
		case pdfDictionaryOpen:
			lexer.dictionary(0)
			value = pdfOperand{}
		case pdfArrayClose, pdfDictionaryClose:
			continue
		}
		if len(stack) < pdfMaxOperands {
			stack = append(stack, value)
		}
	}
}

// array reads an array's items up to its closing bracket.
func (lexer *pdfLexer) array(depth int) pdfOperand {
	array := pdfOperand{kind: pdfArray}
	for !lexer.collected.done() {
		kind, value, word := lexer.token()
		switch kind {
		case pdfEnd, pdfArrayClose:
			return array
		case pdfArrayOpen:
			if depth+1 >= pdfMaxNesting {
				lexer.collected.cut = true
				return array
			}
			value = lexer.array(depth + 1)
		case pdfDictionaryOpen:
			if !lexer.dictionary(depth + 1) {
				return array
			}
			value = pdfOperand{}
		case pdfOperator:
			if word != "true" && word != "false" && word != "null" {
				continue
			}
			value = pdfOperand{}
		case pdfDictionaryClose:
			continue
		}
		if len(array.items) < pdfMaxArrayItems {
			array.items = append(array.items, value)
		} else {
			lexer.collected.cut = true
		}
	}
	return array
}

// dictionary passes over a dictionary up to its closing brackets, saying
// whether it found them within the nesting allowed.
func (lexer *pdfLexer) dictionary(depth int) bool {
	if depth >= pdfMaxNesting {
		lexer.collected.cut = true
		return false
	}
	for !lexer.collected.done() {
		switch kind, _, _ := lexer.token(); kind {
		case pdfEnd, pdfDictionaryClose:
			return true
		case pdfArrayOpen:
			lexer.array(depth + 1)
		case pdfDictionaryOpen:
			if !lexer.dictionary(depth + 1) {
				return false
			}
		}
	}
	return false
}

// skipInlineImage passes over an inline image: its keys and values up to
// ID, then its bytes up to an EI between white space.
func (lexer *pdfLexer) skipInlineImage() {
	for !lexer.collected.done() {
		kind, _, word := lexer.token()
		if kind == pdfEnd {
			return
		}
		if kind == pdfOperator && word == "ID" {
			break
		}
	}
	// One white-space byte follows ID; the data starts after it.
	if _, err := lexer.in.ReadByte(); err != nil {
		return
	}
	before, last := byte(' '), byte(0)
	for !lexer.collected.done() {
		next, err := lexer.in.ReadByte()
		if err != nil {
			return
		}
		if last == 'E' && next == 'I' && pdfWhiteSpace(before) {
			if after, err := lexer.in.Peek(1); err != nil || pdfWhiteSpace(after[0]) || pdfDelimiter(after[0]) {
				return
			}
		}
		before, last = last, next
	}
}

// token reads the next token: an operand, an operator or a bracket.
func (lexer *pdfLexer) token() (pdfTokenKind, pdfOperand, string) {
	for {
		next, err := lexer.in.ReadByte()
		if err != nil {
			return pdfEnd, pdfOperand{}, ""
		}
		switch {
		case pdfWhiteSpace(next):
		case next == '%':
			for {
				next, err := lexer.in.ReadByte()
				if err != nil || next == '\n' || next == '\r' {
					break
				}
			}
		case next == '(':
			return pdfValue, pdfOperand{kind: pdfString, text: lexer.literalString()}, ""
		case next == '<':
			if after, err := lexer.in.Peek(1); err == nil && after[0] == '<' {
				_, _ = lexer.in.ReadByte()
				return pdfDictionaryOpen, pdfOperand{}, ""
			}
			return pdfValue, pdfOperand{kind: pdfString, text: lexer.hexString()}, ""
		case next == '>':
			if after, err := lexer.in.Peek(1); err == nil && after[0] == '>' {
				_, _ = lexer.in.ReadByte()
				return pdfDictionaryClose, pdfOperand{}, ""
			}
		case next == '[':
			return pdfArrayOpen, pdfOperand{}, ""
		case next == ']':
			return pdfArrayClose, pdfOperand{}, ""
		case next == '/':
			return pdfValue, pdfOperand{kind: pdfName, text: pdfNameText(lexer.word())}, ""
		case next == ')' || next == '{' || next == '}':
		default:
			word := string(next) + lexer.word()
			if strings.ContainsRune("+-.0123456789", rune(next)) {
				number, _ := strconv.ParseFloat(word, 64)
				return pdfValue, pdfOperand{kind: pdfNumber, number: number}, ""
			}
			return pdfOperator, pdfOperand{}, word
		}
	}
}

// word reads a run of regular characters, keeping at most pdfMaxWordBytes.
func (lexer *pdfLexer) word() string {
	var word strings.Builder
	for {
		next, err := lexer.in.ReadByte()
		if err != nil {
			return word.String()
		}
		if pdfWhiteSpace(next) || pdfDelimiter(next) {
			_ = lexer.in.UnreadByte()
			return word.String()
		}
		if word.Len() < pdfMaxWordBytes {
			word.WriteByte(next)
		}
	}
}

// literalString reads a string in parentheses, which nest, and its escapes.
func (lexer *pdfLexer) literalString() string {
	var text strings.Builder
	// Past what the words keep, the string is read through, not kept.
	keep := func(sign byte) {
		if text.Len() < pdfStringMost {
			text.WriteByte(sign)
		}
	}
	depth := 1
	for {
		next, err := lexer.in.ReadByte()
		if err != nil {
			return text.String()
		}
		switch next {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return text.String()
			}
		case '\\':
			escaped, err := lexer.in.ReadByte()
			if err != nil {
				return text.String()
			}
			switch escaped {
			case 'n':
				keep('\n')
			case 'r':
				keep('\r')
			case 't':
				keep('\t')
			case 'b':
				keep('\b')
			case 'f':
				keep('\f')
			case '\r':
				if after, err := lexer.in.Peek(1); err == nil && after[0] == '\n' {
					_, _ = lexer.in.ReadByte()
				}
			case '\n':
			case '0', '1', '2', '3', '4', '5', '6', '7':
				value := int(escaped - '0')
				for count := 0; count < 2; count++ {
					digit, err := lexer.in.Peek(1)
					if err != nil || digit[0] < '0' || digit[0] > '7' {
						break
					}
					_, _ = lexer.in.ReadByte()
					value = value*8 + int(digit[0]-'0')
				}
				keep(byte(value))
			default:
				keep(escaped)
			}
			continue
		}
		keep(next)
	}
}

// pdfStringMost is the most of one string kept: as much as the words a
// file is read to keep can take (a run of 30 MB, kept whole, took a
// reading 300 MiB).
const pdfStringMost = 4 * MaxRunes

// hexString reads a string of hex digits up to its closing bracket, keeping
// at most pdfStringMost bytes of it.
func (lexer *pdfLexer) hexString() string {
	var digits strings.Builder
	for {
		next, err := lexer.in.ReadByte()
		if err != nil || next == '>' {
			break
		}
		if strings.ContainsRune("0123456789abcdefABCDEF", rune(next)) && digits.Len() < 2*pdfStringMost {
			digits.WriteByte(next)
		}
	}
	text := digits.String()
	if len(text)%2 == 1 {
		text += "0"
	}
	decoded, _ := hex.DecodeString(text)
	return string(decoded)
}

// pdfNameText reads a name's #xx escapes.
func pdfNameText(word string) string {
	if !strings.Contains(word, "#") {
		return word
	}
	var name strings.Builder
	for index := 0; index < len(word); index++ {
		if word[index] == '#' && index+2 < len(word) {
			if value, err := strconv.ParseUint(word[index+1:index+3], 16, 8); err == nil {
				name.WriteByte(byte(value))
				index += 2
				continue
			}
		}
		name.WriteByte(word[index])
	}
	return name.String()
}

func pdfWhiteSpace(character byte) bool {
	return character == ' ' || character == '\n' || character == '\r' || character == '\t' || character == '\f' || character == 0
}

func pdfDelimiter(character byte) bool {
	return strings.IndexByte("()<>[]{}/%", character) >= 0
}
