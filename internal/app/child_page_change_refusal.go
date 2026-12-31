package app

import (
	"errors"
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's block goes with its page, so a change of the page around it —
// its lines deleted, cut or written over — sends the pages whose blocks it
// takes to the trash (setChildPageTrash). One of those the person may only
// view, or can't open, isn't theirs to send there: the change is refused
// whole, and says that is why and which page, on every road that makes one —
// the editor and Leafen's API (403 LEAFEN_PERMISSION_DENIED, the page named),
// an agent's tools and the Notion-compatible API (403 restricted_resource).
// Said as a page changed meanwhile, it was read again and tried again to no
// end.

// childPageRefused is that refusal. It stays an errChildPageBlockPageChange
// to a road that leaves out the pages it couldn't change and goes on.
type childPageRefused struct{ *graphRequestError }

func (refusal childPageRefused) Unwrap() []error {
	return []error{refusal.graphRequestError, errChildPageBlockPageChange}
}

// childPageChangeRefusal is why a page inside the one being changed took no
// change of its own — its trash, its restore, a place under another page —
// by how that ended (status); nil for one it took.
func childPageChangeRefusal(app core.App, actorID, pageID string, status pageMetadataMutationStatus) error {
	switch {
	case status == pageMetadataApplied:
		return nil
	case status == pageMetadataPageMissing && pageHeldForMember(app, actorID, pageID) == "":
		return refusalOnPage(childPageRefused{&graphRequestError{
			status: http.StatusForbidden, code: errorCodePermissionDenied, message: fmt.Sprintf(
				"Nothing was changed: the page %s inside this one would change with it, and you can't edit that page.", pageID),
		}}, pageID)
	}
	return errChildPageBlockPageChange
}

// childPageRefusalOf is the refusal of a change for a page inside the one it
// changes, and that page; nil for any other error.
func childPageRefusalOf(err error) (*graphRequestError, string) {
	refused, named := childPageRefused{}, pageNamingRefusal(nil)
	if !errors.As(err, &refused) || !errors.As(err, &named) {
		return nil, ""
	}
	return refused.graphRequestError, named.refusedPage()
}
