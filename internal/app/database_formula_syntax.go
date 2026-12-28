package app

import (
	"errors"
	"strings"
)

// A formula is read into a tree before it is evaluated, so if(), ifs(),
// the ternary and the boolean operators evaluate only the branches they
// take, and let()/map() re-evaluate their bodies without reparsing. The web
// editor's evaluator reads the same grammar and must give the same results.

const (
	maxDatabaseFormulaExpressionRunes = 4096
	maxDatabaseFormulaSteps           = 100_000
	// The list items a value holds, more where a property the formula read
	// held more (database_formula_read_lists.go).
	maxDatabaseFormulaListItems = 1_000
	maxDatabaseFormulaListDepth = 10
	// A value's text, in UTF-16 units: a table shows a 10,000,000 character
	// value whole. Past it a formula fails here.
	maxDatabaseFormulaValueText = 10_000_000
	// repeat() writes at most this many copies.
	maxDatabaseFormulaRepeat = 10_000
	// padStart() and padEnd() pad to at most this many characters.
	maxDatabaseFormulaPadLength = 10_000
)

var errDatabaseFormulaInvalid = errors.New(errorCodeDatabaseQueryInvalid)

// databaseFormulaSyntaxError is a formula that doesn't read, with what
// the parser says of it, which the Public API passes
// on (notionFormulaParseFault); elsewhere it is errDatabaseFormulaInvalid.
type databaseFormulaSyntaxError struct{ description string }

func (databaseFormulaSyntaxError) Error() string { return errDatabaseFormulaInvalid.Error() }
func (databaseFormulaSyntaxError) Unwrap() error { return errDatabaseFormulaInvalid }

var (
	errDatabaseFormulaExpression = databaseFormulaSyntaxError{"Expression expected."}
	errDatabaseFormulaEnd        = databaseFormulaSyntaxError{"End of input expected."}
	errDatabaseFormulaMember     = databaseFormulaSyntaxError{"A property or function should come next."}
	// Leafen's own bounds, in its own words.
	errDatabaseFormulaLong = databaseFormulaSyntaxError{"Expression too long."}
	errDatabaseFormulaDeep = databaseFormulaSyntaxError{"This formula nests too many levels deep."}
)

func databaseFormulaExpected(token string) error {
	return databaseFormulaSyntaxError{"Expected token “" + token + "”."}
}

type databaseFormulaTokenKind int

const (
	databaseFormulaTokenNumber databaseFormulaTokenKind = iota
	databaseFormulaTokenString
	databaseFormulaTokenIdentifier
	databaseFormulaTokenOperator
	databaseFormulaTokenParen
	databaseFormulaTokenBracket
	databaseFormulaTokenDot
	databaseFormulaTokenComma
	databaseFormulaTokenQuestion
	databaseFormulaTokenColon
)

type databaseFormulaToken struct {
	kind  databaseFormulaTokenKind
	value string
	// spaced is whether a space or a comment stands before it, which tells
	// "not(" — a call — from "not (", the operator (databaseFormulaSyntax.keyword).
	spaced bool
	// Where it is written in the formula's characters, from start to end.
	start, end int
}

func databaseFormulaASCIIDigit(value rune) bool { return value >= '0' && value <= '9' }

// databaseFormulaStringEscape is what a backslash and the next character write
// in a string: the quote, a backslash, a new
// line and a tab; anything else keeps its backslash, so "\\d" reads as a
// pattern's digit.
func databaseFormulaStringEscape(character, quote rune) []rune {
	switch character {
	case quote, '"', '\\':
		return []rune{character}
	case 'n':
		return []rune{'\n'}
	case 't':
		return []rune{'\t'}
	}
	return []rune{'\\', character}
}

// databaseFormulaNumberEnd is where the number written at index ends: its
// digits, one decimal point with a digit after it and an exponent, as in 1e21
// or 2.5E-3. A point before a name is a method's, as in 1.equal(1), and one
// with no digit after it ("1.") waits for a property or function, so "1." is
// refused at the point, a property or function wanted there. The legacy kind
// (a first-version formula an import or the API brings) reads "1." and ".5"
// as numbers.
func databaseFormulaNumberEnd(runes []rune, index int, legacy bool) int {
	seenDot := runes[index] == '.'
	index++
	for index < len(runes) && (databaseFormulaASCIIDigit(runes[index]) || (runes[index] == '.' && !seenDot &&
		(legacy && (index+1 >= len(runes) || !databaseFormulaNameStart(runes[index+1])) ||
			index+1 < len(runes) && databaseFormulaASCIIDigit(runes[index+1])))) {
		if runes[index] == '.' {
			seenDot = true
		}
		index++
	}
	if index < len(runes) && (runes[index] == 'e' || runes[index] == 'E') {
		digits := index + 1
		if digits < len(runes) && (runes[digits] == '+' || runes[digits] == '-') {
			digits++
		}
		if digits < len(runes) && databaseFormulaASCIIDigit(runes[digits]) {
			for index = digits; index < len(runes) && databaseFormulaASCIIDigit(runes[index]); index++ {
			}
		}
	}
	return index
}

