package app

import (
	"errors"
	"fmt"
)

// What fails a formula as it works out, so it has no value for the row:
// arithmetic given text that holds anything, and a property it names that
// its database hasn't — one deleted after it was written leaves it with no
// value on every row, its values back once the deletion is undone. One its
// editor names a problem in has none either (database_formula_faults.go).
//
// One failure stops at the item it is of: a function of numbers or dates, or
// a "-", given an empty value. A list function working its expression out for
// each item, and let() a name's value, take it as that item's or that name's
// having no value (databaseFormulaEmptied), so one page with no date leaves
// the sum of the others; anywhere else it is the formula's. The editor holds
// it the same way (formulaParser.ts).
var (
	errDatabaseFormulaEmptied         = fmt.Errorf("a function of numbers or dates is given nothing: %w", errDatabaseFormulaInvalid)
	errDatabaseFormulaTextArithmetic  = errors.New("arithmetic takes numbers")
	errDatabaseFormulaMissingProperty = errors.New("the formula names a property its database hasn't")
	errDatabaseFormulaFaulty          = errors.New("the formula has a problem its editor names")
)

// databaseFormulaArithmeticNumber is a value as "-", "*", "/", "%" and "^"
// read it: text that holds anything fails them, as once a property the
// formula reads becomes text (a number property turned text: prop("숫자") * 2
// has no value for "1234.5" or "abc" and is 0 for an empty one); anything
// else as databaseFormulaNumber
// reads it. The editor reads them the same way (formulaValues.ts
// arithmeticNumber).
func databaseFormulaArithmeticNumber(value any) (float64, error) {
	switch typed := value.(type) {
	case string:
		if typed != "" {
			return 0, errDatabaseFormulaTextArithmetic
		}
	case databaseFormulaRichText:
		if typed.plain() != "" {
			return 0, errDatabaseFormulaTextArithmetic
		}
	}
	return databaseFormulaNumber(value), nil
}

// databaseFormulaArithmeticNumbers is the two values of a binary arithmetic
// operator as databaseFormulaArithmeticNumber reads them.
func databaseFormulaArithmeticNumbers(left, right any) (float64, float64, error) {
	leftNumber, err := databaseFormulaArithmeticNumber(left)
	if err != nil {
		return 0, 0, err
	}
	rightNumber, err := databaseFormulaArithmeticNumber(right)
	return leftNumber, rightNumber, err
}

// databaseFormulaEmptied is whether what failed is an empty value alone.
func databaseFormulaEmptied(err error) bool {
	return errors.Is(err, errDatabaseFormulaEmptied)
}

// evaluateAll works out every node, however one of them fails on an empty
// value: another failing otherwise is the failure then, wherever it stands,
// as the editor's (formulaParser.ts each).
func (environment *databaseFormulaEnvironment) evaluateAll(
	nodes []*databaseFormulaNode, scope databaseFormulaScope,
) ([]any, error) {
	values := make([]any, 0, len(nodes))
	var emptied error
	for _, node := range nodes {
		value, err := environment.evaluate(node, scope)
		if err != nil && !databaseFormulaEmptied(err) {
			return nil, err
		}
		if err != nil {
			emptied = err
		}
		values = append(values, value)
	}
	return values, emptied
}

// databaseFormulaAsNeeded are the functions that work their arguments out
// only as they need them.
var databaseFormulaAsNeeded = map[string]bool{
	"prop": true, "if": true, "ifs": true, "and": true, "or": true, "let": true, "lets": true,
	"map": true, "filter": true, "find": true, "findIndex": true, "some": true, "every": true, "count": true, "sort": true,
}

// receiver is the value a method is called on. One failing on an empty value
// leaves its arguments to fail otherwise (evaluateAll).
func (environment *databaseFormulaEnvironment) receiver(node *databaseFormulaNode, scope databaseFormulaScope) (any, error) {
	value, err := environment.evaluate(node.children[0], scope)
	if databaseFormulaEmptied(err) && !databaseFormulaAsNeeded[node.text] {
		if _, other := environment.evaluateAll(node.children[1:], scope); other != nil {
			return nil, other
		}
	}
	return value, err
}
