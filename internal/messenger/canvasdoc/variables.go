package canvasdoc

import (
	"regexp"
	"strings"

	"leafen.org/leafen/internal/messenger/fillbound"
)

// Variable is a blank in a line, by its name, for what a copy of the canvas
// is to say there: words, a person, a channel or a day (kind). A form asks
// for each, and the copy has the answers in their places.
const Variable = "variable"

var (
	variableWords = regexp.MustCompile(`^canvas_variable:(text|user|channel|date)$`)
	personID      = regexp.MustCompile(`^[UW][A-Z0-9]+$`)
	channelID     = regexp.MustCompile(`^[CG][A-Z0-9]+$`)
	dayOnly       = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// Fill is a canvas with the variables it was given values for replaced by
// them, in its title and its blocks alike; the others stay as they are. One
// that Filled refuses stays as it was.
func Fill(canvas Canvas, values map[string]string) Canvas {
	filled, _ := Filled(canvas, values)
	return filled
}

// Filled is Fill, or the canvas as it was and fillbound.ErrTooLong: a value
// is put in as many times as its variable stands in the canvas, so past
// fillbound.Most of values put in it stops.
func Filled(canvas Canvas, values map[string]string) (Canvas, error) {
	if len(values) == 0 {
		return canvas, nil
	}
	budget := &fillbound.Budget{}
	title, blocks := fillLine(canvas.Title, values, true, budget), fillLine(canvas.Blocks, values, false, budget)
	if budget.Over() {
		return canvas, fillbound.ErrTooLong
	}
	canvas.Title, canvas.Blocks = title, blocks
	return canvas, nil
}

func fillLine(nodes []Node, values map[string]string, title bool, budget *fillbound.Budget) []Node {
	filled := make([]Node, 0, len(nodes))
	for _, node := range nodes {
		value, given := values[node.Attr("name")]
		if node.Type != Variable || !given {
			node.Content = fillLine(node.Content, values, title, budget)
			filled = append(filled, node)
			continue
		}
		if value = strings.TrimSpace(value); !budget.Take(len(value)) {
			return nil
		}
		switch kind := node.Attr("kind"); {
		case kind == "user" && personID.MatchString(value):
			filled = append(filled, Node{Type: User, Attrs: map[string]any{"user": value}})
		case kind == "channel" && channelID.MatchString(value):
			filled = append(filled, Node{Type: Channel, Attrs: map[string]any{"channel": value}})
		case kind == "date" && dayOnly.MatchString(value):
			filled = append(filled, Node{Type: Date, Attrs: map[string]any{"date": value}})
		case title:
			filled = append(filled, plainText(strings.Join(strings.Fields(value), " "))...)
		default:
			for i, line := range strings.Split(value, "\n") {
				if i > 0 {
					filled = append(filled, Node{Type: Break})
				}
				filled = append(filled, plainText(line)...)
			}
		}
	}
	return filled
}