// databaseFormulaCommentEnd is where a comment opened at index ("/*") ends
// at the first "*/" after
// its opening, a "*" with something after it read with that character
// ("1 /** x **/ + 2" runs on past "**/" to the end and is 1), at the
// formula's end when it never closes ("1 /* x" is 1), or -1 where there is
// no comment, a lone "*" ending the formula among them ("1 /* a *" reads "/"
// and "*" and does not read at all).
func databaseFormulaCommentEnd(runes []rune, index int) int {
	if index+1 >= len(runes) || runes[index] != '/' || runes[index+1] != '*' {
		return -1
	}
	for index += 2; index < len(runes); {
		switch {
		case runes[index] != '*':
			index++
		case index+1 >= len(runes):
			return -1
		case runes[index+1] == '/':
			return index + 2
		default:
			index += 2
		}
	}
	return len(runes)
}

type databaseFormulaNodeKind int

const (
	databaseFormulaNodeNumber databaseFormulaNodeKind = iota
	databaseFormulaNodeString
	databaseFormulaNodeIdentifier
	databaseFormulaNodeList
	databaseFormulaNodeCall
	databaseFormulaNodeMethod
	databaseFormulaNodeUnary
	databaseFormulaNodeBinary
	databaseFormulaNodeTernary
)

// A method node's first child is its receiver; a call's children are its
// arguments.
type databaseFormulaNode struct {
	kind     databaseFormulaNodeKind
	text     string
	number   float64
	children []*databaseFormulaNode
	// bare is a method named without parentheses ("1.abs").
	bare bool
}

type databaseFormulaSyntax struct {
	tokens []databaseFormulaToken
	index  int
	depth  int
	// notion reads as the Notion-compatible API's formulas read, today's way
	// or with legacy the first kind's (notion_formula_dialect.go).
	notion, legacy bool
	// chained reads as Leafen did before, noting the parentheses that keep it (database_formula_comparison.go, _grammar.go).
	chained *databaseFormulaChainParens
}

func parseDatabaseFormula(expression string) (*databaseFormulaNode, error) {
	if len([]rune(expression)) > maxDatabaseFormulaExpressionRunes {
		return nil, errDatabaseFormulaLong
	}
	tokens, err := tokenizeDatabaseFormulaChecked(expression)
	if err != nil {
		return nil, err
	}
	// A formula of comments alone reads as nothing ("Expression expected"),
	// not as an empty formula.
	if len(tokens) == 0 && strings.Contains(expression, "/*") {
		return nil, errDatabaseFormulaExpression
	}
	return parseDatabaseFormulaTokens(tokens)
}

// parseDatabaseFormulaTokens reads a formula's tokens into its tree.
func parseDatabaseFormulaTokens(tokens []databaseFormulaToken) (*databaseFormulaNode, error) {
	syntax := &databaseFormulaSyntax{tokens: tokens}
	// An empty formula is empty text; a value missing anywhere else is an
	// error.
	if len(syntax.tokens) == 0 {
		return &databaseFormulaNode{kind: databaseFormulaNodeString}, nil
	}
	node, err := syntax.expression()
	if err != nil {
		return nil, err
	}
	if syntax.index < len(syntax.tokens) {
		return nil, errDatabaseFormulaEnd
	}
	return node, nil
}

func (syntax *databaseFormulaSyntax) peek() *databaseFormulaToken {
	if syntax.index >= len(syntax.tokens) {
		return nil
	}
	return &syntax.tokens[syntax.index]
}

func (syntax *databaseFormulaSyntax) match(kind databaseFormulaTokenKind, value string) bool {
	token := syntax.peek()
	if token == nil || token.kind != kind || (value != "" && token.value != value) {
		return false
	}
	syntax.index++
	return true
}

// The parser has a fixed room for nesting — about 256 parentheses inside
// one another, 254 minuses each with its parentheses, 224 calls and 230
// lists — and spends a fixed share of it on each:
// an expression 1000, a call's or method's values 142 more, a list's 112
// more, a minus or "not" 8. The web's parser spends the same
// (formulaSyntax.ts).
const (
	databaseFormulaNestingRoom    = 257_500
	databaseFormulaExpressionCost = 1000
	databaseFormulaCallCost       = 142
	databaseFormulaListCost       = 112
	databaseFormulaUnaryCost      = 8
)

