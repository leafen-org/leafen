package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/reearth/ygo/crdt"
)

// The change notion-create-database makes its page's database with, and the
// hash that tells the same call sent again.

func mcpDatabaseCreateRequestHash(
	parentID, title string, description *string,
	properties []mcpDatabaseSchemaProperty,
) (string, error) {
	payload, err := json.Marshal(struct {
		ParentID    string                      `json:"parent_id"`
		Title       string                      `json:"title"`
		Description *string                     `json:"description,omitempty"`
		Properties  []mcpDatabaseSchemaProperty `json:"properties"`
	}{ParentID: parentID, Title: title, Description: description, Properties: properties})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

func mcpDatabaseCreateOperations(
	doc *crdt.Doc,
	ids mcpDatabaseCreateIDs,
	title, viewName string,
	properties []mcpDatabaseSchemaProperty,
) ([]graphOperation, error) {
	order := doc.GetArray(blockOrderRoot(""))
	var afterID *string
	if order.Len() > 0 {
		tail, ok := order.Get(order.Len() - 1).(string)
		if !ok || tail == "" {
			return nil, graphStructureAuthorityError()
		}
		afterID = &tail
	}
	content, err := json.Marshal(map[string]any{
		"dataSourceId": ids.DataSourceID, "viewId": ids.ViewID,
	})
	if err != nil {
		return nil, err
	}
	operations := []graphOperation{
		{Kind: graphOperationKindUpsertBlock, Block: &graphBlock{
			ID: ids.BlockID, AfterID: afterID, Position: "p0000000000",
			Type: graphBlockTypeInlineDatabase, Content: content,
		}},
		{Kind: graphOperationKindUpsertDataSource, DataSource: &graphDataSource{
			ID: ids.DataSourceID, Title: title,
		}},
		{Kind: graphOperationKindUpsertView, View: &graphDatabaseView{
			ID: ids.ViewID, DataSourceID: ids.DataSourceID, Type: graphViewTypeTable,
			Name: viewName, Position: "p0000000000", Config: notionCreatedViewConfig(),
		}},
	}
	for index, property := range properties {
		operations = append(operations, graphOperation{
			Kind: graphOperationKindUpsertProperty,
			Property: &graphProperty{
				ID: ids.PropertyIDs[index], DataSourceID: ids.DataSourceID,
				Type: property.Type, Name: property.Name,
				Position: fmt.Sprintf("p%010d", index), Config: mcpDatabaseSchemaConfig(ids.PropertyIDs[index], property),
			},
		})
	}
	return operations, nil
}
