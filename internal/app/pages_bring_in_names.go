package app

import (
	"maps"
	"reflect"
	"slices"
	"strings"

	"leafen.org/leafen/internal/bringin"
)

// The door reads a line's fields by their names, letter by letter; what reads
// the line after it takes "Type", "TYPE" or a letter that folds into one of
// them for "type" too, as Go reads JSON into its types. A step whose kind was
// written so was no step that sends to the door, and sent. So before anything
// of a line is looked at, each field is given the name those types know it by —
// taken from the types themselves, so that a field one gains is known here too.
// A line with one written twice, in two ways, isn't read (bringin.ReadJSON).
//
// The names of a database page's values and of a view's columns are properties'
// own, and an app's input is the app's: none of those is touched.

// broughtLineFields are the fields of a line, whatever kind it is.
var broughtLineFields = foldedFieldNames([]string{"text", "legacyText", "repeat", "deletedAt", "undone", heldKey, heldFieldsKey, "verification"},
	archivePageValue{}, archiveBlockValue{}, archiveRowValue{}, archiveRowPageBlockValue{}, archiveBlockTrashValue{}, archiveRowBlockTrashValue{},
	archiveDataSourceValue{}, archiveDatabaseContainerValue{}, archiveViewValue{}, archivePropertyValue{}, archiveCommentValue{},
	archiveTemplateValue{}, archiveCustomEmojiValue{}, archiveTeamspaceValue{}, archiveAutomationValue{}, archiveYgoValue{}, graphBlock{}, recoverableBlockTrashBlock{},
)

// broughtContentFields are those of a block's content, of a button's or an
// automation's steps, and of the blocks a step puts in.
var broughtContentFields = foldedFieldNames([]string{
	buttonBlockStepsKey, "imageUrl", "iconUrl", "metadataUrl", "mapUrl", "title", "description", "provider", "icon", "iconType", heldKey,
}, interactiveAutomationDocument{}, graphFileBlockContent{}, graphExternalFileBlockContent{}, graphExternalPDFBlockContent{},
	graphLinkPreviewBlockContent{}, graphAppEmbedContent{}, graphTextSpan{},
)

var broughtCellFields = foldedFieldNames(nil, graphRowValue{})

var broughtConfigFields = foldedFieldNames([]string{buttonPropertyStepsKey})

// broughtOthersFields are the fields whose own are not Leafen's to name.
var broughtOthersFields = map[string]bool{"props": true, "appInput": true}

// foldedFieldNames are the names, and those of the types' fields and of what is
// in them, by the letters they fold into.
func foldedFieldNames(names []string, of ...any) map[string]string {
	folded, seen := map[string]string{}, map[reflect.Type]bool{}
	add := func(name string) { folded[bringin.FoldedLetters(name)] = name }
	var read func(reflect.Type)
	read = func(one reflect.Type) {
		for one.Kind() == reflect.Pointer || one.Kind() == reflect.Slice || one.Kind() == reflect.Map {
			one = one.Elem()
		}
		if one.Kind() != reflect.Struct || seen[one] {
			return
		}
		seen[one] = true
		for index := range one.NumField() {
			field := one.Field(index)
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if name != "" && name != "-" {
				add(name)
			}
			read(field.Type)
		}
	}
	for _, name := range names {
		add(name)
	}
	for _, one := range of {
		read(reflect.TypeOf(one))
	}
	return folded
}

// nameBroughtFields gives an object's fields the names they are known by.
func nameBroughtFields(value map[string]any, known map[string]string) {
	for _, written := range slices.Sorted(maps.Keys(value)) {
		name := known[bringin.FoldedLetters(written)]
		if name == "" || name == written {
			continue
		}
		one := value[written]
		delete(value, written)
		if _, there := value[name]; !there {
			value[name] = one
		}
	}
}

// nameBroughtFieldsWithin is nameBroughtFields for an object and all in it.
func nameBroughtFieldsWithin(value any, known map[string]string) {
	switch typed := value.(type) {
	case []any:
		for _, one := range typed {
			nameBroughtFieldsWithin(one, known)
		}
	case map[string]any:
		nameBroughtFields(typed, known)
		for name, one := range typed {
			if !broughtOthersFields[name] {
				nameBroughtFieldsWithin(one, known)
			}
		}
	}
}

// nameBroughtLine gives a line's fields the names they are known by, before
// anything of it is looked at; what isn't an object where one is read is taken
// for an empty one, as nothing reads it.
func nameBroughtLine(line workspaceImportArchiveEntity) {
	nameBroughtFields(line.Value, broughtLineFields)
	content := func(holder map[string]any) {
		if holder["content"] == nil {
			return
		}
		within, _ := holder["content"].(map[string]any)
		if within == nil {
			holder["content"] = map[string]any{}
			return
		}
		nameBroughtFieldsWithin(within, broughtContentFields)
		if steps, there := within[buttonBlockStepsKey]; there {
			if _, read := steps.(map[string]any); !read {
				delete(within, buttonBlockStepsKey)
			}
		}
	}
	blocks := func(list any) {
		several, _ := list.([]any)
		for _, raw := range several {
			if block, _ := raw.(map[string]any); block != nil {
				nameBroughtFields(block, broughtLineFields)
				content(block)
			}
		}
	}
	switch line.Kind {
	case workspaceExportItemBlock, workspaceExportItemRowPageBlock:
		content(line.Value)
	case workspaceExportItemTemplate:
		blocks(line.Value["blocks"])
	case workspaceExportItemBlockTrash, workspaceExportItemRowBlockTrash:
		if snapshot, _ := line.Value["snapshot"].(map[string]any); snapshot != nil {
			nameBroughtFields(snapshot, broughtLineFields)
			blocks(snapshot["blocks"])
		}
	case workspaceExportItemRow:
		values, _ := line.Value["values"].(map[string]any)
		for _, raw := range values {
			if cell, _ := raw.(map[string]any); cell != nil {
				nameBroughtFields(cell, broughtCellFields)
			}
		}
	case workspaceExportItemProperty:
		if line.Value["config"] == nil {
			return
		}
		config, _ := line.Value["config"].(map[string]any)
		if config == nil {
			line.Value["config"] = map[string]any{}
			return
		}
		nameBroughtFields(config, broughtConfigFields)
		if steps, there := config[buttonPropertyStepsKey]; there {
			if _, read := steps.(map[string]any); !read {
				delete(config, buttonPropertyStepsKey)
			}
			nameBroughtFieldsWithin(steps, broughtContentFields)
		}
	case workspaceExportItemDatabaseAutomation:
		nameBroughtFieldsWithin(line.Value["actionDocument"], broughtContentFields)
	}
}
