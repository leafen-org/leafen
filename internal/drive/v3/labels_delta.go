package v3

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// What a delta's changes do to a label's draft, each refused as the Labels API
// refuses what a label may not be.

// nameFits refuses a name that is missing or too long.
func nameFits(what, name string, most int) error {
	if blankName(name) || utf8.RuneCountInString(name) > most {
		return invalid(what + " must be given, in at most " + itoa(most) + " characters.")
	}
	return nil
}

// kindOf reads a field's type into it: exactly one kind, its options made.
func (field *labelField) ofKind(wanted kindInput) error {
	kinds := 0
	set := func(kind string) { kinds++; field.Kind = kind }
	if wanted.Text != nil {
		set("text")
	}
	if wanted.Integer != nil {
		set("integer")
	}
	if wanted.Date != nil {
		set("date")
		if field.Date = wanted.Date.Format; field.Date != "SHORT_DATE" {
			field.Date = "LONG_DATE"
		}
	}
	for kind, options := range map[string]*labelListInputWire{"selection": wanted.Selection, "user": wanted.User} {
		if options == nil {
			continue
		}
		set(kind)
		field.Most = 0
		if options.ListOptions != nil {
			if field.Most = options.ListOptions.MaxEntries; field.Most < 1 || field.Most > pickedMost {
				field.Most = pickedMost
			}
		}
		if len(options.Choices) > choicesMost {
			return invalid("A field has at most " + itoa(choicesMost) + " options.")
		}
		for _, choice := range options.Choices {
			if err := field.addChoice(choice.Properties); err != nil {
				return err
			}
		}
	}
	if kinds != 1 {
		return invalid("A field has exactly one type.")
	}
	return nil
}

func (field *labelField) addChoice(wanted labelChoicePropertiesInputWire) error {
	if len(field.Choices) >= choicesMost {
		return invalid("A field has at most " + itoa(choicesMost) + " options.")
	}
	choice := labelChoice{ID: shortID(), State: "UNPUBLISHED_DRAFT"}
	if err := choice.say(wanted); err != nil {
		return err
	}
	at := len(field.Choices)
	if wanted.Before != "" {
		if at = slices.IndexFunc(field.Choices, func(other labelChoice) bool { return other.ID == wanted.Before }); at < 0 {
			return invalid("No such option: " + wanted.Before)
		}
	}
	field.Choices = slices.Insert(field.Choices, at, choice)
	return nil
}

func (choice *labelChoice) say(wanted labelChoicePropertiesInputWire) error {
	if err := nameFits("An option's name", wanted.Name, 100); err != nil {
		return err
	}
	choice.Name, choice.Description, choice.Badge = wanted.Name, wanted.Description, nil
	if wanted.Badge != nil {
		priority, _ := wanted.Badge.Priority.Int64()
		light := func(value float64) float64 { return min(max(value, 0), 1) }
		choice.Badge = &badge{light(wanted.Badge.Color.Red), light(wanted.Badge.Color.Green), light(wanted.Badge.Color.Blue), priority}
	}
	return nil
}

// kept are an option's new properties with those its update's mask leaves
// out as they are.
func (choice *labelChoice) kept(mask string, wanted labelChoicePropertiesInputWire) labelChoicePropertiesInputWire {
	if !changes(mask, "displayName") {
		wanted.Name = choice.Name
	}
	if !changes(mask, "description") {
		wanted.Description = choice.Description
	}
	if !changes(mask, "badgeConfig") && !changes(mask, "color") {
		wanted.Badge = nil
		if choice.Badge != nil {
			wanted.Badge = &labelBadgeInputWire{Priority: json.Number(strconv.FormatInt(choice.Badge.Priority, 10))}
			wanted.Badge.Color.Red, wanted.Badge.Color.Green, wanted.Badge.Color.Blue = choice.Badge.Red, choice.Badge.Green, choice.Badge.Blue
		}
	}
	return wanted
}

// badged says whether a field is the label's badge: a selection whose
// options have badges.
func (field *labelField) badged() bool {
	return field.Kind == "selection" && slices.ContainsFunc(field.Choices, func(choice labelChoice) bool { return choice.Badge != nil })
}

// masks says whether an update's mask names a property, in either of the ways
// the Labels API writes one (insertBeforeField,
// properties.insert_before_field).
func masks(mask, property string) bool {
	return slices.ContainsFunc(strings.Split(mask, ","), func(path string) bool {
		return strings.HasSuffix(strings.ToLower(strings.ReplaceAll(strings.TrimSpace(path), "_", "")), strings.ToLower(property))
	})
}

// changes says whether an update changes a property: each with no mask or
// "*", else those the mask names, the others staying as they are.
func changes(mask, property string) bool {
	mask = strings.TrimSpace(mask)
	return mask == "" || mask == "*" || masks(mask, property)
}

// moves says whether an update moves what it names: before another, or, the
// mask naming the property and nothing given for it, to the end.
func moves(mask, property, before string) bool {
	return before != "" || masks(mask, property)
}

