package app

// How an import ended is said in one place, for its notice and mail, the
// window it ends in, its row under Completed, its report page and what an
// API or MCP caller reads. "Nothing differs" is said only of an import that
// was checked against its source, found the same there, and left nothing
// out: a move whose check found no difference once said so over eight lines
// of what it couldn't bring.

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
	// NotGiven is how many of those Notion didn't give the connection
	// (notion_import_not_given.go), to look at before Notion is closed.
	NotGiven int
}

// whole says nothing differs from the source and nothing was left out of it.
func (ending importEnding) whole() bool {
	return ending.Compared && ending.Differ == 0 && ending.LeftKnown && ending.LeftOut == 0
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
		return saidSentences(said, saysImportEndingNotGiven(ending.NotGiven))
	}
	return said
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
	left := payload.LeftOut.Count
	if payload.MissingFiles != nil {
		left += payload.MissingFiles.Files
	}
	for _, column := range payload.CSVUnread {
		left += column.Cells
	}
	return importEnding{LeftOut: left, LeftKnown: true}
}
