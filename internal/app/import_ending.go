package app

import "strings"

// How an import ended is said in one place, for its notice and mail, the
// window it ends in, its row under Completed, its report page and what an
// API or MCP caller reads. "Nothing differs" is said only of an import that
// was checked against its source, found the same there, and left nothing
// out: a move whose check found no difference once said so over eight lines
// of what it couldn't bring.

// importEndingNames is how many of the files that became no page an end names.
const importEndingNames = 3

// importEnding is what an import's end comes to.
type importEnding struct {
	// Compared is an import checked against its source, and Differ how many
	// things that check found different.
	Compared bool
	Differ   int
	// LeftOut is how many things couldn't come as they were, and LeftKnown
	// whether that was counted (a move from before it was isn't).
	LeftOut   int
	LeftKnown bool
	// ToChoose is how many automations and buttons came in whole, with
	// something for whoever imported them to choose again (import_left_to_choose.go).
	ToChoose int
	// Other is how many of the files became no page, and OtherNames the first
	// of their names (workspace_import_batch_other_files.go).
	Other      int
	OtherNames []string
	// NotGiven is how many of those Notion didn't give the connection
	// (notion_import_not_given.go), to look at before Notion is closed.
	NotGiven int
}

// whole says nothing differs from the source and nothing was left out of it.
func (ending importEnding) whole() bool {
	return ending.Compared && ending.Differ == 0 && ending.LeftKnown && ending.LeftOut == 0 && ending.ToChoose == 0 && ending.Other == 0
}

// said is that end in a sentence, none for one with nothing to say: an import
// with nothing to check against its source that brought all it had, or one
// whose left out things weren't counted and whose check found nothing. It
// names Notion, which a move from another tool says by that tool's name
// (moveSourceSentence, noticeSaidLine).
func (ending importEnding) said() saidWords {
	said := saidWords{}
	switch {
	case ending.Differ > 0 && ending.LeftOut > 0:
		said = saysImportEndingBoth(ending.Differ, saidCount(ending.LeftOut))
	case ending.Differ > 0:
		said = saysImportEndingDiffers(ending.Differ)
	case ending.LeftOut > 0:
		said = saysImportEndingLeft(ending.LeftOut)
	case ending.whole():
		said = saysImportEndingSame
	}
	if ending.LeftOut > 0 && ending.NotGiven > 0 {
		said = saidSentences(said, saysImportEndingNotGiven(ending.NotGiven))
	}
	if ending.ToChoose > 0 {
		said = saidSentences(said, saysImportEndingChoose(ending.ToChoose))
	}
	return saidSentences(ending.othersSaid(), said)
}

// othersSaid names the files that became no page, the first few of many.
func (ending importEnding) othersSaid() saidWords {
	if ending.Other < 1 {
		return saidWords{}
	}
	names := saidText(strings.Join(ending.OtherNames, ", "))
	if more := ending.Other - len(ending.OtherNames); more > 0 {
		names = saysImportEndingNamesMore(names, saidCount(more))
	}
	return saysImportEndingOther(ending.Other, names)
}

// saidWithReport is a move's end as its notice says it, with what its report
// is read for.
func (ending importEnding) saidWithReport() saidWords {
	said := ending.said()
	switch {
	case said.nothing():
		return saysMigrationDoneLine
	case ending.whole():
		return saidSentences(said, saysImportEndingReport)
	}
	return saidSentences(said, saysImportEndingWhere)
}

// notionMigrationEnding is a run's end, by its report: its check against the
// source, which a move of pages alone has nothing to compare in, and what the
// report counts as not moved (renderNotionMigrationReportNotMoved).
func notionMigrationEnding(report notionMigrationRunReport) importEnding {
	ending := importEnding{}
	if verify := report.Verify; verify != nil {
		ending.Compared, ending.Differ, ending.NotGiven = notionMigrationVerifyCompared(verify), verify.RemainingTotal, verify.NotGiven
	}
	if report.LeftOut != nil {
		ending.LeftOut, ending.LeftKnown = *report.LeftOut, true
	}
	return ending
}

// workspaceImportEnding is a file's import's end: nothing of it is checked
// against the file, so it says what the file has that didn't come in, or
// nothing.
func workspaceImportEnding(payload workspaceImportJobPayload) importEnding {
	others, names := payload.LeftOut.named(workspaceImportLeftOutOtherFiles, importEndingNames)
	left, choose := payload.LeftOut.Count-others, 0
	for _, kind := range payload.LeftOut.Kinds {
		if workspaceImportToChoose(kind.What) {
			left, choose = left-kind.Count, choose+kind.Count
		}
	}
	if payload.MissingFiles != nil {
		left += payload.MissingFiles.Files
	}
	for _, column := range payload.CSVUnread {
		left += column.Cells
	}
	return importEnding{LeftOut: left, LeftKnown: true, ToChoose: choose, Other: others, OtherNames: names}
}
