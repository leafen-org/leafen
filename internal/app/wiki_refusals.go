package app

// What a refused wiki change or page verification says to fix
// (request_refusal.go): the field and why after "Check the wiki request.",
// and for a page in a state the change can't start from — already a wiki,
// inside one, a database, busy with another operation — that state after
// "The operation can't be applied in the current wiki state." A route keeps
// its status and code.

// wikiRefused refuses a wiki request for the reason given.
func wikiRefused(format string, args ...any) error {
	return refuse(errWikiInvalid, format, args...)
}

// wikiStateRefused refuses a wiki change for the page's state given.
func wikiStateRefused(format string, args ...any) error {
	return refuse(errWikiConflict, format, args...)
}

// The revision a change was read at that moved since, with where it is read
// again: a wiki change names the page's wikiRevision, which the page's own
// read leaves out while it is 0, and a verification its own revision
// (2026-12-02: an agent sent the page's revision and cursor, and each time
// was told only to load it again).
var (
	errWikiRevisionMoved = refuse(errWikiRevisionChanged, "expectedRevision is the page's wikiRevision as GET /pages/{pageId} reads it now "+
		"(send 0 where it isn't there, before the page was ever a wiki), not its revision or cursor")
	errVerificationRevisionMoved = refuse(errWikiRevisionChanged, "expectedRevision is the verification's revision as "+
		"GET /pages/{pageId}/verification reads it now (/pages/{pageId}/databases/{blockId}/verification for a database)")
)

// wikiWorkspaceBusyReason says another wiki change of the workspace is under
// way, one at a time.
const wikiWorkspaceBusyReason = "another wiki change in this workspace is still running; try again when it finishes"

// errWikiPageBusy is a page a wiki change on it or a page above it holds
// until the change finishes.
var errWikiPageBusy = wikiStateRefused("a wiki change on this page or a page above it is still running; try again when it finishes")

func wikiMutationInputRefusal(input wikiMutationInput) error {
	switch {
	case input.RequestID == "" || len([]rune(input.RequestID)) > maxWikiMutationRequestIDRunes:
		return wikiRefused("requestId is a new id of yours, 1–%d characters, so the same change sent again isn't made twice",
			maxWikiMutationRequestIDRunes)
	case input.ExpectedRevision < 0:
		return wikiRefused("expectedRevision is the page's wikiRevision as GET /pages/{pageId} reads it, 0 or more")
	case !validWikiOperation(input.Operation):
		return wikiRefused("operation is %s or %s, not %q", wikiOperationConvert, wikiOperationUndo, input.Operation)
	}
	return nil
}
