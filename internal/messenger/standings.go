package messenger

import (
	"context"

	"leafen.org/leafen/internal/account"
)

// Standings is how the server's accounts stand in the messenger
// (app.Service's Standings): a member of any workspace is one of its
// people, someone in channels alone its guest.
func (service *Service) Standings() account.Standings {
	return account.Standings{
		Of: func(ctx context.Context, userIDs []string) (map[string]account.Standing, error) {
			data := service.Data()
			if data == nil {
				return nil, errNotOpen
			}
			members, err := data.MembersByAccount(ctx, userIDs)
			if err != nil {
				return nil, err
			}
			standings := map[string]account.Standing{}
			for id, member := range members {
				standings[id] = account.StandsAsGuest
				if member {
					standings[id] = account.StandsAsMember
				}
			}
			return standings, nil
		},
		Version: func(ctx context.Context) (string, error) {
			data := service.Data()
			if data == nil {
				return "", errNotOpen
			}
			return data.MembersVersion(ctx)
		},
	}
}
