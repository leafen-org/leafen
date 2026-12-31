package app

import (
	"strings"

	"leafen.org/leafen/internal/countwords"
)

// The report's sections on what the plan made of the source's structure:
// what it merged, renamed and mapped, the values it preserved as text, and
// the databases whose views are to be made again. A database or a property
// closed to some who read the report is counted, never named
// (notion_migration_told_report.go).

// renderNotionMigrationReportStructure writes the structure changes and the
// preserved values, and gives the source's databases by their keys.
func renderNotionMigrationReportStructure(
	line func(string, ...any), language string, text map[string]string, plan notionMigrationPlan, summary notionMigrationSummary,
	told *notionMigrationPlanTold, name func(string) string,
) map[string]notionMigrationDatabase {
	databases, properties, plannedDatabases := notionMigrationReportSources(summary, plan)
	structure, preserved := []string{}, []string{}
	skippedPages, skippedDatabases, moved := 0, 0, 0
	unsaid, preservedUnsaid := 0, 0
	for _, page := range plan.Pages {
		if page.Action == "skip" {
			skippedPages++
		}
		if strings.TrimSpace(page.ParentSourceID) != "" {
			moved++
		}
	}
	for _, planned := range plannedDatabases {
		key := notionMigrationSourceKey(planned.SourceID)
		source, open := databases[key], told.database(planned.SourceID)
		switch planned.Action {
		case "skip":
			skippedDatabases++
			continue
		case "merge":
			if !open {
				unsaid++
				break
			}
			structure = append(structure, countwords.Sprintf(text["merged"], name(source.Title), name(databases[notionMigrationSourceKey(planned.Into)].Title)))
		}
		if title := strings.TrimSpace(planned.Title); title != "" && title != source.Title && !open {
			unsaid++
		} else if title != "" && title != source.Title {
			structure = append(structure, countwords.Sprintf(text["renamed"], name(source.Title), name(title)))
		}
		if strings.TrimSpace(planned.ParentSourceID) != "" {
			moved++
		}
		for _, entry := range planned.Properties {
			property := properties[key+"/"+notionMigrationPropertyKey(entry.SourceID)]
			words := notionMigrationReportWords
			named, _ := told.property(planned.SourceID, entry.SourceID)
			switch entry.Action {
			case "preserve":
				if !named {
					preservedUnsaid++
					continue
				}
				preserved = append(preserved, countwords.Sprintf(text["preservedRow"], name(source.Title), words(property.Name), words(notionMigrationPlannedName(entry.Name, property.Name))))
			case "map":
				target := notionMigrationPlannedName(entry.Name, property.Name)
				kind := cmpOr(strings.TrimSpace(entry.Type), property.LeafenType)
				if target == property.Name && kind == property.LeafenType {
					continue
				}
				if named {
					structure = append(structure, countwords.Sprintf(text["property"], name(source.Title),
						words(property.Name)+" ("+notionMigrationTypeName(language, property.LeafenType)+")", words(target)+" ("+notionMigrationTypeName(language, kind)+")"))
				} else {
					unsaid++
				}
			}
		}
	}
	merges, mergesUnsaid := notionMigrationOptionMergeLines(language, plan, summary, told, name)
	beside, besideUnsaid := notionMigrationComputedBesideLines(language, summary, told, name)
	structure, unsaid = append(append(structure, merges...), beside...), unsaid+mergesUnsaid+besideUnsaid
	if skippedPages > 0 {
		structure = append([]string{countwords.Sprintf(text["skippedPages"], skippedPages)}, structure...)
	}
	if skippedDatabases > 0 {
		structure = append([]string{countwords.Sprintf(text["skippedDbs"], skippedDatabases)}, structure...)
	}
	if moved > 0 {
		structure = append(structure, countwords.Sprintf(text["movedItems"], moved))
	}
	// Each list cut, the rest counted (notion_migration_report_budget.go).
	if len(structure) > 0 {
		line("")
		line("## %s", text["structure"])
		writeNotionMigrationReportList(line, text["more"], structure, unsaid)
	}
	if len(preserved) > 0 {
		line("")
		line("## %s", text["preserved"])
		writeNotionMigrationReportList(line, text["more"], preserved, preservedUnsaid)
	}
	return databases
}

// renderNotionMigrationReportViews writes the databases whose views Notion
// didn't give.
func renderNotionMigrationReportViews(
	line func(string, ...any), language string, text map[string]string, plan notionMigrationPlan, summary notionMigrationSummary,
	told *notionMigrationPlanTold, databases map[string]notionMigrationDatabase, name func(string) string,
) {
	viewsUnavailable := map[string]bool{}
	for _, issue := range summary.Issues {
		if issue.Code == notionImportIssueViewsUnavailable {
			viewsUnavailable[notionMigrationSourceKey(issue.SourceID)] = true
		}
	}
	views := newNotionMigrationReportGrouping()
	for _, planned := range plan.Databases {
		if key := notionMigrationSourceKey(planned.SourceID); planned.Action == "import" && viewsUnavailable[key] {
			if !told.database(planned.SourceID) {
				views.unsaid("unknown", 1)
				continue
			}
			views.add("unknown", name(databases[key].Title), 1)
		}
	}
	if len(views.order) > 0 {
		line("")
		line("## %s", text["views"])
		writeNotionMigrationReportGroups(line, language, 0, views.list(nil, func(group *notionMigrationReportGroup) {
			group.Say = countwords.Sprintf(text["viewUnknownGroup"], group.Count)
			if len(group.Items) == 0 {
				group.One = group.Say
			} else if group.Total == 1 {
				group.One = countwords.Sprintf(text["viewUnknown"], group.Items[0])
			}
		}))
		line("")
		line("%s", text["viewNote"])
	}
}
