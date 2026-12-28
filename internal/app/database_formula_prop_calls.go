package app

import "unicode"

// databaseFormulaPropCall is a complete prop("name") call of an expression:
// the name it reads, and where, in runes, the call and its quoted argument
// start and end.
type databaseFormulaPropCall struct {
	Name                                   string
	Related                                bool
	Start, ArgumentStart, ArgumentEnd, End int
}

// databaseFormulaPropCalls finds the complete prop("name") calls of an
// expression, of the page the formula is on, the way the evaluator reads them.
func databaseFormulaPropCalls(characters []rune) []databaseFormulaPropCall {
	own := []databaseFormulaPropCall{}
	for _, call := range databaseFormulaEveryPropCall(characters) {
		if !call.Related {
			own = append(own, call)
		}
	}
	return own
}

// databaseFormulaEveryPropCall is databaseFormulaPropCalls with those of a
// page the formula holds, page.prop("name"), too.
func databaseFormulaEveryPropCall(characters []rune) []databaseFormulaPropCall {
	calls := []databaseFormulaPropCall{}
	skipSpace := func(position int) int {
		for position < len(characters) && unicode.IsSpace(characters[position]) {
			position++
		}
		return position
	}
	for index := 0; index < len(characters); {
		current := characters[index]
		if current == '"' || current == '\'' {
			_, end, ok := databaseFormulaStringLiteral(characters, index)
			if !ok {
				break
			}
			index = end
			continue
		}
		// A prop() in a comment is not read, nor a quote in one.
		if end := databaseFormulaCommentEnd(characters, index); end >= 0 {
			index = end
			continue
		}
		if !databaseFormulaIdentifierRune(current, false) {
			index++
			continue
		}
		start := index
		index++
		for index < len(characters) && databaseFormulaIdentifierRune(characters[index], true) {
			index++
		}
		if string(characters[start:index]) != "prop" {
			continue
		}
		previous := start - 1
		for previous >= 0 && unicode.IsSpace(characters[previous]) {
			previous--
		}
		open := skipSpace(index)
		if open >= len(characters) || characters[open] != '(' {
			continue
		}
		argument := skipSpace(open + 1)
		value, end, ok := databaseFormulaStringLiteral(characters, argument)
		if !ok {
			continue
		}
		closing := skipSpace(end)
		if closing >= len(characters) || characters[closing] != ')' {
			continue
		}
		calls = append(calls, databaseFormulaPropCall{
			Name: value, Related: previous >= 0 && characters[previous] == '.', Start: start, ArgumentStart: argument, ArgumentEnd: end, End: closing + 1,
		})
		index = closing + 1
	}
	return calls
}
