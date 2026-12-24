package messenger

import (
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/meant"
)

// A card with buttons that open something to someone — a request to invite a
// person, a request for access — says each of its lines twice: in the
// sentences the server writes, in Korean or English, as every client of the
// Web API and a screen from before shows it, and by what it means (askedKey),
// which the messenger's screen says in the language its reader has it in
// (messenger-web's askedCard.tsx). Both are of one catalog (internal/meant).
//
// Only the server's own cards are read so. An app writes the blocks it likes,
// and in a message of anyone else's, whose words could then be one thing to a
// program that reads them and another on the screen that asks for a press, the
// screen goes by the sentences alone (messenger-web's serversCard).

// askedKey holds a line's meaning beside its words, in a rich text section, a
// button or a small line under them.
const askedKey = "asked"

// askedSection is a line of a card as a section of rich text, the values at
// the places named bold told in bold.
func askedSection(line meant.Line, language string, bold ...string) map[string]any {
	elements := []any{}
	for _, piece := range line.Pieces(language) {
		one := textElement(piece.Words)
		switch {
		case piece.Value.User != "":
			one = userElement(piece.Value.User)
		case piece.Place != "":
			one = textElement(piece.Value.In(language))
			if slices.Contains(bold, piece.Place) {
				one["style"] = map[string]any{"bold": true}
			}
		}
		elements = append(elements, one)
	}
	return map[string]any{"type": "rich_text_section", "elements": elements, askedKey: line}
}

// askedContext is a small line under a card.
func askedContext(line meant.Line, language string) map[string]any {
	return map[string]any{"type": "context", "elements": []any{map[string]any{"type": "mrkdwn", "text": line.In(language), askedKey: line}}}
}

// askedButton is a card's button: one that sends value, or opens url.
func askedButton(line meant.Line, language, style, value, url string) map[string]any {
	one := map[string]any{"type": "button", "text": map[string]any{"type": "plain_text", "text": line.In(language)}, askedKey: line}
	for key, given := range map[string]string{"style": style, "value": value, "url": url} {
		if given != "" {
			one[key] = given
		}
	}
	return one
}

// pressedLine is the small line that takes the place of a card's buttons: who
// pressed which.
func pressedLine(user, label string, asked any) map[string]any {
	line := map[string]any{"type": "mrkdwn", "text": "<@" + user + "> · " + label}
	raw, err := json.Marshal(asked)
	pressed := meant.Line{}
	if err == nil && json.Unmarshal(raw, &pressed) == nil && pressed.Known() {
		line[askedKey] = meant.On(meant.Only(meant.User(user)), meant.Said(pressed))
	}
	return map[string]any{"type": "context", "elements": []any{line}}
}

// cardTitle is a thing's title as a card's line says it.
func cardTitle(title string) meant.Value {
	if strings.TrimSpace(title) == "" {
		return meant.Said(meant.CardUntitled)
	}
	return meant.Name(title)
}
