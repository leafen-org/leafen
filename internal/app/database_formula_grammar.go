package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a formula's reading refuses that Leafen read before (the web editor
// reads them the same, formulaAst.ts and formulaSyntax.ts):
//   - a sign or not right after another — "--1" and "!!true" want a value
//     where the second stands, "not not true" too, while "-(-1)" reads;
//   - a branch of ?: that is itself a ?: not in parentheses —
//     "true ? false ? 1 : 2 : 3" wants ":" where the second "?" stands,
//     "true ? 1 : false ? 2 : 3" the end there;
//   - a number that starts with 0 and goes on in digits — "01" is 0 with 1
//     not wanted after it.
// Migration native_formula_grammar_kept writes the formulas Leafen kept so
// in the form that keeps their reading ("-(-1)", "true ? (false ? 1 : 2) : 3",
// "1"), as migration 870 did for chained comparisons.

// branch reads a branch of ?:, which is no ?: unless in parentheses — or,
// reading as Leafen did before, one that is with the parentheses that keep it
// noted. The first kind takes one as its last branch ("true ? 1 : false ? 2
// : 3" reads as "if(true, 1, (if(false, 2, 3)))").
func (syntax *databaseFormulaSyntax) branch(last bool) (*databaseFormulaNode, error) {
	if syntax.chained == nil && !(last && syntax.legacy) {
		return syntax.or()
	}
	if syntax.chained == nil {
		return syntax.expression()
	}
	from := syntax.index
	node, err := syntax.expression()
	if err == nil && node.kind == databaseFormulaNodeTernary && !syntax.parenthesized(from, syntax.index-1) {
		syntax.chained.opens = append(syntax.chained.opens, syntax.tokens[from].start)
		syntax.chained.closes = append(syntax.chained.closes, syntax.tokens[syntax.index-1].end)
	}
	return node, err
}

// unaryOperand reads what a sign or not applies to, which starts with no
// other sign or not — or, reading as Leafen did before, one that does with
// the parentheses that keep it noted.
func (syntax *databaseFormulaSyntax) unaryOperand() (*databaseFormulaNode, error) {
	token := syntax.peek()
	stacked := token != nil && (token.kind == databaseFormulaTokenOperator && (token.value == "-" || token.value == "!") ||
		token.kind == databaseFormulaTokenIdentifier && token.value == "not" && syntax.notOperatorAt(syntax.index))
	if !stacked {
		return syntax.unary()
	}
	if syntax.chained == nil {
		return nil, errDatabaseFormulaExpression
	}
	from := syntax.index
	node, err := syntax.unary()
	if err == nil {
		syntax.chained.opens = append(syntax.chained.opens, syntax.tokens[from].start)
		syntax.chained.closes = append(syntax.chained.closes, syntax.tokens[syntax.index-1].end)
	}
	return node, err
}

// notOperatorAt is whether not at index reads as the operator (notOperator), reading nothing.
func (syntax *databaseFormulaSyntax) notOperatorAt(index int) bool {
	at := syntax.index
	syntax.index = index
	operator := syntax.notOperator()
	syntax.index = at
	return operator
}

// parenthesized is whether the tokens from first to last are one value in
// parentheses: last closes the parenthesis first opens.
func (syntax *databaseFormulaSyntax) parenthesized(first, last int) bool {
	if first >= last || syntax.tokens[first].kind != databaseFormulaTokenParen || syntax.tokens[first].value != "(" {
		return false
	}
	depth := 0
	for index := first; index <= last; index++ {
		if token := syntax.tokens[index]; token.kind == databaseFormulaTokenParen {
			if token.value == "(" {
				depth++
			} else {
				depth--
			}
			if depth == 0 {
				return index == last
			}
		}
	}
	return false
}

// databaseFormulaNumberRead is where a number starting at index ends: a 0
// before another digit is a number of its own.
func databaseFormulaNumberRead(runes []rune, index int) int {
	if runes[index] == '0' && index+1 < len(runes) && databaseFormulaASCIIDigit(runes[index+1]) {
		return index + 1
	}
	return databaseFormulaNumberEnd(runes, index, false)
}

// databaseFormulaZerosDropped is the formula with each number Leafen read
// with leading zeros ("007", "00.5") written without them ("7", "0.5"), and
// whether it changed.
func databaseFormulaZerosDropped(expression string) (string, bool) {
	runes := []rune(expression)
	tokens, _, _ := scanDatabaseFormulaTokens(runes)
	var written strings.Builder
	at, changed := 0, false
	for index, token := range tokens {
		next := index + 1
		if token.kind != databaseFormulaTokenNumber || token.value != "0" || next >= len(tokens) ||
			tokens[next].kind != databaseFormulaTokenNumber || tokens[next].spaced || tokens[next].start != token.end || token.start < at {
			continue
		}
		end := databaseFormulaNumberEnd(runes, token.start, false)
		number := string(runes[token.start:end])
		for len(number) > 1 && number[0] == '0' && databaseFormulaASCIIDigit(rune(number[1])) {
			number = number[1:]
		}
		written.WriteString(string(runes[at:token.start]))
		written.WriteString(number)
		at, changed = end, true
	}
	if !changed {
		return expression, false
	}
	written.WriteString(string(runes[at:]))
	return written.String(), true
}

// databaseFormulaGrammarKept is the formula Leafen kept written so the
// current reading reads it as Leafen did: numbers without leading zeros, and a sign
// or not after another and a ?: in a branch of ?: in parentheses — its other
// characters, comments and spaces as they were — and whether it changed. A
// formula that doesn't read even so keeps its parentheses as they were.
func databaseFormulaGrammarKept(expression string) (string, bool) {
	text, changed := databaseFormulaZerosDropped(expression)
	runes := []rune(text)
	tokens, _, invalid := scanDatabaseFormulaTokens(runes)
	if invalid || len(tokens) == 0 {
		return text, changed
	}
	parens := &databaseFormulaChainParens{}
	syntax := &databaseFormulaSyntax{tokens: tokens, chained: parens}
	if _, err := syntax.expression(); err != nil || syntax.index < len(tokens) || len(parens.opens) == 0 {
		return text, changed
	}
	return databaseFormulaWithParens(runes, parens), true
}

// keepDatabaseFormulaGrammar is migration native_formula_grammar_kept's
// content: the formulas Leafen kept with what the current reading refuses,
// written so each reads and works out as it did.
func keepDatabaseFormulaGrammar(app core.App) error {
	return rewriteStoredDatabaseFormulas(app, storedDatabaseFormulaRewrite{
		rewrite: databaseFormulaGrammarKept,
		// A doubled sign or not, a ?: and a leading zero are written with these.
		needles: []string{"-", "!", "not", "?", "0"},
		why:     "formula-grammar-kept", logged: "formulas the current reading refuses written as they read",
	})
}