// enter spends cost of the room what is inside the node being read takes,
// until leave gives it back.
func (syntax *databaseFormulaSyntax) enter(cost int) error {
	syntax.depth += cost
	if syntax.depth > databaseFormulaNestingRoom {
		return errDatabaseFormulaDeep
	}
	return nil
}

func (syntax *databaseFormulaSyntax) leave(cost int) { syntax.depth -= cost }

// spelled is how an operator written as a word is kept: as the word where
// the Notion-compatible reading writes it back so (notion_formula_dialect.go).
func (syntax *databaseFormulaSyntax) spelled(operator, word string) string {
	if syntax.notion {
		return word
	}
	return operator
}

func databaseFormulaBinary(operator string, left, right *databaseFormulaNode) *databaseFormulaNode {
	return &databaseFormulaNode{kind: databaseFormulaNodeBinary, text: operator, children: []*databaseFormulaNode{left, right}}
}

func (syntax *databaseFormulaSyntax) expression() (*databaseFormulaNode, error) {
	if err := syntax.enter(databaseFormulaExpressionCost); err != nil {
		return nil, err
	}
	defer syntax.leave(databaseFormulaExpressionCost)
	condition, err := syntax.or()
	if err != nil || !syntax.match(databaseFormulaTokenQuestion, "") {
		return condition, err
	}
	if elvis, read, err := syntax.notionElvis(condition); read {
		return elvis, err
	}
	whenTrue, err := syntax.branch(false)
	if err != nil {
		return nil, err
	}
	if !syntax.match(databaseFormulaTokenColon, "") {
		return nil, databaseFormulaExpected(":")
	}
	whenFalse, err := syntax.branch(true)
	if err != nil {
		return nil, err
	}
	return &databaseFormulaNode{kind: databaseFormulaNodeTernary, children: []*databaseFormulaNode{condition, whenTrue, whenFalse}}, nil
}

func (syntax *databaseFormulaSyntax) or() (*databaseFormulaNode, error) {
	left, err := syntax.and()
	for err == nil {
		operator := "||"
		if !syntax.match(databaseFormulaTokenOperator, "||") {
			if !syntax.keyword("or") {
				break
			}
			operator = syntax.spelled("||", "or")
		}
		var right *databaseFormulaNode
		if right, err = syntax.and(); err == nil {
			left = databaseFormulaBinary(operator, left, right)
		}
	}
	return left, err
}

func (syntax *databaseFormulaSyntax) and() (*databaseFormulaNode, error) {
	left, err := syntax.equality()
	for err == nil {
		operator := "&&"
		if !syntax.match(databaseFormulaTokenOperator, "&&") {
			if !syntax.keyword("and") {
				break
			}
			operator = syntax.spelled("&&", "and")
		}
		var right *databaseFormulaNode
		if right, err = syntax.equality(); err == nil {
			left = databaseFormulaBinary(operator, left, right)
		}
	}
	return left, err
}

func (syntax *databaseFormulaSyntax) binaryLevel(
	next func() (*databaseFormulaNode, error), operators ...string,
) (*databaseFormulaNode, error) {
	left, err := next()
	for err == nil {
		operator := ""
		for _, candidate := range operators {
			if syntax.match(databaseFormulaTokenOperator, candidate) {
				operator = candidate
				break
			}
		}
		if operator == "" {
			return left, nil
		}
		var right *databaseFormulaNode
		if right, err = next(); err == nil {
			left = databaseFormulaBinary(operator, left, right)
		}
	}
	return nil, err
}

func (syntax *databaseFormulaSyntax) term() (*databaseFormulaNode, error) {
	return syntax.binaryLevel(syntax.factor, "+", "-")
}

func (syntax *databaseFormulaSyntax) factor() (*databaseFormulaNode, error) {
	if syntax.notion {
		return syntax.notionFactor()
	}
	return syntax.binaryLevel(syntax.power, "*", "/", "%")
}

func (syntax *databaseFormulaSyntax) power() (*databaseFormulaNode, error) {
	left, err := syntax.unary()
	if err != nil || !syntax.match(databaseFormulaTokenOperator, "^") {
		return left, err
	}
	if err := syntax.enter(databaseFormulaExpressionCost); err != nil {
		return nil, err
	}
	defer syntax.leave(databaseFormulaExpressionCost)
	right, err := syntax.power()
	if err != nil {
		return nil, err
	}
	return databaseFormulaBinary("^", left, right), nil
}

