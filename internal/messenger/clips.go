package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Clips, as Slack's: an audio or a video message recorded in the messenger.
// A clip is a file like any other that says more of itself — how long it
// lasts, the shape of its sound, a still picture — named in Slack's file
// object as Slack names them (subtype slack_audio or slack_video,
// media_display_type, duration_ms, audio_wave_samples, thumb_video).

// clipMost is the longest a clip lasts, as Slack's five minutes, with a
// little over for where the recorder stops.
const clipMost = 5*time.Minute + 10*time.Second

// waveMost is the most samples a clip's sound is drawn from.
const waveMost = 200

// clipMedia is what a clip says of itself.
type clipMedia struct {
	Subtype  string `json:"subtype"`
	Duration int64  `json:"duration_ms"`
	// Samples are the loudness along the clip, each 0 to 100.
	Samples []int `json:"audio_wave_samples,omitempty"`
}

// mediaTypes are what sound and pictures that move are, by their name's
// ending; the system's own table, which differs from one to another, isn't
// asked for these.
var mediaTypes = map[string]string{"mp4": "video/mp4", "m4v": "video/mp4", "mov": "video/quicktime", "webm": "video/webm", "mkv": "video/x-matroska",
	"mp3": "audio/mpeg", "m4a": "audio/mp4", "aac": "audio/aac", "ogg": "audio/ogg", "oga": "audio/ogg", "wav": "audio/wav", "flac": "audio/flac"}

// keepClip makes a completed upload a clip.
func keepClip(writer *store.Writer, file *store.File, media clipMedia, thumb string) error {
	if (media.Subtype != "slack_audio" && media.Subtype != "slack_video") || media.Duration < 0 ||
		media.Duration > clipMost.Milliseconds() || len(media.Samples) > waveMost {
		return slackapi.Refuse("invalid_arguments")
	}
	for _, sample := range media.Samples {
		if sample < 0 || sample > 100 {
			return slackapi.Refuse("invalid_arguments")
		}
	}
	kind, ending, _ := strings.Cut(file.Mimetype, "/")
	if kind != "audio" && kind != "video" {
		return slackapi.Refuse("invalid_arguments")
	}
	if media.Subtype == "slack_audio" {
		// Sound alone in a file whose name says video (webm, mp4).
		file.Mimetype = "audio/" + ending
	}
	said, err := json.Marshal(media)
	if err != nil {
		return err
	}
	err = writer.SetMedia(file, string(said), thumb)
	if errors.Is(err, store.ErrNotFound) {
		return slackapi.Refuse("file_not_found")
	}
	if errors.Is(err, store.ErrNotUploaded) {
		return slackapi.Refuse("file_upload_not_complete")
	}
	return err
}

// clipObject adds to a file's object what a clip says of itself.
func (w *web) clipObject(ctx context.Context, file store.File, object map[string]any) {
	if file.Media == "" {
		return
	}
	media := clipMedia{}
	if json.Unmarshal([]byte(file.Media), &media) != nil {
		return
	}
	object["subtype"] = media.Subtype
	object["media_display_type"] = strings.TrimPrefix(media.Subtype, "slack_")
	object["duration_ms"] = media.Duration
	if len(media.Samples) > 0 {
		object["audio_wave_samples"] = media.Samples
	}
	if file.ThumbKey != "" {
		until := w.now().Add(linkLife).Truncate(time.Hour).Add(time.Hour).Unix()
		if sig, err := w.sign(ctx, "thumb:"+file.ID, until); err == nil {
			object["thumb_video"] = fmt.Sprintf("%sfiles/%s/thumb.jpg?thumb=1&exp=%d&sig=%s", Prefix, file.ID, until, sig)
		}
	}
}
