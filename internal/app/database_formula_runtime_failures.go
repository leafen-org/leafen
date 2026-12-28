package app

import "errors"

// What fails a formula as it works out, so it has no value for the row:
// arithmetic given text that holds anything, and a property it names that
// its database hasn't — one deleted after it was written leaves it with no
// value on every row, its values back once the deletion is undone. One its
// editor names a problem in has none either (database_formula_faults.go).
var (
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
