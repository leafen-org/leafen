package app

// A formula's value holds at most 1,000 list items, or as many as the lists
// it read of properties hold together — a relation's pages, which a view and a
// rollup count whole: at 1,000 a formula through a relation of 3,000 pages
// failed, with no value, where the rollups beside it counted every page, and
// at the longest list alone one through two relations, whose pages' own pages
// stand in lists of a list, failed past as many of them. A list it makes of
// what it holds itself (its own [...], a text's pieces) stays bounded as
// before. The editor reads them the same way (formulaValues.ts
// formulaListItemsRead).

// readList is a property's value as the formula reads it on a page, the list
// items its values may hold raised by as many as that value holds, once.
func (environment *databaseFormulaEnvironment) readList(pageID, name string, value any) any {
	if list, ok := value.([]any); ok && len(list) > 0 {
		key := pageID + "\x00" + name
		if !environment.listsRead[key] {
			if environment.listsRead == nil {
				environment.listsRead = map[string]bool{}
			}
			environment.listsRead[key] = true
			environment.listItems += len(list)
		}
	}
	return value
}

// budget is databaseFormulaBudgetOf with the list items the properties the
// formula read hold, when more.
func (environment *databaseFormulaEnvironment) budget(value any) error {
	return databaseFormulaBudgetOf(value, max(maxDatabaseFormulaListItems, environment.listItems))
}

// databaseFormulaBudgetOf fails a value with more list items than listItems,
// deeper lists or more text than a formula may hold.
func databaseFormulaBudgetOf(value any, listItems int) error {
	items, text := 0, 0
	var visit func(any, int) error
	visit = func(current any, depth int) error {
		if depth > maxDatabaseFormulaListDepth {
			return errDatabaseFormulaInvalid
		}
		switch typed := current.(type) {
		case []any:
			items += len(typed)
			if items > listItems {
				return errDatabaseFormulaInvalid
			}
			for _, item := range typed {
				if err := visit(item, depth+1); err != nil {
					return err
				}
			}
			return nil
		case string:
			text += databaseFormulaTextLength(typed)
		case databaseFormulaDate:
			text += databaseFormulaTextLength(typed.Text)
		case databaseFormulaRichText:
			for _, span := range typed {
				text += databaseFormulaTextLength(span.Text) + databaseFormulaTextLength(span.Link)
			}
		case databaseFormulaReference:
			text += databaseFormulaTextLength(typed.ID) + databaseFormulaTextLength(typed.Name)
		}
		if text > maxDatabaseFormulaValueText {
			return errDatabaseFormulaInvalid
		}
		return nil
	}
	return visit(value, 0)
}
