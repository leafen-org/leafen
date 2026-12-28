package app

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
)

// A database button shows its property's name as it is now, a column renamed
// or copied taking its buttons with it, until it is given a name of its own
// in its automation's head, which it then keeps whatever its column is called.
const (
	// databaseButtonLabelKey is that name in its property's settings.
	databaseButtonLabelKey = "buttonLabel"
	// databaseButtonLabelGivenKey says it was given. One without it was put
	// there on its own from the property's name, or by an older client or a
	// caller of the API, and tells by what it says (databaseButtonGivenLabel).
	databaseButtonLabelGivenKey = "buttonLabelGiven"
)

// databaseButtonGivenLabel is the name a button was given apart from its
// property's, "" for none. One not marked as given that says what its
// property is or was called was never given: each button once kept the name
// its property had as it was made.
func databaseButtonGivenLabel(name string, config map[string]any) string {
	label, _ := config[databaseButtonLabelKey].(string)
	if strings.TrimSpace(label) == "" {
		return ""
	}
	given, _ := config[databaseButtonLabelGivenKey].(bool)
	if !given && (label == name || slices.Contains(databasePropertyFormerNames(config), label)) {
		return ""
	}
	return label
}

// databaseButtonShownLabel is the words a button's cells show.
func databaseButtonShownLabel(name string, config map[string]any) string {
	if label := databaseButtonGivenLabel(name, config); label != "" {
		return label
	}
	return name
}

// settleDatabaseButtonLabels keeps with each button property the operations
// write the name it was given, marked so, and no other. A write that says
// nothing of it leaves the one it had, and one that says "" takes it away. A
// name sent without the mark counts as given unless it is the property's, now
// or before this write, which a client keeping it on its own sends.
func settleDatabaseButtonLabels(current map[string]databasePropertyAuthority, operations []graphOperation) error {
	for index, operation := range operations {
		property := operation.Property
		if operation.Kind != graphOperationKindUpsertProperty || property == nil || property.Type != graphValueTypeButton {
			continue
		}
		config := map[string]any{}
		if len(bytes.TrimSpace(property.Config)) > 0 {
			decoder := json.NewDecoder(bytes.NewReader(property.Config))
			decoder.UseNumber()
			if err := decoder.Decode(&config); err != nil {
				return err
			}
		}
		if config == nil {
			config = map[string]any{}
		}
		given := writtenDatabaseButtonLabel(property.Name, config, current[property.ID])
		label, labelled := config[databaseButtonLabelKey]
		mark, marked := config[databaseButtonLabelGivenKey]
		if given == "" && !labelled && !marked || given != "" && label == given && mark == true {
			continue
		}
		delete(config, databaseButtonLabelKey)
		delete(config, databaseButtonLabelGivenKey)
		if given != "" {
			config[databaseButtonLabelKey], config[databaseButtonLabelGivenKey] = given, true
		}
		encoded, err := json.Marshal(config)
		if err != nil {
			return err
		}
		rewritten := *property
		rewritten.Config = encoded
		operations[index].Property = &rewritten
	}
	return nil
}

// writtenDatabaseButtonLabel is the name a write leaves a button given, "" for none.
func writtenDatabaseButtonLabel(name string, config map[string]any, stored databasePropertyAuthority) string {
	label, sent := config[databaseButtonLabelKey].(string)
	if stored.Type != graphValueTypeButton {
		return databaseButtonGivenLabel(name, config)
	}
	if !sent {
		return databaseButtonGivenLabel(stored.Name, stored.Config)
	}
	kept, _ := stored.Config[databaseButtonLabelKey].(string)
	if given, _ := config[databaseButtonLabelGivenKey].(bool); !given {
		if label == name || label == stored.Name {
			return ""
		}
		if label == kept {
			return databaseButtonGivenLabel(stored.Name, stored.Config)
		}
	}
	return strings.TrimSpace(label)
}

// databaseButtonVersionConfig is a property's settings as a version brought
// back writes them: a button's with the name it has in that version, the one
// it was given or "" for none, where saying nothing of it would leave the one
// it was given since.
func databaseButtonVersionConfig(propertyType, name string, config json.RawMessage) json.RawMessage {
	settings := map[string]any{}
	if propertyType != graphValueTypeButton || json.Unmarshal(config, &settings) != nil || settings == nil {
		return config
	}
	label := databaseButtonGivenLabel(name, settings)
	settings[databaseButtonLabelKey], settings[databaseButtonLabelGivenKey] = label, label != ""
	encoded, err := json.Marshal(settings)
	if err != nil {
		return config
	}
	return encoded
}