// movedBefore is a list with one of it put before another, or last.
func movedBefore[T any](list []T, id, before string, idOf func(T) string) ([]T, error) {
	if id == before {
		return list, nil
	}
	from := slices.IndexFunc(list, func(one T) bool { return idOf(one) == id })
	one := list[from]
	rest := slices.Delete(slices.Clone(list), from, from+1)
	at := len(rest)
	if before != "" {
		if at = slices.IndexFunc(rest, func(other T) bool { return idOf(other) == before }); at < 0 {
			return list, invalid("No such field or option: " + before)
		}
	}
	return slices.Insert(rest, at, one), nil
}

// change makes one of a delta's changes to a label's draft, and answers what
// the API says of it.
func (body *labelBody) change(wanted labelDeltaRequestWire) (labelDeltaResponseWire, error) {
	field := func(id string) (*labelField, error) {
		if found := body.field(id); found != nil {
			return found, nil
		}
		return nil, invalid("No such field: " + id)
	}
	choice := func(fieldID, id string) (*labelField, *labelChoice, error) {
		in, err := field(fieldID)
		if err != nil {
			return nil, nil, err
		}
		if found := in.choice(id); found != nil {
			return in, found, nil
		}
		return nil, nil, invalid("No such option: " + id)
	}
	switch {
	case wanted.UpdateLabel != nil:
		given := wanted.UpdateLabel
		if changes(given.Mask, "title") {
			if err := nameFits("A label's name", given.Properties.Title, 100); err != nil {
				return labelDeltaResponseWire{}, err
			}
			body.Title = given.Properties.Title
		}
		if changes(given.Mask, "description") {
			body.Description = given.Properties.Description
		}
		if link := wanted.UpdateLabel.LearnMore; link != nil {
			if *link != "" && !strings.HasPrefix(*link, "https://") && !strings.HasPrefix(*link, "http://") {
				return labelDeltaResponseWire{}, invalid("learnMoreUri must be a web address.")
			}
			body.LearnMore = *link
		}
		return labelDeltaResponseWire{UpdateLabel: &labelDeltaDoneWire{}}, nil
	case wanted.CreateField != nil:
		if len(body.Fields) >= fieldsMost {
			return labelDeltaResponseWire{}, invalid("A label has at most " + itoa(fieldsMost) + " fields.")
		}
		given := wanted.CreateField.Field
		made := labelField{ID: shortID(), Name: given.Properties.Name, Required: given.Properties.Required, State: "UNPUBLISHED_DRAFT"}
		if err := nameFits("A field's name", made.Name, 100); err != nil {
			return labelDeltaResponseWire{}, err
		}
		if err := made.ofKind(given.kind()); err != nil {
			return labelDeltaResponseWire{}, err
		}
		at := len(body.Fields)
		if given.Properties.Before != "" {
			if at = slices.IndexFunc(body.Fields, func(other labelField) bool { return other.ID == given.Properties.Before }); at < 0 {
				return labelDeltaResponseWire{}, invalid("No such field: " + given.Properties.Before)
			}
		}
		body.Fields = slices.Insert(body.Fields, at, made)
		return labelDeltaResponseWire{CreateField: &labelFieldCreatedWire{ID: made.ID, Priority: at}}, body.sound()
	case wanted.UpdateField != nil:
		found, err := field(wanted.UpdateField.ID)
		if err != nil {
			return labelDeltaResponseWire{}, err
		}
		given := wanted.UpdateField
		if changes(given.Mask, "displayName") {
			if err := nameFits("A field's name", given.Properties.Name, 100); err != nil {
				return labelDeltaResponseWire{}, err
			}
			found.Name = given.Properties.Name
		}
		if changes(given.Mask, "required") {
			found.Required = given.Properties.Required
		}
		if !moves(given.Mask, "insertBeforeField", given.Properties.Before) {
			return labelDeltaResponseWire{UpdateField: &labelDeltaDoneWire{}}, nil
		}
		fields, err := movedBefore(body.Fields, given.ID, given.Properties.Before, func(one labelField) string { return one.ID })
		body.Fields = fields
		return labelDeltaResponseWire{UpdateField: &labelDeltaDoneWire{}}, err
	case wanted.UpdateFieldType != nil:
		found, err := field(wanted.UpdateFieldType.ID)
		if err != nil {
			return labelDeltaResponseWire{}, err
		}
		// How a day is shown changes at any time, the days being the same.
		if found.State != "UNPUBLISHED_DRAFT" && (found.Kind != "date" || wanted.UpdateFieldType.Date == nil) {
			return labelDeltaResponseWire{}, invalid("A published field's type can't be changed.")
		}
		found.Choices = nil
		return labelDeltaResponseWire{UpdateFieldType: &labelDeltaDoneWire{}}, errors.Join(found.ofKind(wanted.UpdateFieldType.kind()), body.sound())
	case wanted.EnableField != nil, wanted.DisableField != nil, wanted.DeleteField != nil:
		switch {
		case wanted.EnableField != nil:
			found, err := field(wanted.EnableField.ID)
			if err != nil {
				return labelDeltaResponseWire{}, err
			}
			found.State, found.labelPolicy = "PUBLISHED", labelPolicy{}
			return labelDeltaResponseWire{EnableField: &labelDeltaDoneWire{}}, nil
		case wanted.DisableField != nil:
			found, err := field(wanted.DisableField.ID)
			if err != nil {
				return labelDeltaResponseWire{}, err
			}
			if found.State == "UNPUBLISHED_DRAFT" {
				return labelDeltaResponseWire{}, invalid("A field not yet published is deleted, not disabled.")
			}
			found.State, found.labelPolicy = "DISABLED", labelPolicy(wanted.DisableField.Policy)
			return labelDeltaResponseWire{DisableField: &labelDeltaDoneWire{}}, nil
		}
		found, err := field(wanted.DeleteField.ID)
		if err != nil {
			return labelDeltaResponseWire{}, err
		}
		if found.State == "PUBLISHED" {
			return labelDeltaResponseWire{}, invalid("A published field is disabled before it is deleted.")
		}
		body.Fields = slices.DeleteFunc(body.Fields, func(other labelField) bool { return other.ID == wanted.DeleteField.ID })
		return labelDeltaResponseWire{DeleteField: &labelDeltaDoneWire{}}, nil
	case wanted.CreateChoice != nil:
		in, err := field(wanted.CreateChoice.FieldID)
		if err != nil {
			return labelDeltaResponseWire{}, err
		}
		if in.Kind != "selection" {
			return labelDeltaResponseWire{}, invalid("Only a list has options.")
		}
		before := make([]string, 0, len(in.Choices))
		for _, each := range in.Choices {
			before = append(before, each.ID)
		}
		if err := in.addChoice(wanted.CreateChoice.Choice.Properties); err != nil {
			return labelDeltaResponseWire{}, err
		}
		made := ""
		for _, each := range in.Choices {
			if !slices.Contains(before, each.ID) {
				made = each.ID
			}
		}
		return labelDeltaResponseWire{CreateSelectionChoice: &labelChoiceCreatedWire{FieldID: in.ID, ID: made}}, body.sound()
	case wanted.UpdateChoice != nil:
		in, found, err := choice(wanted.UpdateChoice.FieldID, wanted.UpdateChoice.ID)
		if err != nil {
			return labelDeltaResponseWire{}, err
		}
		if err := found.say(found.kept(wanted.UpdateChoice.Mask, wanted.UpdateChoice.Properties)); err != nil {
			return labelDeltaResponseWire{}, err
		}
		if given := wanted.UpdateChoice; moves(given.Mask, "insertBeforeChoice", given.Properties.Before) {
			if in.Choices, err = movedBefore(in.Choices, given.ID, given.Properties.Before, func(one labelChoice) string { return one.ID }); err != nil {
				return labelDeltaResponseWire{}, err
			}
		}
		return labelDeltaResponseWire{UpdateSelectionChoiceProperties: &labelDeltaDoneWire{}}, body.sound()
	case wanted.EnableChoice != nil:
		_, found, err := choice(wanted.EnableChoice.FieldID, wanted.EnableChoice.ID)
		if err != nil {
			return labelDeltaResponseWire{}, err
		}
		found.State, found.labelPolicy = "PUBLISHED", labelPolicy{}
		return labelDeltaResponseWire{EnableSelectionChoice: &labelDeltaDoneWire{}}, nil
	case wanted.DisableChoice != nil:
		_, found, err := choice(wanted.DisableChoice.FieldID, wanted.DisableChoice.ID)
		if err != nil {
			return labelDeltaResponseWire{}, err
		}
		if found.State == "UNPUBLISHED_DRAFT" {
			return labelDeltaResponseWire{}, invalid("An option not yet published is deleted, not disabled.")
		}
		found.State, found.labelPolicy = "DISABLED", labelPolicy(wanted.DisableChoice.Policy)
		return labelDeltaResponseWire{DisableSelectionChoice: &labelDeltaDoneWire{}}, nil
	case wanted.DeleteChoice != nil:
		in, found, err := choice(wanted.DeleteChoice.FieldID, wanted.DeleteChoice.ID)
		if err != nil {
			return labelDeltaResponseWire{}, err
		}
		if found.State == "PUBLISHED" {
			return labelDeltaResponseWire{}, invalid("A published option is disabled before it is deleted.")
		}
		in.Choices = slices.DeleteFunc(in.Choices, func(other labelChoice) bool { return other.ID == wanted.DeleteChoice.ID })
		return labelDeltaResponseWire{DeleteSelectionChoice: &labelDeltaDoneWire{}}, nil
	}
	return labelDeltaResponseWire{}, invalid("A change names what it does.")
}

// sound refuses what the Labels API takes for no label: more than one badge.
func (body *labelBody) sound() error {
	badges := 0
	for at := range body.Fields {
		if body.Fields[at].badged() {
			badges++
		}
	}
	if badges > 1 {
		return invalid("A label has one badge at most.")
	}
	return nil
}
