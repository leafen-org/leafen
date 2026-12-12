package app

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/jsonschema-go/jsonschema"
)

// notion-create-pages takes "memory" as its parent, as Notion's MCP does: the
// pages are saved as the person's memories (mcp_memory_place.go).

// UnmarshalJSON reads a parent as an object, or as the word "memory".
func (parent *notionMCPCreatePagesParent) UnmarshalJSON(data []byte) error {
	var word string
	if json.Unmarshal(data, &word) == nil {
		if !isMCPMemoryID(word) {
			return errors.New(`parent is an object, or "memory"`)
		}
		*parent = notionMCPCreatePagesParent{memory: true}
		return nil
	}
	type plain notionMCPCreatePagesParent
	var object plain
	if err := json.Unmarshal(data, &object); err != nil {
		return err
	}
	*parent = notionMCPCreatePagesParent(object)
	return nil
}

// mcpMemoryParentDescription is what the listed parent says of "memory".
const mcpMemoryParentDescription = `"memory" saves the pages as the person's memories: entries in their private Memories database, ` +
	`each with a Type of Profile, Preference, Work, People or Notes; the first save makes that database and an About page beside it. ` +
	`notion-fetch with id "memory" reads both, notion-memory-search searches the memories`

// The create tools' input schemas, made once.
var (
	mcpNativeCreatePagesSchema = sync.OnceValue(mcpCreatePagesInputSchema[leafenMCPCreatePagesInput])
	mcpNotionCreatePagesSchema = sync.OnceValue(mcpCreatePagesInputSchema[notionMCPCreatePagesInput])
)

// mcpCreatePagesInputSchema is a create tool's input schema with its parent
// taking "memory" beside an object, as Notion's lists it.
func mcpCreatePagesInputSchema[In any]() *jsonschema.Schema {
	schema, err := jsonschema.For[In](&jsonschema.ForOptions{})
	if err != nil {
		panic(err)
	}
	object := schema.Properties["parent"]
	described := *object
	described.Description = ""
	schema.Properties["parent"] = &jsonschema.Schema{
		Description: object.Description + `; or "memory"`,
		AnyOf: []*jsonschema.Schema{
			{Type: "string", Enum: []any{mcpMemoryID}, Description: mcpMemoryParentDescription},
			&described,
		},
	}
	return schema
}

// mcpMemoryParentPlaced puts pages given parent "memory" in the person's
// Memories database, making it and their About page on the first save.
func mcpMemoryParentPlaced(ctx context.Context, app core.App, input notionMCPCreatePagesInput) (notionMCPCreatePagesInput, error) {
	if !input.Parent.memory {
		return input, nil
	}
	if input.CreationMode != "" || input.Position != nil {
		return input, mcpInvalid(`parent "memory" takes neither creation_mode nor position: a memory goes at the end of the person's Memories database`)
	}
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return input, err
	}
	workspace, err := mcpMemoryWorkspace(app, authority, permissionWorkspaceWrite)
	if err != nil {
		return input, err
	}
	place, err := ensureMCPMemoryPlace(ctx, app, workspace.WorkspaceID)
	if err != nil {
		return input, err
	}
	input.Parent = notionMCPCreatePagesParent{Type: "data_source_id", DataSourceID: place.DataSourceID}
	// A memory's title given as "title", as a page's is, is its Name: an
	// agent saving one hasn't read the database's properties.
	var titleName string
	// dropped read: the alias only; unread, "title" is refused as a property the database lacks
	if app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_database_properties}} WHERE [[data_source_id]] = {:sourceId} AND [[type]] = 'title' LIMIT 1`).
		Bind(dbx.Params{"sourceId": place.DataSourceID}).Row(&titleName) != nil || titleName == "" || titleName == "title" {
		return input, nil
	}
	input.Pages = slices.Clone(input.Pages)
	for index, page := range input.Pages {
		title, aliased := page.Properties["title"]
		if _, named := page.Properties[titleName]; !aliased || named {
			continue
		}
		properties := maps.Clone(page.Properties)
		delete(properties, "title")
		properties[titleName] = title
		input.Pages[index].Properties = properties
	}
	return input, nil
}
