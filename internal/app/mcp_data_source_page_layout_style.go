package app

// The styles a property's own card in a page layout takes, as the layout
// builder's card setting "스타일" offers them: a files property's tiles, and
// a number's size (Notion's, seen 2026-12-06).
var (
	databasePageLayoutFileStyles   = []string{"landscape", "portrait", "square"}
	databasePageLayoutNumberStyles = []string{"large", "small"}
	databasePageLayoutCardStyles   = append(append([]string{}, databasePageLayoutFileStyles...), databasePageLayoutNumberStyles...)
)

// mcpPageLayoutCardStyles are the styles a property of this type's card
// takes, none for any other.
func mcpPageLayoutCardStyles(propertyType string) []string {
	switch normalizeNotionDatabaseRowPagePropertyType(propertyType) {
	case graphValueTypeFiles:
		return databasePageLayoutFileStyles
	case graphValueTypeNumber:
		return databasePageLayoutNumberStyles
	}
	return nil
}

// mcpPageLayoutPropertyCard reads a page_layout property module: the
// property it names and the style its card draws it in — a files
// property's tiles (config.style: landscape, portrait or square) or a
// number's size (large or small), as the layout builder's card setting sets
// it; any other property's card takes no config.
func mcpPageLayoutPropertyCard(
	module notionMCPPageLayoutModule, named func(string) (storedMCPDataSourceProperty, error),
) (storedMCPDataSourceProperty, string, error) {
	property, err := named(module.Property)
	if err != nil || module.Config == nil {
		return property, "", err
	}
	styles := mcpPageLayoutCardStyles(property.Type)
	switch {
	case styles == nil:
		return property, "", mcpInvalid("Leafen draws property %q in its one style: config goes on a files or number property's card only", module.Property)
	case !oneOf(module.Config.Style, styles...):
		return property, "", mcpInvalid("property %q's config.style is %s, not %q", module.Property, mcpStyleChoices(styles), module.Config.Style)
	}
	return property, module.Config.Style, nil
}

// mcpPageLayoutCardConfig is a property card's config as fetch gives it:
// a files or number property's style once one of its own is set, else none.
func mcpPageLayoutCardConfig(module databasePageLayoutModule, propertyType string) *notionMCPPageLayoutStyle {
	if module.Style == "" || !oneOf(module.Style, mcpPageLayoutCardStyles(propertyType)...) {
		return nil
	}
	return &notionMCPPageLayoutStyle{Style: module.Style}
}

func mcpStyleChoices(styles []string) string {
	switch len(styles) {
	case 2:
		return styles[0] + " or " + styles[1]
	case 3:
		return styles[0] + ", " + styles[1] + " or " + styles[2]
	}
	return ""
}
