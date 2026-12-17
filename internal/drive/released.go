package drive

import (
	"context"
	"encoding/json"

	"leafen.org/leafen/internal/storedfiles"
)

// Released hands the stored files' clean-up the keys the drive's records let
// go of, as drive.db writes them down (store's releasedBlobs): the clean-up
// asks the drive's Holds of these each hour, rather than of every byte the
// drive keeps, and forgets them once it has. While the drive's file isn't
// open the answer is an error, which keeps them for the next hour.
func (service *Service) Released() storedfiles.Released {
	return storedfiles.Released{
		Taken: func(ctx context.Context, after int64, most int) ([]storedfiles.Release, error) {
			data, err := service.opened()
			if err != nil {
				return nil, err
			}
			rows, err := data.DB().QueryContext(ctx,
				`SELECT seq, key FROM released_blobs WHERE seq > ? ORDER BY seq LIMIT ?`, after, most)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			taken := []storedfiles.Release{}
			for rows.Next() {
				release := storedfiles.Release{}
				if err := rows.Scan(&release.Seq, &release.Key); err != nil {
					return nil, err
				}
				taken = append(taken, release)
			}
			return taken, rows.Err()
		},
		Done: func(ctx context.Context, seqs []int64) error {
			data, err := service.opened()
			if err != nil {
				return err
			}
			encoded, err := json.Marshal(seqs)
			if err != nil {
				return err
			}
			_, err = data.DB().ExecContext(ctx,
				`DELETE FROM released_blobs WHERE seq IN (SELECT value FROM json_each(?))`, string(encoded))
			return err
		},
	}
}
