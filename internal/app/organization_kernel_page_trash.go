package app

// PageInTrashPathSQL holds while the page the expression names is in the
// trash, as the trash's one rule has it for every read of a page: in it
// itself (pageInTrashSQL) — a database's row by its row's trash or its
// database's — or under a page or database item that is, as a sub-page and a
// database's rows go there with the page or database holding them
// (pageOutOfTrashPathSQL). The organization module's evidence export leaves
// out the pages in the trash, and what is on them, by it, a legal hold's
// export says by it which of the pages it keeps are in the trash, and the
// server console's workspace content marks a page in the trash by it. The
// expression is a bound value or a column of the outer query qualified by
// its own alias.
func PageInTrashPathSQL(pageIDExpression string) string {
	return `(NOT ` + pageOutOfTrashPathSQL(pageIDExpression) + `)`
}

// FileReferenceInTrashPathSQL holds while the page a file's reference shows
// it on (productFileReferenceShownPageSQL) is in the trash by that one rule:
// a file every page showing it holds in the trash is in the trash with them,
// and the evidence export leaves it out by it. The alias names a reference
// of the outer query.
func FileReferenceInTrashPathSQL(referenceAlias string) string {
	return PageInTrashPathSQL(productFileReferenceShownPageSQL(referenceAlias))
}

// FileReferenceShownPageSQL names the page a file's reference shows it on
// (productFileReferenceShownPageSQL): a database item's value, icon or
// comment on the item, anything else on the page the reference names. The
// evidence export names a file item by it, as its comment items name a
// comment on a database item by the item. The alias names a reference of the
// outer query.
func FileReferenceShownPageSQL(referenceAlias string) string {
	return productFileReferenceShownPageSQL(referenceAlias)
}
