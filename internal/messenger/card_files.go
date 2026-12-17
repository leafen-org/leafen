package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A message's cards name files by their IDs — those of a message it
// forwards —, and an ID is in every link to a file: naming one is no right
// to it. A card's files go where its message goes only as files whoever
// sends it reads then (readableCards), and what says a card is a forwarded
// message is the messenger's own word, never an app's (ownCard).

// cardFields are what the messenger itself keeps in a card: that it is a
// forwarded message, what it says, its files.
var cardFields = []string{"is_share", "is_msg_unfurl", "message_blocks", "files"}

// ownCard takes what is the messenger's to say off an app's card, and off
// every card within it.
func ownCard(card map[string]any) {
	for _, own := range cardFields {
		delete(card, own)
	}
	for _, inner := range objects(card["attachments"]) {
		ownCard(inner)
	}
}

// cardsKeeping are a message's cards with, of the files they name at any
// depth, those kept.
func cardsKeeping(attachments string, kept func(id string) (bool, error)) (string, error) {
	var cards []map[string]any
	if !strings.Contains(attachments, `"files"`) || json.Unmarshal([]byte(attachments), &cards) != nil {
		return attachments, nil
	}
	var over func(cards []map[string]any) error
	over = func(cards []map[string]any) error {
		for _, card := range cards {
			if card["files"] != nil {
				files := []any{}
				for _, file := range objects(card["files"]) {
					keep, err := kept(mcpArg(file, "id"))
					if err != nil {
						return err
					}
					if keep {
						files = append(files, file)
					}
				}
				if card["files"] = files; len(files) == 0 {
					delete(card, "files")
				}
			}
			if err := over(objects(card["attachments"])); err != nil {
				return err
			}
		}
		return nil
	}
	if err := over(cards); err != nil {
		return "", err
	}
	raw, err := json.Marshal(cards)
	return string(raw), err
}

// readableCards are a message's cards with the files its sender reads now.
func readableCards(ctx context.Context, me caller, sender int64, attachments string) (string, error) {
	return cardsKeeping(attachments, func(id string) (bool, error) {
		_, err := fileFor(ctx, me, sender, id)
		if refusal := (&slackapi.Error{}); errors.As(err, &refusal) {
			return false, nil
		}
		return err == nil, err
	})
}

// foreignCards are the cards of a message that came from elsewhere: one
// names no file kept here but those from there (from, their addresses'
// beginning; "" for none).
func foreignCards(ctx context.Context, data *store.Store, from, attachments string) string {
	kept, err := cardsKeeping(attachments, func(id string) (bool, error) {
		here, err := data.FileByID(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			return true, nil
		}
		return err == nil && from != "" && strings.HasPrefix(here.URL, from), err
	})
	if err != nil {
		return ""
	}
	return kept
}
