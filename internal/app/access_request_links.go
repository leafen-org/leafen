package app

import (
	"context"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/servicelinks"
)

// A page's request for access is told beyond the pages too (servicelinks'
// requests): each approver its inbox tells hears of it where they talk —
// the messenger's direct message —, and their answer there is decided as
// their answer in the inbox is (decideAccessRequestAs), by the page's
// sharing rules and their own access.

// tellPageAccessRequest tells a page's request, once it is kept, to the
// services that tell people.
func tellPageAccessRequest(page *core.Record, request storedAccessRequest, approvers []string) {
	tellAccessRequest(request, pageLinkKindPage, page.GetString("title"), pagePathPrefix+page.Id, approvers)
}

// tellAccessRequest tells a request for a page or a database (kind) by its
// title and address.
func tellAccessRequest(request storedAccessRequest, kind, title, address string, approvers []string) {
	role := servicelinks.Reader
	switch request.Role {
	case publicMutationRoleComment:
		role = servicelinks.Commenter
	case publicMutationRoleEdit:
		role = servicelinks.Writer
	}
	servicelinks.Server().TellRequest(context.Background(), servicelinks.Request{
		Service: account.AppPages, ID: request.ID, Address: address, Kind: kind, Title: title,
		Requester: request.RequesterID, Role: role, Message: request.Message, Grantors: approvers,
	})
}

// decidePageLinkRequest answers a page's request as its approver answered it
// in another service.
func decidePageLinkRequest(ctx context.Context, grantor account.Identity, id string, approve bool) error {
	app, err := serviceLinksServing()
	if err != nil {
		return err
	}
	_, err = decideAccessRequestAs(ctx, app, grantor.UserID, id, approve, "")
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errAccessRequestNotFound):
		return servicelinks.Refusal{Reason: servicelinks.Deleted, Code: errorCodeAccessRequestNotFound, Message: "This request is no longer asked."}
	case errors.Is(err, errAccessRequestDecided):
		return servicelinks.Refusal{Reason: servicelinks.Failed, Code: errorCodeAccessRequestDecided, Message: "This request was answered already."}
	}
	if refusal, _ := pageLinkShareRefusal(err); refusal != nil {
		return *refusal
	}
	return err
}
