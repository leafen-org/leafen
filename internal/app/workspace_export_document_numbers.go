package app

import (
	"math"
	"strconv"
	"strings"
)

// A readable export writes a number property's value as its column shows
// it, in the exporter's language ("1,234,567.891" with thousands
// separators, "25.6%", "-US$12.50", "₩19,500"), so a spreadsheet or a
// person reading the file sees the money and the percent the table shows;
// a plain number is written as it is ("1234.5678", and a rollup's or a
// formula's number too). The words are the web's (numberFormat.ts
// formatNumberValue, Intl's currency forms): Korean where the exporter
// reads Korean, else English. CSV imports and merges read these forms back
// (parseWorkspaceImportCSVNumber).

// workspaceExportKoreanCurrencyPrefixes are the currencies Korean writes
// with another sign than English does.
var workspaceExportKoreanCurrencyPrefixes = map[string]string{
	"dollar": "US$", "australian_dollar": "AU$", "yen": "JP¥", "philippine_peso": "PHP ",
}

// workspaceExportNumberFormat is a number property's format by its API
// name: its numberFormat, else an older key's; "number" for none.
func workspaceExportNumberFormat(config map[string]any) string {
	notion, _ := config["notion"].(map[string]any)
	number, _ := notion["number"].(map[string]any)
	for _, value := range []any{config["numberFormat"], config["format"], number["format"]} {
		if format, _ := value.(string); strings.TrimSpace(format) != "" {
			if format = strings.TrimSpace(format); format == "comma" {
				return "number_with_commas"
			}
			return format
		}
	}
	return "number"
}

// numberText writes a number property's value as its column shows it.
func (document *workspaceExportDocument) numberText(property *workspaceExportDocProperty, number float64) string {
	plain := strconv.FormatFloat(number, 'f', -1, 64)
	format := workspaceExportNumberFormat(property.Config)
	if format == "number" || math.IsNaN(number) || math.IsInf(number, 0) {
		return plain
	}
	places := -1
	if chosen, ok := property.Config["decimalPlaces"].(float64); ok && chosen >= 0 && chosen <= 12 && chosen == math.Trunc(chosen) {
		places = int(chosen)
	}
	sign := ""
	if number < 0 {
		sign = "-"
	}
	// digits is the number's size, shifted for a percent, with the places
	// chosen or else as its shortest form writes it, to at most 12.
	digits := func(shift, fixed int) string {
		whole, fraction := databaseFormulaShortestDigits(number, shift)
		if fixed < 0 && len(fraction) > 12 {
			return strings.TrimRight(strings.TrimRight(databaseFormulaRoundDigits(whole, fraction, 12), "0"), ".")
		}
		if fixed < 0 {
			if fraction == "" {
				return whole
			}
			return whole + "." + fraction
		}
		if shift == 0 {
			return strings.TrimPrefix(databaseFormulaFixed(number, fixed), "-")
		}
		return databaseFormulaRoundDigits(whole, fraction, fixed)
	}
	switch format {
	case "number_with_commas":
		return sign + databaseFormulaGroupThousands(digits(0, places))
	case "percent":
		return sign + digits(2, places) + "%"
	case "bitcoin":
		return "₿" + sign + databaseFormulaGroupThousands(digits(0, places))
	}
	currency, ok := databaseFormulaCurrencyFormats[format]
	if !ok {
		return plain
	}
	if places < 0 {
		places = currency.decimals
	}
	prefix := currency.prefix
	if korean, ok := workspaceExportKoreanCurrencyPrefixes[format]; ok && strings.HasPrefix(strings.ToLower(document.Language), accountLanguageKo) {
		prefix = korean
	}
	return sign + prefix + databaseFormulaGroupThousands(digits(0, places))
}
