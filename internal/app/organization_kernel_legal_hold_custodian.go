package app

// The one way a legal hold judges its custodians' pages
// (legal_hold_custodian_pages.go), for the organization module's own checks
// before a permanent deletion to judge them as the core's do, and its list
// and export of a hold's pages to find the same ones.
var (
	LegalHoldCustodianKeepsPageSQL      = legalHoldCustodianKeepsPageSQL
	LegalHoldCustodianKeepsWorkspaceSQL = legalHoldCustodianKeepsWorkspaceSQL
	LegalHoldCustodianPageTermsSQL      = legalHoldCustodianPageTermsSQL
	LegalHoldPagePathSQL                = legalHoldPagePathSQL
	LegalHoldPageScopeKeepsSQL          = legalHoldPageScopeKeepsSQL
	LegalHoldPageTreeSQL                = legalHoldPageTreeSQL
	LegalHoldMovedPagesInSQL            = legalHoldMovedPagesInSQL
	LegalHoldMovedPagesWorkspacesSQL    = legalHoldMovedPagesWorkspacesSQL
	HeldCommentsKeepWorkspaceSQL        = heldCommentsKeepWorkspaceSQL
)
