package messenger

import (
	"context"

	"leafen.org/leafen/internal/storedfiles"
)

// Released hands the large-file folder's clean-up the keys the messenger's
// records let go of, as messenger.db writes them down (store's
// stepReleasedKeys): the clean-up asks HoldsStored of these each hour,
// rather than of every byte the messenger keeps, and forgets them once it
// has. While its file isn't open the answer is an error, which keeps them
// for the next hour.
func (service *Service) Released() storedfiles.Released {
	return storedfiles.Released{
		Taken: func(ctx context.Context, after int64, most int) ([]storedfiles.Release, error) {
			data := service.Data()
			if data == nil {
				return nil, errNotOpen
			}
			kept, err := data.ReleasedKeys(ctx, after, most)
			if err != nil {
				return nil, err
			}
			taken := make([]storedfiles.Release, 0, len(kept))
			for _, release := range kept {
				taken = append(taken, storedfiles.Release{Seq: release.Seq, Key: release.Key})
			}
			return taken, nil
		},
		Done: func(ctx context.Context, seqs []int64) error {
			data := service.Data()
			if data == nil {
				return errNotOpen
			}
			return data.ForgetReleased(ctx, seqs)
		},
	}
}
