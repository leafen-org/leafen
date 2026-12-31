package app

// The check counts a view's filter conditions on either side
// (compareNotionMigrationView).

// notionMigrationFilterConditions counts a Notion filter's conditions, in
// its groups too.
func notionMigrationFilterConditions(filter any) int {
	switch typed := filter.(type) {
	case []any:
		count := 0
		for _, item := range typed {
			count += notionMigrationFilterConditions(item)
		}
		return count
	case map[string]any:
		for _, conjunction := range []string{"and", "or"} {
			if terms, grouped := typed[conjunction]; grouped {
				return notionMigrationFilterConditions(terms)
			}
		}
		if typed["property"] != nil || typed["timestamp"] != nil {
			return 1
		}
	}
	return 0
}

// notionMigrationNativeFilterConditions counts a Leafen view's filter
// conditions on properties its data source has, in its groups too.
func notionMigrationNativeFilterConditions(group any, live func(string) bool) int {
	fields, _ := group.(map[string]any)
	filters, _ := fields["filters"].([]any)
	count := 0
	for _, raw := range filters {
		filter, _ := raw.(map[string]any)
		if id, _ := filter["propertyId"].(string); live(id) {
			count++
		}
	}
	groups, _ := fields["groups"].([]any)
	for _, nested := range groups {
		count += notionMigrationNativeFilterConditions(nested, live)
	}
	return count
}
