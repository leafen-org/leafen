package v3

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"leafen.org/leafen/internal/drive/mediafacts"
)

// What a picture or a film says of itself (mediafacts), read once for each
// content after it is in, beside the search's texts, and kept with it for
// every version and copy that holds it: imageMediaMetadata and
// videoMediaMetadata.

const (
	mediaTurn  = 20
	mediaTries = 3
)

// wantMedia has a new version's facts read, where its type has any.
func wantMedia(ctx context.Context, q querier, blob, mimeType string) error {
	if !mediafacts.Reads(mimeType) {
		return nil
	}
	_, err := q.ExecContext(ctx, `INSERT INTO media_facts (blob, mime_type, created_time) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, blob, mimeType, Now())
	return err
}

// readMedia reads the facts of the next few, saying whether more are left.
func (api *API) readMedia(ctx context.Context) (bool, error) {
	if api.files == nil {
		return false, nil
	}
	db := api.store.DB()
	rows, err := db.QueryContext(ctx, `SELECT blob, mime_type FROM media_facts WHERE facts IS NULL AND tries < ? ORDER BY tries, blob LIMIT ?`, mediaTries, mediaTurn)
	if err != nil {
		return false, err
	}
	type unread struct{ blob, mimeType string }
	var all []unread
	for rows.Next() {
		var one unread
		if err := rows.Scan(&one.blob, &one.mimeType); err != nil {
			rows.Close()
			return false, err
		}
		all = append(all, one)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}
	for _, one := range all {
		facts, err := api.factsOf(ctx, one.blob, one.mimeType)
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		if err != nil {
			_, err = db.ExecContext(ctx, `UPDATE media_facts SET tries = tries + 1 WHERE blob = ?`, one.blob)
		} else {
			_, err = db.ExecContext(ctx, `UPDATE media_facts SET facts = ? WHERE blob = ?`, facts, one.blob)
		}
		if err != nil {
			return false, err
		}
	}
	return len(all) == mediaTurn, nil
}

func (api *API) factsOf(ctx context.Context, blob, mimeType string) (string, error) {
	content, err := api.openContent(ctx, blob)
	if err != nil {
		return "", err
	}
	defer content.Close()
	var size int64
	if err := api.store.DB().QueryRowContext(ctx, `SELECT size FROM revisions WHERE blob = ? LIMIT 1`, blob).Scan(&size); err != nil {
		return "", err
	}
	facts, err := mediafacts.Read(&archiveReader{from: content}, size, mimeType)
	if err != nil {
		return "", err
	}
	text, err := json.Marshal(facts)
	return string(text), err
}

// addMedia writes a file's facts on its resource, a picture's beside its
// size: the size the drive measured for its picture stands.
func (item *file) addMedia(resource *fileWire) {
	var facts struct {
		Image *imageMediaMetadataWire `json:"image"`
		Video *struct {
			Width          *float64 `json:"width"`
			Height         *float64 `json:"height"`
			DurationMillis *float64 `json:"durationMillis"`
		} `json:"video"`
	}
	if !item.Media.Valid || json.Unmarshal([]byte(item.Media.String), &facts) != nil {
		return
	}
	if image := facts.Image; image != nil && *image != (imageMediaMetadataWire{}) {
		if shown := resource.ImageMediaMetadata; shown != nil {
			image.Width, image.Height = shown.Width, shown.Height
		}
		resource.ImageMediaMetadata = image
	}
	if video := facts.Video; video != nil && (video.Width != nil || video.Height != nil || video.DurationMillis != nil) {
		resource.VideoMediaMetadata = &videoMediaMetadataWire{Width: video.Width, Height: video.Height}
		if video.DurationMillis != nil {
			resource.VideoMediaMetadata.DurationMillis = strconv.FormatInt(int64(*video.DurationMillis), 10)
		}
	}
}

// forgetMedia lets go of the facts of contents no version holds any more.
func (api *API) forgetMedia(ctx context.Context, now time.Time) error {
	return api.walk(ctx, "media_facts", "blob", now.Add(-24*time.Hour).UTC().Format(timeLayout),
		`NOT EXISTS (SELECT 1 FROM revisions r WHERE r.blob = media_facts.blob) AND NOT EXISTS (SELECT 1 FROM purged_revisions r WHERE r.blob = media_facts.blob)`)
}
