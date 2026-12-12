package app

import (
	"strconv"
	"strings"
)

// databaseFormulaShownDecimals is the decimal places a number shows when
// nothing chooses them.
const databaseFormulaShownDecimals = 12

// databaseFormulaShownNumber writes a number as a cell without a number
// format shows it, as the editor's (numberText.ts shownNumberText) does: a
// small number written with an exponent below e-20 with as many decimal
// places as its exponent says (3.33333e-7 is 0.0000003, 9.9e-11
// 0.00000000010); any other its own text with the decimals past 12 dropped
// and the kept ones raised by one in their last place when the first
// dropped is a digit of 5 or more, a carry going into the whole part
// (0.9999999999999999 is 1.000000000000). A number its text writes with an
// exponent is cut the same way before its exponent and keeps it, so it
// reads as large or as small as it is: 3.3333333333333335e+21 is
// 3.333333333333e+21, 1.7976931348623157e+308 1.797693134862e+308, and a
// carry that reaches ten moves into the exponent (9.9999999999995e+25 is
// 1.000000000000e+26).
func databaseFormulaShownNumber(value float64) string {
	text := databaseFormulaNumberText(value)
	if _, exponent, ok := strings.Cut(text, "e-"); ok {
		if places, err := strconv.Atoi(exponent); err == nil && places < 20 {
			return databaseFormulaFixed(value, places)
		}
	}
	sign := ""
	if rest, ok := strings.CutPrefix(text, "-"); ok {
		sign, text = "-", rest
	}
	mantissa, power, written := strings.Cut(text, "e")
	whole, decimals, _ := strings.Cut(mantissa, ".")
	if len(decimals) > databaseFormulaShownDecimals {
		kept := decimals[:databaseFormulaShownDecimals]
		if next := decimals[databaseFormulaShownDecimals]; next >= '5' && next <= '9' {
			digits := strings.TrimLeft(kept, "0")
			kept = kept[:len(kept)-len(digits)] + databaseFormulaNumberText(databaseFormulaParseNumber(digits)+1)
			if len(kept) > databaseFormulaShownDecimals {
				whole = databaseFormulaNumberText(databaseFormulaParseNumber(whole) + databaseFormulaParseNumber(kept[:1]))
				kept = kept[1:]
			}
		}
		decimals = kept
	}
	exponent := ""
	if written {
		shift, _ := strconv.Atoi(power)
		// An exponent's number keeps one digit before its point: a carry to
		// ten moves the point one place.
		if len(whole) > 1 {
			decimals = (whole[1:] + decimals)[:len(decimals)]
			whole = whole[:1]
			shift++
		}
		exponent = "e+" + strconv.Itoa(shift)
		if shift < 0 {
			exponent = "e-" + strconv.Itoa(-shift)
		}
	}
	if decimals == "" {
		return sign + whole + exponent
	}
	return sign + whole + "." + decimals + exponent
}
