package app

// A block Notion's API gives as "unsupported" — a button, an AI block, a
// form's and the like, named only by its kind — is one Notion doesn't hand a
// connection what it holds, not one Leafen lacks: the report once said every
// block left out was "a block type Leafen doesn't have", a button among them,
// which Leafen's "/" menu makes (2026-12-09). Left out, it is said so, and one
// of a kind Leafen's pages have as said it can be made again with Leafen's
// own; a kind Notion does give that the import doesn't take stays a block
// type Leafen doesn't have.

// notionImportLeftOutBlockReason is why the import leaves a block out.
func notionImportLeftOutBlockReason(block notionProviderObject) string {
	if block.Type != "unsupported" {
		return notionImportIssueUnsupportedBlock
	}
	if notionImportNotGivenLinkTarget(block) {
		return notionImportIssueLinkNotGiven
	}
	if _, leafenHas := graphBlockTypes[notionImportIssueBlockType(block)]; leafenHas {
		return notionImportIssueBlockNotGivenRemake
	}
	return notionImportIssueBlockNotGiven
}
