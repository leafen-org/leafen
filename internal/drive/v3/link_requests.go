package v3

import (
	"context"
	"errors"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/servicelinks"
)

// An item's request for access is told beyond the drive too
// (servicelinks' requests): each person who may share the item hears of it
// where they talk — the messenger's direct message —, and their answer there
// is the drive's own (resolveOn), by its sharing rules and their access, as
// accessproposals.resolve is.

// tellRequests tells the requests made for an item, once kept, to the
// services that tell people: those for the asker themselves, which say
// whom they are for as the item's own screen does.
func (api *API) tellRequests(ctx context.Context, person member, id string, made []string) {
	db := api.store.DB()
	item, err := loadFile(ctx, db, person, id)
	if err != nil {
		return
	}
	people, err := api.keepers(ctx, db, item)
	if err != nil || len(people) == 0 {
		return
	}
	kind, address := linkPlace(item)
	for _, one := range made {
		asked, err := api.loadProposal(ctx, db, one)
		if err != nil || asked.recipient != "" || asked.address != "" || asked.groupID != "" {
			continue
		}
		servicelinks.Server().TellRequest(ctx, servicelinks.Request{
			Service: "drive", ID: one, Address: address, Kind: kind, Title: item.Name,
			Requester: person.UserID, Role: servicelinks.Role(asked.role), Message: asked.message, Grantors: people,
		})
	}
}

// tellAnswer tells the services that tell people that a request for access
// was answered, once the answer is kept and unless whoever answered said not
// to tell: the asker alone, not one it was asked for.
func (api *API) tellAnswer(ctx context.Context, person member, proposalID string, wanted resolveAccessProposalRequestWire) {
	if !wanted.tells() {
		return
	}
	db := api.store.DB()
	asked, err := api.loadProposal(ctx, db, proposalID)
	if err != nil || !asked.resolved || asked.recipient != "" || asked.address != "" || asked.groupID != "" {
		return
	}
	item, err := loadFile(ctx, db, person, asked.fileID)
	if err != nil {
		return
	}
	kind, address := linkPlace(item)
	servicelinks.Server().TellAnswer(ctx, servicelinks.Answer{Service: "drive", Address: address, Kind: kind, Title: item.Name,
		Requester: asked.requester, Decider: person.UserID, Approved: wanted.Action == "ACCEPT", Message: strings.TrimSpace(wanted.Message)})
}

// linkPlace is what an item is to a link to it, and its address.
func linkPlace(item *file) (kind, address string) {
	if item.MimeType == FolderType {
		return "folder", "/drive/folders/" + item.ID
	}
	return "file", "/drive/file/d/" + item.ID + "/view"
}

// linkDecide answers a request for access as the person who may share its
// item answered it in another service: accepted with the role asked for, or
// denied, the asker told as the drive tells them.
func (api *API) linkDecide(ctx context.Context, grantor member, proposalID string, approve bool) error {
	refused := func(err error) error {
		var said *apiError
		if errors.As(err, &said) {
			return linkRefusal(said)
		}
		return err
	}
	if err := api.serviceAllows(ctx, grantor.UserID, grantor.Key()); err != nil {
		return refused(err)
	}
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	asked, err := api.loadProposal(ctx, tx, proposalID)
	if err != nil {
		return servicelinks.Refusal{Reason: servicelinks.Deleted, Code: "notFound", Message: "This request is no longer asked."}
	}
	wanted := resolveAccessProposalRequestWire{Action: "DENY"}
	if approve {
		wanted.Action = "ACCEPT"
	}
	if err := api.resolveOn(ctx, tx, grantor, asked.fileID, proposalID, wanted); err != nil {
		return refused(err)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	api.tellAnswer(ctx, grantor, proposalID, wanted)
	return nil
}

// LinkDecideAs is linkDecide for the grantor as the request that answers
// carries them.
func (api *API) LinkDecideAs(ctx context.Context, grantor account.Identity, proposalID string, approve bool) error {
	person, err := api.join(ctx, grantor)
	if err != nil {
		return err
	}
	return api.linkDecide(ctx, person, proposalID, approve)
}
