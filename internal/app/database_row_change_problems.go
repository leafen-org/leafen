package app

import "fmt"

// Why a change to a database row's page can't be made as asked
// (request_refusal.go), after the refusal's own words.

// databaseRowRevisionRead is what a row's revision is, and where it is read.
const databaseRowRevisionRead = "the row's revision as GET /database-rows/{rowId}/page reads it (row.authorityRevision)"

// databaseRowChangeProblem is why a change of one setting of a row's page
// can't be made: change names it.
func databaseRowChangeProblem(change string, revision int, bodyErr error) string {
	return firstNonempty(requestBodyProblem(change, bodyErr),
		expectedRevisionProblem("expectedAuthorityRevision", revision, 1, databaseRowRevisionRead), queryPathProblem)
}

// databaseRowActionProblem is why a row's copy, move or deletion can't be
// made.
func databaseRowActionProblem(input databaseRowPageActionInput) string {
	if problem := newIDProblem("requestId", input.RequestID, 1024); problem != "" {
		return problem
	}
	if len(input.Position) > maxGraphPositionLength {
		return identifierFieldProblem("position", input.Position, maxGraphPositionLength, false)
	}
	if problem := databaseRowActionMadeProblem(input); problem != "" {
		return problem
	}
	if input.AsHeld {
		return "asHeld doesn't go with a deletion for good: give expectedAuthorityRevision, " + databaseRowRevisionRead
	}
	return expectedRevisionProblem("expectedAuthorityRevision", input.ExpectedAuthorityRevision, 1, databaseRowRevisionRead)
}

// databaseRowActionMadeProblem is why a row's trash, restore or move can't
// have been made when it says, or "".
func databaseRowActionMadeProblem(input databaseRowPageActionInput) string {
	if _, fits := pageStateChangeAsked(input.RequestID, input.MadeMsAgo, input.After); fits {
		return ""
	}
	return fmt.Sprintf("madeMsAgo is how long ago the change was made, in milliseconds, 0 or more, and after the requestIds of up to %d changes of yours before it", maxPageStateAfter)
}

// databaseRowPresentationProblem is why a row's page can't take the icon,
// cover and style given.
func databaseRowPresentationProblem(input databaseRowPagePresentationInput, bodyErr error) string {
	if problem := requestBodyProblem("icon, cover and style change", bodyErr); problem != "" {
		return problem
	}
	if input.Icon == nil && input.IconType == nil && input.Cover == nil && input.CoverPosition == nil &&
		input.Font == nil && input.SmallText == nil && input.FullWidth == nil && input.TableOfContentsDisplay == nil {
		return "nothing to change: give icon with iconType, cover, coverPosition, font, smallText, fullWidth or tableOfContentsDisplay"
	}
	switch presentation := (pageMetadataInput{
		Icon: input.Icon, IconType: input.IconType, Cover: input.Cover, CoverPosition: input.CoverPosition, Font: input.Font,
	}); {
	case !validPagePresentationInput(presentation):
		return pagePresentationProblem
	case !validPageStyleMetadataInput(presentation):
		return pageFontProblem
	}
	return "tableOfContentsDisplay is " + pageTableOfContentsDisplayDefault + " or " + pageTableOfContentsDisplayOff
}
