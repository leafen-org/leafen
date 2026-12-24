package messenger

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/blockkit"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
)

// blocksArg reads a message's blocks argument, the Web API's JSON array of
// blocks, checked as a message's (blockkit): given says whether the call gave
// one, and an empty array gives "" (no blocks).
func blocksArg(call *slackapi.Call) (blocks string, given bool, err error) {
	return blocksOf(call.Args["blocks"])
}

func blocksOf(argument any) (blocks string, given bool, err error) {
	raw, text := argument.(string)
	if argument == nil || text && strings.TrimSpace(raw) == "" {
		return "", false, nil
	}
	if !text {
		encoded, err := json.Marshal(argument)
		if err != nil {
			return "", true, slackapi.Refuse("invalid_blocks_format")
		}
		raw = string(encoded)
	}
	list, err := blockkit.Read([]byte(raw))
	if err != nil {
		return "", true, slackapi.Refuse("invalid_blocks_format")
	}
	if err := blockkit.Check(list, blockkit.Message, richtext.Opens); err != nil {
		return "", true, badBlocks("invalid_blocks", err)
	}
	for _, block := range list {
		if !richtext.LinksAllowed(block) {
			return "", true, slackapi.Refuse("invalid_blocks")
		}
	}
	if len(list) == 0 {
		return "", true, nil
	}
	compact, err := json.Marshal(list)
	return string(compact), true, err
}

// badBlocks is blocks refused, with what is wrong in them and where.
func badBlocks(code string, err error) error {
	wrong := &blockkit.Wrong{}
	if errors.As(err, &wrong) {
		return &slackapi.Error{Code: code, Messages: []string{"[ERROR] " + wrong.Error()}}
	}
	return slackapi.Refuse(code)
}

// wordsOf are what blocks say in plain words: rich text's, and an app's
// blocks'.
func wordsOf(blocks string) string {
	words := []string{}
	if text := richtext.Words(blocks); text != "" {
		words = append(words, text)
	}
	if list, err := blockkit.Read([]byte(blocks)); err == nil {
		if text := blockkit.Words(list); text != "" {
			words = append(words, text)
		}
	}
	return strings.Join(words, "\n")
}

// saidArg reads what a message says: its text, its blocks and an app's
// attachments, with the text its blocks say where it gave none.
func saidArg(call *slackapi.Call) (text, blocks, attachments string, err error) {
	if blocks, _, err = blocksArg(call); err != nil {
		return "", "", "", err
	}
	if attachments, _, err = attachmentsArg(call); err != nil {
		return "", "", "", err
	}
	text = textArg(call)
	// Markdown, as agents write it, is a message of one block.
	if markdown := markdownArg(call); strings.TrimSpace(markdown) != "" {
		if text != "" || blocks != "" {
			return "", "", "", slackapi.Refuse("markdown_text_conflict")
		}
		if blocks, _, err = markdownBlocks(markdown); err != nil {
			return "", "", "", err
		}
	}
	if strings.TrimSpace(text) == "" && blocks != "" {
		text = wordsOf(blocks)
	}
	if strings.TrimSpace(text) == "" && blocks == "" && attachments == "" {
		return "", "", "", slackapi.Refuse("no_text")
	}
	if utf8.RuneCountInString(text) > maxText {
		return "", "", "", slackapi.Refuse("msg_too_long")
	}
	return text, blocks, attachments, nil
}

// markdownBlocks are the one block Markdown is.
func markdownBlocks(markdown string) (blocks string, given bool, err error) {
	return blocksOf([]any{map[string]any{"type": "markdown", "text": markdown}})
}

// attachmentsArg reads an app's attachments — the Web API's older cards, with
// their words, fields and color, or blocks of their own: given says whether the
// call gave any, and an empty list gives "" (no cards).
func attachmentsArg(call *slackapi.Call) (cards string, has bool, err error) {
	given := []map[string]any{}
	if has, err = structured(call, "attachments", &given); err != nil || len(given) == 0 {
		return "", has, err
	}
	if len(given) > 100 {
		return "", true, slackapi.Refuse("too_many_attachments")
	}
	for at, one := range given {
		// What the messenger itself keeps in attachments — a forwarded
		// message, a link's preview — is never an app's to say.
		ownCard(one)
		delete(one, "from_url")
		one["id"] = at + 1
		shapeCard(one)
		if one["blocks"] != nil {
			blocks, _, err := blocksOf(one["blocks"])
			if err != nil {
				return "", true, err
			}
			one["blocks"] = json.RawMessage(blocks)
		}
		for _, link := range []string{"title_link", "author_link", "image_url", "thumb_url", "author_icon", "footer_icon"} {
			if address, ok := one[link].(string); ok && address != "" && !richtext.Opens(address) {
				delete(one, link)
			}
		}
	}
	kept, err := json.Marshal(given)
	return string(kept), true, err
}
