package organization

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	leafen "leafen.org/leafen/internal/app"
)

// What a database item's values say, for the document and for a search alike.
// A value is in the file in the Public API's form, by its kind; the document
// says each property by name and what its value is, one with none said to have
// none: it took the first text a value had, its property's ID where that was
// all, so an empty date read "j%5BDV" and a person as an ID.

// discoveryPropertyPart is a part of a property's value in the Public API's
// form, by the fields that say what it is: a choice's ID and color are none.
type discoveryPropertyPart struct {
	PlainText string `json:"plain_text"`
	Name      string `json:"name"`
	Address   string `json:"address"`
	Start     string `json:"start"`
	End       string `json:"end"`
	External  struct {
		URL string `json:"url"`
	} `json:"external"`
	// A person's and a related item's, named by leafen.LegalHoldRowPageProperties;
	// a file made before they were has the ID alone.
	ID     string `json:"id"`
	UserID string `json:"user_id"`
	Person struct {
		Email string `json:"email"`
	} `json:"person"`
	PageID string  `json:"page_id"`
	Title  *string `json:"title"`
	// A place's.
	Latitude  json.Number `json:"lat"`
	Longitude json.Number `json:"lon"`
	// An ID's.
	Prefix string      `json:"prefix"`
	Number json.Number `json:"number"`
	// A verification's.
	State      string                 `json:"state"`
	Date       *discoveryPropertyPart `json:"date"`
	VerifiedBy *discoveryPropertyPart `json:"verified_by"`
}

// userID is the account a person is by, or the ID the value has them by.
func (part discoveryPropertyPart) userID() string {
	return cmp.Or(part.UserID, leafen.LegalHoldValueUserID(part.ID), part.ID)
}

func (part discoveryPropertyPart) pageID() string {
	return cmp.Or(part.PageID, leafen.LegalHoldValuePageID(part.ID), part.ID)
}

// discoveryValue is a property's kind and its value as the file keeps it.
func discoveryValue(property json.RawMessage) (kind string, value json.RawMessage) {
	kept := discoveryRead[map[string]json.RawMessage](property)
	kind = discoveryRead[string](kept["type"])
	return kind, kept[kind]
}

// discoveryValueLinks are where the words of a text property link to.
func discoveryValueLinks(property json.RawMessage) []leafen.EvidenceLink {
	return discoveryRead[struct {
		Links []leafen.EvidenceLink `json:"links"`
	}](property).Links
}

// discoveryRead reads what it can of a kept value; one of another form is none.
func discoveryRead[T any](raw json.RawMessage) T {
	var read T
	_ = json.Unmarshal(raw, &read)
	return read
}

