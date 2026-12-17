package drive

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/drive/v3"
	"leafen.org/leafen/internal/servicelinks"
)

// Links is the drive's part in links between services (internal/servicelinks,
// v3's LinkCards, LinkReach and LinkShare): its files', folders' and shared
// drives' addresses — the drive's own and an office editor's —, what links
// show a person, who can't open one and access given by whoever put it
// there, by the drive's rules. While the drive is off or its file isn't
// open, a link shows a card no one can open, no one can open it and nothing
// is shared. One who asks is held as the drive holds their own requests
// (v3's LinkAsker): a card the drive wouldn't show them is one they can't
// open, and who can't open it isn't told them.
func (service *Service) Links() servicelinks.Provider {
	return servicelinks.Provider{
		Service: Name,
		Claims:  v3.LinkClaims,
		Cards: func(ctx context.Context, viewer account.Identity, paths []string) ([]servicelinks.Card, error) {
			if !service.linking(ctx) {
				return make([]servicelinks.Card, len(paths)), nil
			}
			if err := service.api.LinkAsker(ctx, viewer); err != nil {
				if refusal := (servicelinks.Refusal{}); errors.As(err, &refusal) {
					return make([]servicelinks.Card, len(paths)), nil
				}
				return nil, err
			}
			return service.api.LinkCards(ctx, viewer.UserID, paths)
		},
		Reach: func(ctx context.Context, asker account.Identity, path string, people []string) ([]string, error) {
			if !service.linking(ctx) {
				return people, nil
			}
			if err := service.api.LinkAsker(ctx, asker); err != nil {
				return nil, err
			}
			return service.api.LinkReach(ctx, path, people)
		},
		Share: func(ctx context.Context, share servicelinks.Share) (servicelinks.Shared, error) {
			if !service.linking(ctx) {
				return servicelinks.Shared{}, servicelinks.Refusal{Reason: servicelinks.Deleted, Code: "notFound", Message: "File not found."}
			}
			return service.api.LinkShare(ctx, share)
		},
		Decide: func(ctx context.Context, grantor account.Identity, id string, approve bool) error {
			if !service.linking(ctx) {
				return servicelinks.Refusal{Reason: servicelinks.Deleted, Code: "notFound", Message: "File not found."}
			}
			return service.api.LinkDecideAs(ctx, grantor, id, approve)
		},
	}
}

func (service *Service) linking(ctx context.Context) bool {
	return service.config.Enabled != nil && service.config.Enabled(ctx) && service.ready()
}
