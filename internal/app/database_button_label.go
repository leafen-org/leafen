package app

import (
	"bytes"
	"encoding/json"
	"strings"
)

// databaseButtonLabelKey names a database button's own name in its
// property's settings: the words its cells show, set apart from the
// property's name, which names the column.
const databaseButtonLabelKey = "buttonLabel"

// keepDatabaseButtonLabels gives each button property the operations write
// a name of its own when the write carries none: a property that becomes a
// button takes the name it has then, and a button already there keeps the
// one it had — or, written before it kept one, the name its cells showed,
// its property's name before this write. So a column renamed or copied
// keeps the words on its buttons, whichever client, API or import wrote it.
func keepDatabaseButtonLabels(current map[string]databasePropertyAuthority, operations []graphOperation) error {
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
		if label, _ := config[databaseButtonLabelKey].(string); strings.TrimSpace(label) != "" {
			continue
		}
		label := property.Name
		if entity, exists := current[property.ID]; exists && entity.Type == graphValueTypeButton {
			label = entity.Name
			if kept, _ := entity.Config[databaseButtonLabelKey].(string); strings.TrimSpace(kept) != "" {
				label = kept
			}
		}
		if strings.TrimSpace(label) == "" {
			continue
		}
		config[databaseButtonLabelKey] = label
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