// discoveryNumberText is a number as a person writes it, every digit it has:
// "0.0000005", not "5e-7".
func discoveryNumberText(number json.Number) string {
	value, err := number.Float64()
	if err != nil {
		return number.String()
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// uniqueID is an ID with its prefix, "" for an item without one.
func (part discoveryPropertyPart) uniqueID() string {
	if part.Number == "" {
		return ""
	}
	return strings.TrimPrefix(part.Prefix+"-"+part.Number.String(), "-")
}

// valuePeople are the people a property's value names, and valueRelated the
// items it is related to.
func valuePeople(kind string, value json.RawMessage) []discoveryPropertyPart {
	switch kind {
	case "people":
		return discoveryRead[[]discoveryPropertyPart](value)
	case "created_by", "last_edited_by":
		return []discoveryPropertyPart{discoveryRead[discoveryPropertyPart](value)}
	case "verification":
		if by := discoveryRead[discoveryPropertyPart](value).VerifiedBy; by != nil {
			return []discoveryPropertyPart{*by}
		}
	}
	return nil
}

func valueRelated(kind string, value json.RawMessage) []discoveryPropertyPart {
	if kind != "relation" {
		return nil
	}
	return discoveryRead[[]discoveryPropertyPart](value)
}

// values are an item's properties as the document says them, by name. A button
// keeps no value, and has none to be empty.
func (bundle *organizationDiscoveryBundle) values(properties map[string]json.RawMessage) []evidenceValue {
	values := []evidenceValue{}
	for _, name := range slices.Sorted(maps.Keys(properties)) {
		kind, value := discoveryValue(properties[name])
		if kind == "button" {
			continue
		}
		text := bundle.valueText(kind, value)
		values = append(values, evidenceValue{evidenceNamed{name, cmp.Or(text, bundle.words.Empty)}, text == "", bundle.links(discoveryValueLinks(properties[name]))})
	}
	return values
}

// valueText is what a value of a kind says, "" for one that is empty.
func (bundle *organizationDiscoveryBundle) valueText(kind string, value json.RawMessage) string {
	words := bundle.words
	parts := func(between string, say func(discoveryPropertyPart) string) string {
		said := []string{}
		for _, part := range discoveryRead[[]discoveryPropertyPart](value) {
			if text := say(part); text != "" {
				said = append(said, text)
			}
		}
		return strings.Join(said, between)
	}
	part := discoveryPropertyPart{}
	if len(value) > 0 && value[0] == '{' {
		part = discoveryRead[discoveryPropertyPart](value)
	}
	switch kind {
	case "title", "rich_text":
		return parts("", func(part discoveryPropertyPart) string { return part.PlainText })
	case "multi_select":
		return parts(", ", func(part discoveryPropertyPart) string { return part.Name })
	case "files":
		return parts("\n", func(part discoveryPropertyPart) string { return evidenceWith(part.Name, part.External.URL) })
	case "people":
		return parts("\n", bundle.valuePerson)
	case "relation":
		return parts("\n", bundle.valueItem)
	case "created_by", "last_edited_by":
		if part.ID == "" {
			return ""
		}
		return bundle.valuePerson(part)
	case "select", "status":
		return part.Name
	case "date":
		return bundle.valueDates(part)
	case "created_time", "last_edited_time":
		return bundle.valueTime(discoveryRead[string](value))
	case "place", "location":
		at := ""
		if part.Latitude != "" && part.Longitude != "" {
			at = discoveryNumberText(part.Latitude) + ", " + discoveryNumberText(part.Longitude)
		}
		return evidenceWith(evidenceJoined(", ", part.Name, part.Address), at)
	case "unique_id":
		return part.uniqueID()
	case "checkbox":
		if discoveryRead[bool](value) {
			return words.Checked
		}
		return words.Unchecked
	case "number":
		return discoveryNumberText(discoveryRead[json.Number](value))
	case "verification":
		return bundle.valueVerification(part)
	case "url", "email", "phone_number", "last_visited_time":
		return discoveryRead[string](value)
	}
	// One of a kind made later is shown as it is kept, and not as empty.
	if raw := string(value); raw != "null" {
		return raw
	}
	return ""
}

func (bundle *organizationDiscoveryBundle) valueVerification(part discoveryPropertyPart) string {
	state, by, dates := map[string]string{
		"verified": bundle.words.Verified, "expired": bundle.words.VerificationExpired, "unverified": bundle.words.Unverified,
	}[part.State], "", ""
	if part.VerifiedBy != nil {
		by = bundle.valuePerson(*part.VerifiedBy)
	}
	if part.Date != nil {
		dates = bundle.valueDates(*part.Date)
	}
	return evidenceJoined(" · ", cmp.Or(state, part.State), by, dates)
}

// valuePerson is someone a value names, by name and account.
func (bundle *organizationDiscoveryBundle) valuePerson(part discoveryPropertyPart) string {
	id := part.userID()
	return evidenceWith(bundle.person(id, part.Name), cmp.Or(part.Person.Email, bundle.people[id].Email, id))
}

// valueItem is a related item by its title and the ID its own item has. One
// the export found nothing at says so; a file made before they were titled
// says it where the item is in the file itself, and the ID alone where not.
func (bundle *organizationDiscoveryBundle) valueItem(part discoveryPropertyPart) string {
	id := part.pageID()
	title, there := bundle.titled[id]
	if part.Title != nil {
		title, there = *part.Title, true
	}
	switch {
	case there:
		return evidenceWith(cmp.Or(title, bundle.words.Untitled), id)
	case part.PageID != "":
		return evidenceWith(bundle.words.UnknownItem, id)
	}
	return id
}

func (bundle *organizationDiscoveryBundle) valueDates(part discoveryPropertyPart) string {
	return evidenceJoined(" → ", bundle.valueTime(part.Start), bundle.valueTime(part.End))
}

// valueTime is a day as it is, and a time in the document's own zone.
func (bundle *organizationDiscoveryBundle) valueTime(value string) string {
	if _, err := time.Parse(time.DateOnly, value); err == nil {
		return value
	}
	return cmp.Or(bundle.at(value), value)
}

// links says where links go, each by the words it is on.
func (bundle *organizationDiscoveryBundle) links(links []leafen.EvidenceLink) []string {
	said := make([]string, 0, len(links))
	for _, link := range links {
		goes := link.URL
		if text := strings.TrimSpace(link.Text); text != "" && text != link.URL {
			goes = text + " → " + link.URL
		}
		said = append(said, bundle.words.Link+": "+goes)
	}
	return said
}

// evidenceWith is a text and what tells it apart from another of that name.
func evidenceWith(text, apart string) string {
	if text == "" || apart == "" || text == apart {
		return cmp.Or(text, apart)
	}
	return fmt.Sprintf("%s (%s)", text, apart)
}

func evidenceJoined(between string, texts ...string) string {
	return strings.Join(slices.DeleteFunc(texts, func(text string) bool { return text == "" }), between)
}
