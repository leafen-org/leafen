package messenger

import (
	"encoding/json"
	"fmt"
	"slices"

	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/store"
)

// A message's cards another server sends — a forwarded message, a link's
// preview, an app's older attachment — are kept as far as they are known
// here, read as an app's are.

// cardWords, cardLinks, cardPictures and cardFlags are what a message's card — a
// forwarded message, a link's preview, an app's older attachment — may
// carry from another server.
var (
	cardWords = []string{"fallback", "text", "pretext", "title", "author_name", "author_subname", "author_id", "footer", "ts", "color", "service_name", "channel_id", "channel_name", "from_url", "original_url"}
	cardLinks = []string{"title_link", "author_link", "author_icon", "image_url", "thumb_url", "service_icon", "footer_icon", "from_url", "original_url"}
	// cardPictures are those of the links that are pictures.
	cardPictures = []string{"author_icon", "image_url", "thumb_url", "service_icon", "footer_icon"}
	cardFlags    = []string{"is_share", "is_msg_unfurl", "is_private", "is_contact", "image_width", "image_height", "thumb_width", "thumb_height"}
)

// deepestCard is how far messages forwarded within one another are kept.
const deepestCard = 5

// sharedCards are a message's cards as another server sends them: what is
// known of a card and nothing else, its links ones a browser opens, its
// blocks read as an app's, its files those it came with (file), and its
// authors those it names who are known here as that server's (author).
func sharedCards(given []map[string]any, file func(id string) bool, author func(id string) string) string {
	kept := knownCards(given, file, author, 0)
	if len(kept) == 0 {
		return ""
	}
	raw, _ := json.Marshal(kept)
	return string(raw)
}

func knownCards(given []map[string]any, file func(id string) bool, author func(id string) string, depth int) []map[string]any {
	kept := []map[string]any{}
	if depth >= deepestCard || len(given) > 100 {
		return kept
	}
	for at, one := range given {
		card := map[string]any{"id": at + 1}
		for _, field := range cardWords {
			switch value := one[field].(type) {
			case string:
				if len(value) <= 4*maxText {
					card[field] = value
				}
			case float64:
				card[field] = value
			}
		}
		delete(card, "author_id")
		if id, ok := one["author_id"].(string); ok {
			if here := author(id); here != "" {
				card["author_id"] = here
			}
		}
		for _, field := range cardLinks {
			if address, ok := one[field].(string); ok {
				if slices.Contains(cardPictures, field) {
					address = itsOwnSite(address)
				}
				if richtext.Opens(address) && len(address) <= 4000 {
					card[field] = address
				} else {
					delete(card, field)
				}
			}
		}
		for _, field := range cardFlags {
			switch value := one[field].(type) {
			case bool, float64:
				card[field] = value
			}
		}
		if card["is_share"] == true || card["is_msg_unfurl"] == true {
			card["mrkdwn_in"] = []string{"text"}
		}
		if fields := objects(one["fields"]); len(fields) > 0 && len(fields) <= 100 {
			known := []map[string]any{}
			for _, field := range fields {
				known = append(known, map[string]any{"title": fmt.Sprint(field["title"]), "value": fmt.Sprint(field["value"]), "short": field["short"] == true})
			}
			card["fields"] = known
		}
		if one["blocks"] != nil {
			if blocks, _, err := blocksOf(one["blocks"]); err == nil && blocks != "" {
				card["blocks"] = json.RawMessage(blocks)
			}
		}
		for _, quoted := range objects(one["message_blocks"]) {
			message, _ := quoted["message"].(map[string]any)
			if blocks, _, err := blocksOf(message["blocks"]); err == nil && blocks != "" {
				card["message_blocks"] = []map[string]any{{"team": mcpArg(quoted, "team"), "channel": mcpArg(quoted, "channel"), "ts": mcpArg(quoted, "ts"),
					"message": map[string]any{"blocks": json.RawMessage(blocks)}}}
			}
			break
		}
		files := []map[string]any{}
		for _, carried := range objects(one["files"]) {
			if id := mcpArg(carried, "id"); store.RemoteIDOK(id) && file(id) {
				files = append(files, map[string]any{"id": id, "name": mcpArg(carried, "name"), "title": mcpArg(carried, "title"), "mimetype": mcpArg(carried, "mimetype")})
			}
		}
		if len(files) > 0 {
			card["files"] = files
		}
		if inner := knownCards(objects(one["attachments"]), file, author, depth+1); len(inner) > 0 {
			card["attachments"] = inner
		}
		if len(card) > 1 {
			kept = append(kept, card)
		}
	}
	return kept
}
