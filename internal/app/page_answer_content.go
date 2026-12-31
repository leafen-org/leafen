package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A page's record says content only where it holds the page's whole text: the
// text kept with the page itself, or "" for a page with nothing in it. A
// page's body is its blocks, which its record doesn't carry; every page with
// one answered "content": "", and an agent reading it took the page for empty
// and could write its body anew. Such an answer has no content and says
// hasContent; its body is read with GET /pages/{pageId}/markdown or
// leafen_fetch.

// pageContentAnswered is the text a page's record answers with, given whether
// its body is its blocks: none then.
func pageContentAnswered(text string, inBlocks bool) *string {
	if text == "" && inBlocks {
		return nil
	}
	return &text
}

// answerPageContent says on a page's answer what its content is, once its
// blocks can be read.
func answerPageContent(app core.App, page *core.Record, response *pageResponse) error {
	if response.Content != nil {
		return nil
	}
	contents, err := pageContentsByID(app, []string{page.Id})
	if err != nil {
		return err
	}
	inBlocks, found := contents[page.Id]
	if found && inBlocks {
		response.HasContent = boolPointer(true)
	} else if found {
		response.Content = pageContentAnswered("", false)
	}
	return nil
}

// What the operations list says of a page's record: the answer asked for its
// reader's rights alone, where the body is, and which writes its cursor is for.
func init() {
	nativeOperationNotes[nativeOperationShape("GET /pages/{id}")] = "Answers the page's own record or, with accessOnly=1, PageActionAccess: " +
		"what its reader may do with it (canEdit, canManage, canSuggest, busy). A page whose body is its blocks has no content here and says hasContent: " +
		"read its body with GET /pages/{pageId}/markdown or leafen_fetch. cursor is the baseCursor PATCH /pages/{id} and PATCH /pages/{id}/metadata take; " +
		"leafen_update_page's base_cursor is the cursor leafen_fetch gives, another number."
}
