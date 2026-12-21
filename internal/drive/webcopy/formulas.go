package webcopy

import (
	"regexp"
	"strconv"
	"strings"
)

// A cell's formula never comes along where the file keeps what it came to:
// the value is what the page shows. A workbook a program made may keep none,
// its cells worked out only once an editor opens it, and the page works them
// out as it is drawn. Of those alone a formula stays, and only one that says
// nothing but how cells the page shows are reckoned: cells of its own sheet
// that are all in view, numbers, operators and the functions named here.
// Anything else — words, names, other sheets and files, a function that isn't
// here, a cell that is blank in the copy — leaves the cell blank, and with it
// every cell reckoned from it: a blank is no wrong sum.

// reckoning are the functions a formula that stays may use. None reads a
// place or an address out of words or numbers, or hands a place back.
var reckoning = func() map[string]bool {
	named := map[string]bool{}
	for _, name := range strings.Fields(`SUM PRODUCT SUMPRODUCT SUMSQ AVERAGE MEDIAN MIN MAX COUNT COUNTA COUNTBLANK LARGE SMALL
		STDEV STDEV.S STDEV.P STDEVP VAR VAR.S VAR.P VARP ABS SIGN INT TRUNC ROUND ROUNDUP ROUNDDOWN MROUND CEILING FLOOR MOD QUOTIENT
		POWER SQRT EXP LN LOG LOG10 PI IF AND OR NOT IFERROR DATE YEAR MONTH DAY WEEKDAY EDATE EOMONTH DAYS TODAY`) {
		named[name] = true
	}
	return named
}()

const (
	// formulaLongest is the longest formula read, and nestedMost how deep
	// one may be nested.
	formulaLongest = 2000
	nestedMost     = 64
	// blankingMost is the most comparing done to find what a blank cell is
	// used by; past it every formula of the sheet leaves its cell blank.
	blankingMost = 50_000_000
)

// reckons reads a formula and answers the blocks of cells it is reckoned
// from; ok is false for one that says anything that isn't let.
func reckons(formula string) (uses []area, ok bool) {
	if len(formula) > formulaLongest {
		return nil, false
	}
	// operand says that a value is due next, and open holds, for each bracket,
	// whether it is a function's, where a comma parts its values.
	operand, open := true, []bool{}
	for at := 0; at < len(formula); {
		one := formula[at]
		switch {
		case one == ' ' || one == '\n' || one == '\r' || one == '\t':
			at++
		case operand && (one == '+' || one == '-'):
			at++
		case operand && one == '(':
			if open = append(open, false); len(open) > nestedMost {
				return nil, false
			}
			at++
		case operand && (one >= '0' && one <= '9' || one == '.'):
			end := at
			for end < len(formula) && (formula[end] >= '0' && formula[end] <= '9' || formula[end] == '.') {
				end++
			}
			if end < len(formula) && (formula[end] == 'E' || formula[end] == 'e') {
				power := end + 1
				if power < len(formula) && (formula[power] == '+' || formula[power] == '-') {
					power++
				}
				digits := power
				for power < len(formula) && formula[power] >= '0' && formula[power] <= '9' {
					power++
				}
				if power == digits {
					return nil, false
				}
				end = power
			}
			if _, err := strconv.ParseFloat(formula[at:end], 64); err != nil || end < len(formula) && wordLetter(formula[end]) {
				return nil, false
			}
			at, operand = end, false
		case operand && wordLetter(one):
			end := at
			for end < len(formula) && wordLetter(formula[end]) {
				end++
			}
			word := formula[at:end]
			if end < len(formula) && formula[end] == '(' {
				if !reckoning[word] {
					return nil, false
				}
				if open = append(open, true); len(open) > nestedMost {
					return nil, false
				}
				at = end + 1
				if word == "PI" || word == "TODAY" {
					// They take nothing.
					if !strings.HasPrefix(formula[at:], ")") {
						return nil, false
					}
					at, operand, open = at+1, false, open[:len(open)-1]
				}
				break
			}
			if word == "TRUE" || word == "FALSE" {
				at, operand = end, false
				break
			}
			if end < len(formula) && formula[end] == ':' {
				to := end + 1
				for end = to; end < len(formula) && wordLetter(formula[end]); {
					end++
				}
				word += ":" + formula[to:end]
			}
			block, fine := blockAt(word)
			if !fine {
				return nil, false
			}
			uses, at, operand = append(uses, block), end, false
		case !operand && one == ')':
			if len(open) == 0 {
				return nil, false
			}
			open = open[:len(open)-1]
			at++
		case !operand && one == ',':
			if len(open) == 0 || !open[len(open)-1] {
				return nil, false
			}
			at, operand = at+1, true
		case !operand && one == '%':
			at++
		case !operand && strings.IndexByte("+-*/^&=<>", one) >= 0:
			at++
			if at < len(formula) && (one == '<' && (formula[at] == '=' || formula[at] == '>') || one == '>' && formula[at] == '=') {
				at++
			}
			operand = true
		default:
			return nil, false
		}
	}
	return uses, !operand && len(open) == 0
}

func wordLetter(one byte) bool {
	return one >= 'A' && one <= 'Z' || one >= 'a' && one <= 'z' || one >= '0' && one <= '9' || one == '$' || one == '_' || one == '.' || one >= 0x80
}

var placed = regexp.MustCompile(`^\$?[A-Z]{1,3}\$?[1-9][0-9]{0,6}$`)

// blockAt reads a cell or a block of cells, and whole columns (A:C).
func blockAt(word string) (area, bool) {
	from, to, ranged := strings.Cut(word, ":")
	if ranged {
		left, one := columnAt(from)
		right, other := columnAt(to)
		if one && other {
			return area{1, min(left, right), rowsMost, max(left, right)}, true
		}
	}
	if !placed.MatchString(from) || ranged && !placed.MatchString(to) {
		return area{}, false
	}
	block, ok := areaAt(word)
	return block, ok && block.bottom <= rowsMost && block.right <= columnsMost
}

func columnAt(word string) (int, bool) {
	_, column, ok := cellAt(word + "1")
	return column, ok && column <= columnsMost && placed.MatchString(word+"1") && strings.Trim(word[1:], "ABCDEFGHIJKLMNOPQRSTUVWXYZ") == ""
}

// unworked are the cells of a sheet that have a formula and no value, by
// their places, and, once settled, whether the formula stays.
type unworked struct {
	formulas map[place]string
	stays    map[place]bool
}

type place struct{ row, column int }

// settle finds which formulas stay: those that say only what is let, from
// cells that are all in view and none of them blank in the copy. emptied are
// the cells in view whose values the copy leaves out.
func (cells *unworked) settle(hidden *lines, emptied []place) {
	uses := map[place][]area{}
	cells.stays = map[place]bool{}
	blank := append([]place{}, emptied...)
	for at, formula := range cells.formulas {
		read, ok := reckons(formula)
		for _, block := range read {
			ok = ok && hidden.wholly(block)
		}
		if ok {
			uses[at], cells.stays[at] = read, true
		} else {
			blank = append(blank, at)
		}
	}
	compared := 0
	for len(blank) > 0 {
		gone := blank[len(blank)-1]
		blank = blank[:len(blank)-1]
		for at, blocks := range uses {
			if compared += len(blocks) + 1; compared > blankingMost {
				cells.stays = nil
				return
			}
			for _, block := range blocks {
				if block.top <= gone.row && gone.row <= block.bottom && block.left <= gone.column && gone.column <= block.right {
					blank = append(blank, at)
					delete(uses, at)
					delete(cells.stays, at)
					break
				}
			}
		}
	}
}