func (syntax *databaseFormulaSyntax) unary() (*databaseFormulaNode, error) {
	if syntax.notion {
		if node, read, err := syntax.notionUnary(); read {
			return node, err
		}
	}
	operator := ""
	if syntax.match(databaseFormulaTokenOperator, "-") {
		if node, signed, err := syntax.signedNumber(); signed {
			return node, err
		}
		operator = "-"
	} else if syntax.match(databaseFormulaTokenOperator, "!") || syntax.notOperator() {
		operator = "!"
	}
	if operator == "" {
		return syntax.primary()
	}
	if err := syntax.enter(databaseFormulaUnaryCost); err != nil {
		return nil, err
	}
	defer syntax.leave(databaseFormulaUnaryCost)
	operand, err := syntax.unaryOperand()
	if err != nil {
		return nil, err
	}
	return &databaseFormulaNode{kind: databaseFormulaNodeUnary, text: operator, children: []*databaseFormulaNode{operand}}, nil
}

func (syntax *databaseFormulaSyntax) primary() (*databaseFormulaNode, error) {
	var node *databaseFormulaNode
	token := syntax.peek()
	switch {
	case token != nil && token.kind == databaseFormulaTokenNumber:
		syntax.index++
		var err error
		if node, err = databaseFormulaWrittenNumber(token.value); err != nil {
			return nil, err
		}
	case token != nil && token.kind == databaseFormulaTokenString:
		syntax.index++
		node = &databaseFormulaNode{kind: databaseFormulaNodeString, text: token.value}
	case syntax.match(databaseFormulaTokenBracket, "["):
		items, err := syntax.sequence(databaseFormulaTokenBracket, "]")
		if err != nil {
			return nil, err
		}
		node = &databaseFormulaNode{kind: databaseFormulaNodeList, children: items}
	// and/or before a parenthesis with a space between is the operator, which
	// no value starts with ("and (true, false)" is an expression expected at
	// [0,1]).
	case token != nil && token.kind == databaseFormulaTokenIdentifier && (token.value == "and" || token.value == "or") &&
		syntax.index+1 < len(syntax.tokens) && syntax.tokens[syntax.index+1].value == "(" && !syntax.calledRightAfter(syntax.index):
		return nil, errDatabaseFormulaExpression
	case token != nil && token.kind == databaseFormulaTokenIdentifier:
		syntax.index++
		node = &databaseFormulaNode{kind: databaseFormulaNodeIdentifier, text: token.value}
		// A block_property reference Notion's API takes stands for a property's value; true and false are values.
		if !notionFormulaBlockReference(token.value) && token.value != "true" && token.value != "false" && syntax.match(databaseFormulaTokenParen, "(") {
			arguments, err := syntax.sequence(databaseFormulaTokenParen, ")")
			if err != nil {
				return nil, err
			}
			node = &databaseFormulaNode{kind: databaseFormulaNodeCall, text: token.value, children: arguments}
		}
	case syntax.match(databaseFormulaTokenParen, "("):
		inner, err := syntax.expression()
		if err != nil {
			return nil, err
		}
		if !syntax.match(databaseFormulaTokenParen, ")") {
			return nil, databaseFormulaExpected(")")
		}
		node = inner
	default:
		return nil, errDatabaseFormulaExpression
	}
	return syntax.methods(node)
}

// sequence reads comma-separated expressions up to the closing token; an
// empty item is an error. A first item that doesn't begin is the closing
// token missing, and a later one an expression ("abs(" and "[)" expect the
// closing token, "abs(1," an expression).
func (syntax *databaseFormulaSyntax) sequence(kind databaseFormulaTokenKind, closing string) ([]*databaseFormulaNode, error) {
	cost := databaseFormulaCallCost
	if kind == databaseFormulaTokenBracket {
		cost = databaseFormulaListCost
	}
	if err := syntax.enter(cost); err != nil {
		return nil, err
	}
	defer syntax.leave(cost)
	items := []*databaseFormulaNode{}
	if syntax.match(kind, closing) {
		return items, nil
	}
	for {
		start := syntax.index
		item, err := syntax.expression()
		if err == errDatabaseFormulaExpression && len(items) == 0 && syntax.index == start {
			return nil, databaseFormulaExpected(closing)
		}
		if err != nil {
			return nil, err
		}
		items = append(items, item)
		if syntax.match(databaseFormulaTokenComma, "") {
			continue
		}
		if syntax.match(kind, closing) {
			return items, nil
		}
		return nil, databaseFormulaExpected(closing)
	}
}

func databaseFormulaNumberLiteral(value string) string {
	if len(value) > 0 && value[len(value)-1] == '.' {
		return value + "0"
	}
	return value
}
