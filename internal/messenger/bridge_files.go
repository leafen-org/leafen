package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/storedfiles"
)

// fileOut puts a file on Slack, shared nowhere yet, and returns a link that
// shows it in the message that has it.
func (line *slackLine) fileOut(ctx context.Context, file store.File, open func(context.Context, string) (storedfiles.Reader, error)) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, uploadWait)
	defer cancel()
	body, err := open(ctx, file.StoredKey)
	if err != nil {
		return "", nil //nolint:nilerr // Bytes let go of go by the file's name.
	}
	defer body.Close()
	place := struct {
		URL  string `json:"upload_url"`
		File string `json:"file_id"`
	}{}
	if err := line.slack.Call(ctx, "files.getUploadURLExternal", map[string]any{"filename": file.Name, "length": int(body.Size())}, &place); err != nil {
		return "", err
	}
	if err := line.slack.Upload(ctx, place.URL, body, body.Size()); err != nil {
		return "", err
	}
	done := struct {
		Files []struct {
			Permalink string `json:"permalink"`
		} `json:"files"`
	}{}
	if err := line.slack.Call(ctx, "files.completeUploadExternal", map[string]any{"files": []map[string]string{{"id": place.File, "title": file.Title}}}, &done); err != nil {
		return "", err
	}
	if len(done.Files) == 0 || done.Files[0].Permalink == "" {
		return "", nil
	}
	return "<" + done.Files[0].Permalink + "| >", nil
}
