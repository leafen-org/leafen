package app

import "strings"

// A CSV's numbers read each as the same words typed into a cell
// (written_number.go), its unit left out ("2시간" 2), in its column's decimal
// mark, as the CSV window reads them (web/src/lib/csvNumbers.ts). A file from
// another program is written in that program's marks, not its importer's, so
// the column says which its decimal mark is (decimal_mark.go): with a "0.125"
// in it "1.234" is 1.234 whoever brings it, with a "169,64" 1234. Only a
// column whose cells all read two ways is read as its importer writes
// numbers, which the window says (decimalComma and spacedThousands,
// csvDecimalComma and csvSpacedThousands); one holding both kinds reads each
// cell as it shows, the rest as its importer writes. Read the importer's way
// whatever the cells said, a "0.125" from another program came in as 125 for
// one who writes a decimal comma, saying nothing.

// workspaceImportCSVNumberMarks is how a number column of these cells reads,
// brought by one who writes numbers with marks.
func workspaceImportCSVNumberMarks(cells []string, marks numberMarks) numberMarks {
	return marks.in(func(yield func(string) bool) {
		for _, cell := range cells {
			number, _ := workspaceImportCSVWithoutCurrency(cell)
			for text := range writtenNumberTexts(number) {
				if !yield(text) {
					return
				}
			}
		}
	})
}

// workspaceImportCSVWithoutCurrency is a cell's number without its currency
// ("₩１９，５００" "19,500", "SGD320.00" "320.00", and "SEK", whose E would be
// an exponent), nor the point that ends a shortened word ("Rs.1,234" 1234, not
// the 0.1234 a cell takes from it, where whoever types it sees so); false for
// one signed twice.
func workspaceImportCSVWithoutCurrency(value string) (string, bool) {
	text := numberWordPoint.ReplaceAllString(strings.TrimSpace(asciiDigitsText(value)), "$1")
	// An amount as a ZIP's currency column holds one ("SGD320.00", "CHF -12.25").
	if amount := workspaceImportCSVAmountPattern.FindStringSubmatch(text); amount != nil && workspaceImportCSVAmountSigns[amount[1]] != "" {
		return amount[2] + amount[3], true
	}
	match := workspaceImportCSVCurrencyPattern.FindStringSubmatch(text)
	if match == nil {
		return text, true
	}
	return match[1] + match[2] + match[3], match[1] == "" || match[2] == ""
}
