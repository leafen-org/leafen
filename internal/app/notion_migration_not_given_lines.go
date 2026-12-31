package app

import (
	"fmt"
	"strings"

	"leafen.org/leafen/internal/countwords"
)

// notionMigrationNotGiven is a page, row, database or database template an
// earlier run moved that a run's source didn't give. A template is named with
// its database: a mention of a template's page shows no name. A database
// stands for its rows, by its name and how many they are.
type notionMigrationNotGiven struct {
	Rows     int    `db:"rows"`
	Whole    bool   `db:"whole"`
	PageID   string `db:"page_id"`
	Template bool   `db:"template"`
	Name     string `db:"name"`
	Database string `db:"database"`
	// Shut says a report tells it by its page alone (notion_migration_told_report.go).
	Shut bool `db:"-"`
}

var notionMigrationNotGivenTemplateText = map[string]string{
	accountLanguageKo: "%s — %s의 템플릿",
	accountLanguageEn: "%s — a template of %s",
}

var notionMigrationNotGivenDatabaseText = map[string]map[string]string{
	accountLanguageKo: {"one": "%s — 행 %d개", "other": "%s — 행 %d개"},
	accountLanguageEn: {"one": "%s — %d row", "other": "%s — %d rows"},
}

// mention names it in a report in the person's language.
func (item notionMigrationNotGiven) mention(language string) string {
	if item.Shut {
		return notionMigrationReportPlace(cmpOr(item.Database, item.PageID), "", "")
	}
	if item.Whole {
		words := notionMigrationNotGivenDatabaseText[language]
		if words == nil {
			words, language = notionMigrationNotGivenDatabaseText[accountLanguageEn], accountLanguageEn
		}
		name := notionMigrationReportWords(strings.TrimSpace(item.Name))
		if name == "" {
			name = notionMigrationFormatsReportText[language]["untitled"]
		}
		return countwords.Sprintf(words[cmpOr(map[bool]string{true: "one"}[item.Rows == 1], "other")], name, item.Rows)
	}
	if !item.Template {
		return fmt.Sprintf(`<mention-page url="%s"/>`, item.PageID)
	}
	words, known := notionMigrationNotGivenTemplateText[language]
	if !known {
		words, language = notionMigrationNotGivenTemplateText[accountLanguageEn], accountLanguageEn
	}
	// Its name as the source's words (notionMigrationReportWords).
	name := notionMigrationReportWords(strings.TrimSpace(item.Name))
	if name == "" {
		name = notionMigrationFormatsReportText[language]["untitled"]
	}
	if item.Database == "" {
		return name
	}
	return countwords.Sprintf(words, name, fmt.Sprintf(`<mention-page url="%s"/>`, item.Database))
}

// notionMigrationNotGivenGroupText says many of them at once: the databases,
// the pages and rows, and the templates.
var notionMigrationNotGivenGroupText = map[string]map[string]string{
	accountLanguageKo: {"databases": "데이터베이스 %d개", "pages": "페이지·행 %d개", "templates": "데이터베이스 템플릿 %d개"},
	accountLanguageEn: {"databases": "%d databases", "pages": "%d pages and rows", "templates": "%d database templates"},
}

// notionMigrationNotGivenGroups are them as the report names them: the
// databases, the pages and rows, then the templates, each kind folded under
// its count.
func notionMigrationNotGivenGroups(language string, notGiven []notionMigrationNotGiven) []notionMigrationReportGroup {
	text := notionMigrationNotGivenGroupText[language]
	if text == nil {
		text = notionMigrationNotGivenGroupText[accountLanguageEn]
	}
	grouping := newNotionMigrationReportGrouping()
	for _, item := range notGiven {
		kind := map[bool]string{true: "templates", false: "pages"}[item.Template]
		if item.Whole {
			kind = "databases"
		}
		grouping.add(kind, item.mention(language), 1)
	}
	return grouping.list([]string{"databases", "pages", "templates"}, func(group *notionMigrationReportGroup) {
		group.Say = countwords.Sprintf(text[group.Key], group.Count)
		if group.Total == 1 {
			group.One = group.Items[0]
		}
	})
}
