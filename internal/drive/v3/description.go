package v3

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"strings"
	"unicode/utf8"
)

// An item's description with its formatting, as the original's details write
// it: lines, a list's among them, of runs of text that are bold, italic,
// underlined or a link. The API's description stays the same words alone, so
// what reads or writes that goes on as it was: words written there that
// differ leave no formatting behind.

// descriptionMost is how many characters a formatted description has at
// most, as the original's editor counts them, and linkMost a link in it.
const (
	descriptionMost = 20000
	linkMost        = 2048
)

// plain says whether the run is words alone, and like whether another is
// formatted as it is.
func (run descriptionRunWire) plain() bool { return run.like(descriptionRunWire{}) }

func (run descriptionRunWire) like(other descriptionRunWire) bool {
	run.Text, other.Text = "", ""
	return run == other
}

// describe takes the formatted description a write gives, where it gives
// one: the words alone become the description, and formatted what is kept
// beside it, nothing when none of it is formatted.
func (wanted *metadata) describe() error {
	if wanted.LeafenDescription == nil {
		return nil
	}
	kept, words, formatted := []descriptionLineWire{}, []string{}, false
	for _, line := range *wanted.LeafenDescription {
		one, said := descriptionLineWire{Listed: line.Listed}, strings.Builder{}
		formatted = formatted || line.Listed
		for _, run := range line.Runs {
			if run.Text == "" {
				continue
			}
			if strings.ContainsAny(run.Text, "\n\r") {
				return invalid("A description's line holds no line break: give each line its own.")
			}
			if run.Link != "" && !safeLink(run.Link) {
				return invalid("A description's link must be a web or mail address.")
			}
			said.WriteString(run.Text)
			formatted = formatted || !run.plain()
			if last := len(one.Runs) - 1; last >= 0 && one.Runs[last].like(run) {
				one.Runs[last].Text += run.Text
			} else {
				one.Runs = append(one.Runs, run)
			}
		}
		kept, words = append(kept, one), append(words, said.String())
	}
	description := strings.Join(words, "\n")
	if utf8.RuneCountInString(description) > descriptionMost {
		return invalid("A description has at most 20,000 characters.")
	}
	wanted.Description, wanted.formatted = &description, sql.NullString{}
	if !formatted {
		return nil
	}
	lines, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	wanted.formatted = sql.NullString{String: string(lines), Valid: true}
	return nil
}

// safeLink says whether an address is one a description may link to.
func safeLink(address string) bool {
	if len(address) > linkMost {
		return false
	}
	link, err := url.Parse(address)
	if err != nil {
		return false
	}
	switch strings.ToLower(link.Scheme) {
	case "http", "https":
		return link.Host != ""
	case "mailto":
		return link.Opaque != ""
	}
	return false
}

// describedIn is the item's description with its formatting, none where it
// has none.
func (item *file) describedIn() []descriptionLineWire {
	var lines []descriptionLineWire
	if !item.DescriptionLines.Valid || json.Unmarshal([]byte(item.DescriptionLines.String), &lines) != nil {
		return nil
	}
	return lines
}

// describes is the item's description as a write gives it to a copy.
func (item *file) describes() (*string, *[]descriptionLineWire) {
	var lines []descriptionLineWire
	if !item.DescriptionLines.Valid || json.Unmarshal([]byte(item.DescriptionLines.String), &lines) != nil {
		return &item.Description, nil
	}
	return &item.Description, &lines
}
