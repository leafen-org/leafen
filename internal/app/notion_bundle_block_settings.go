package app

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A bundle's blocks come to the migration with everything their workspace keeps
// of them. Leafen's Notion API tells what Notion's does, and the migration
// makes what it reads: a Leafen file brought into a workspace that has pages
// dropped, unsaid, who a to-do was for, a table's column widths, colors and
// merged cells, a list's marks, a large quote, a picture's description and its
// link, how code is wrapped, an open toggle, the way a line reads and more,
// while the same file put whole into an empty workspace brings them all
// (2026-12-30). What the API has no place for is told to the migration's own
// reading alone (notionBundleReading), beside the block Notion's form has.
//
// It is told by what is left out, not by what is let in, so a setting a block
// is given tomorrow comes too.

const (
	// notionBundleBlockKey is where a block tells it, and notionBundleColorKey
	// where a text's annotations tell the color it has beside its background.
	notionBundleBlockKey = "leafen_block"
	notionBundleColorKey = "leafen_color"
	// notionBundleKeyPrefix begins each key only a bundle's reading is told.
	notionBundleKeyPrefix = "leafen_"
)

// notionBundleBlock is what a bundle's block tells beside Notion's form.
type notionBundleBlock struct {
	// Settings are keys of the block's content as they are kept.
	Settings map[string]any `json:"settings,omitempty"`
	// A to-do's people, as a mention names one, and its due date.
	Assignees []notionProviderUser `json:"assignees,omitempty"`
	Due       json.RawMessage      `json:"due,omitempty"`
}

// notionBundleBlocksWhole are the blocks that hold what Notion's form of them
// can't stand beside: another page, database or block by its ID, or a button's
// steps, which the report tells of.
var notionBundleBlocksWhole = []string{
	graphBlockTypeInlineDatabase, graphBlockTypeChildDatabase, graphBlockTypeChildPage, graphBlockTypeLinkToPage,
	graphBlockTypeSyncedBlock, graphBlockTypeButton, graphBlockTypeTemplate, graphBlockTypeColumnList, graphBlockTypeColumn, graphBlockTypeTab,
}

// notionBundleBlockTold are the content keys Notion's form of a block says, or
// that are no setting of it: its words, its file and its address.
var notionBundleBlockTold = []string{
	"text", "rich", "notionRichTextSpans", "caption", "cells", "url", "source", "fileId", "size", "contentType", "sha256",
	"expression", "language", "checked", "is_toggleable", "assignees", "due", "icon", "iconType", "listStartIndex",
	"tableWidth", "hasColumnHeader", "hasRowHeader", "synced_from", "notionBlock", graphComingFileKey, notionImportSourceContentKey,
}

// notionBundleBlockSettings are the settings a block's content keeps that
// Notion's form of it (payload) doesn't say.
func notionBundleBlockSettings(blockType string, content, payload map[string]any) map[string]any {
	settings := map[string]any{}
	if slices.Contains(notionBundleBlocksWhole, blockType) {
		return settings
	}
	_, colored := payload["color"]
	_, file := content["fileId"]
	url, _ := content["url"].(string)
	// A file's block tells its size apart (notion_bundle_frame_sizes.go).
	sized := file || notionMigrationMediaFramed(blockType) || oneOf(blockType, graphBlockTypeFile, graphBlockTypeAudio)
	for key, value := range content {
		switch {
		case value == nil || slices.Contains(notionBundleBlockTold, key) || !notionBundleSettingKey(key),
			key == "color" && colored,
			key == "listFormat" && blockType == graphBlockTypeNumberedListItem,
			// What came in shut is named in the block's address (notion_bundle_held.go); an app's block has none.
			key == heldKey && content["service"] != graphAppEmbedService,
			key == "name" && (file || url != ""),
			sized && (slices.Contains(notionMigrationMediaSizeKeys, key) || key == "withinOwnSize"):
			continue
		}
		settings[key] = value
	}
	return settings
}

// notionBundleSettingKey is whether a content key is a setting, which names no
// other thing by its ID and is no mark of a suggested edit.
func notionBundleSettingKey(key string) bool {
	return key != "" && !strings.HasSuffix(key, "Id") && !strings.HasSuffix(key, "Ids") && !strings.HasPrefix(key, "suggestion") &&
		!strings.HasPrefix(key, notionBundleKeyPrefix)
}

// tellNotionBundleBlock gives a block's answer to the migration reading a
// bundle what else its workspace keeps of it.
func tellNotionBundleBlock(app core.App, authorization notionBlockAuthorization, block storedNotionBlock, answer, payload map[string]any) error {
	if !authorization.Identity.Bundle {
		return nil
	}
	content := map[string]any{}
	if err := json.Unmarshal([]byte(block.Content), &content); err != nil {
		return err
	}
	told := map[string]any{}
	if settings := notionBundleBlockSettings(block.Type, content, payload); len(settings) > 0 {
		told["settings"] = settings
	}
	if block.Type == graphBlockTypeToDo {
		assignees, _ := todoTaskOf(block.Content)
		people := []any{}
		for _, id := range assignees {
			mention, read, err := notionBlockPersonMention(app, authorization, crdt.Attributes{"mention": "person", "userId": id}, "")
			if err != nil {
				return err
			}
			if read {
				people = append(people, mention["user"])
			}
		}
		if len(people) > 0 {
			told["assignees"] = people
		}
		if due := content["due"]; due != nil {
			told["due"] = due
		}
	}
	// One with nothing to tell is still known for a bundle's by this: a bookmark
	// never given its address, and a file whose settings were taken away.
	if _, file := graphManagedFileBlockTypes[block.Type]; len(told) > 0 || file || block.Type == graphBlockTypeBookmark {
		answer[notionBundleBlockKey] = told
	}
	return nil
}

// notionBundleBlockSaid is a staged block's content less what a bundle alone
// tells of it, which is none of its words.
func notionBundleBlockSaid(content map[string]any) map[string]any {
	said := maps.Clone(content)
	maps.DeleteFunc(said, func(key string, _ any) bool {
		return key == "assignees" || key == "due" ||
			key != "listFormat" && notionBundleSettingKey(key) && !slices.Contains(notionBundleBlockTold, key)
	})
	return said
}

// tellNotionBundleTextColor gives the migration reading a bundle the color a
// text has beside its background, of which Notion's form has the one.
func tellNotionBundleTextColor(authorization notionBlockAuthorization, attributes crdt.Attributes, annotations map[string]any) {
	color, _ := attributes["color"].(string)
	background, _ := attributes["background"].(string)
	if text, behind := textSpanColors(color, background); authorization.Identity.Bundle && text != "" && text != "default" && behind != "" {
		annotations[notionBundleColorKey] = text
	}
}

// content is what a bundle's block tells, as the content of the block of
// blockType made of it keeps it: a person by the ID a migration keeps them by,
// whom the plan's people then name here as they do a mention's.
func (told *notionBundleBlock) content(blockType string) map[string]any {
	content := map[string]any{}
	if told == nil {
		return content
	}
	for key, value := range told.Settings {
		if notionBundleSettingKey(key) && !slices.Contains(notionBundleBlockTold, key) {
			content[key] = value
		}
	}
	if blockType != graphBlockTypeToDo {
		return content
	}
	people := []string{}
	for _, user := range told.Assignees {
		if person, err := notionProviderUserReference(user); err == nil {
			if id, _ := person["userId"].(string); !slices.Contains(people, id) && len(people) < todoAssigneesMax {
				people = append(people, id)
			}
		}
	}
	if len(people) > 0 {
		content["assignees"] = people
	}
	if due, err := parseTodoDue(told.Due); err == nil {
		content["due"] = due
	}
	return content
}

// onto puts what a bundle's block tells on the content a block is staged with,
// and names the keys it put there.
func (told *notionBundleBlock) onto(blockType string, content map[string]any) []string {
	kept := told.content(blockType)
	keys := make([]string, 0, len(kept))
	for key, value := range kept {
		content[key] = value
		keys = append(keys, key)
	}
	slices.Sort(keys)
	// An app's block (content_graph_app_embed.go) has no address of its own.
	if blockType == graphBlockTypeEmbed && content["service"] == graphAppEmbedService {
		delete(content, "url")
	}
	return keys
}

// keepNotionBundleBlock puts on a bundle's staged block what the bundle alone
// tells of it, and beside it how a Leafen that wasn't told would have staged
// it: a run again after one tells by it a block the source changed from one
// this Leafen is only told more of (addedNotionBundleBlock).
func keepNotionBundleBlock(
	app core.App, parentSourceID, parentKind string, blueprint bool, position int, child notionProviderObject, staged []stagedNotionSource,
) error {
	if len(child.told) == 0 {
		return nil
	}
	keys := []string(nil)
	for index := range staged {
		if staged[index].SourceID != child.ID || child.Kept == nil {
			continue
		}
		var err error
		if staged[index].Text, keys, err = child.Kept.staged(staged[index]); err != nil {
			return err
		}
	}
	plain, err := notionBundleBlockUntold(child.told)
	if err != nil {
		return err
	}
	for index := range staged {
		if source := &staged[index]; source.SourceID == child.ID && source.History != nil {
			history := *source.History
			history.Bundle, history.Told = true, keys
			source.History = &history
		}
	}
	before, _, _, err := stageNotionPageChild(app, parentSourceID, parentKind, blueprint, position, plain)
	if err != nil {
		if stableNotionImportFailureCode(err) == "" {
			return err
		}
		return nil
	}
	for index := range staged {
		source := &staged[index]
		at := slices.IndexFunc(before, func(one stagedNotionSource) bool { return one.SourceID == source.SourceID && one.Kind == source.Kind })
		if at < 0 || source.History == nil {
			continue
		}
		text, err := notionBundleFileUntold(before[at].Text)
		if err != nil {
			return err
		}
		if text == source.Text {
			continue
		}
		digest, err := notionMigrationStagedDigest(text)
		if err != nil {
			return err
		}
		history := *source.History
		history.Untold = digest
		source.History = &history
	}
	return nil
}

// staged is a staged block's text with what its bundle tells of it.
func (told *notionBundleBlock) staged(source stagedNotionSource) (string, []string, error) {
	switch {
	case strings.HasPrefix(source.Text, notionFileSourcePrefix):
		metadata, err := decodeNotionFileSourceMetadata(source.Text)
		if err != nil {
			return "", nil, err
		}
		metadata.Settings = map[string]any{}
		keys := told.onto(source.Kind, metadata.Settings)
		if len(keys) == 0 {
			return source.Text, nil, nil
		}
		encoded, err := json.Marshal(metadata)
		return notionFileSourcePrefix + string(encoded), keys, err
	case source.Kind == "block" || source.Kind == graphBlockTypeParagraph:
		plan, err := decodeNotionParagraphSourceText(source.Text)
		if err != nil {
			return "", nil, err
		}
		if plan.Content == nil {
			plan.Content = map[string]any{}
		}
		keys := told.onto(notionStagedBlockType(storedNotionSource{Kind: source.Kind}, &plan), plan.Content)
		if len(keys) == 0 {
			return source.Text, nil, nil
		}
		text, err := encodeNotionParagraphSourcePlan(plan)
		return text, keys, err
	case oneOf(source.Kind, graphBlockTypeTable, graphBlockTypeTableRow, graphBlockTypeBookmark, graphBlockTypeLinkPreview):
		content := map[string]any{}
		if err := json.Unmarshal([]byte(source.Text), &content); err != nil {
			return "", nil, err
		}
		keys := told.onto(source.Kind, content)
		if len(keys) == 0 {
			return source.Text, nil, nil
		}
		encoded, err := json.Marshal(content)
		return string(encoded), keys, err
	}
	return source.Text, nil, nil
}

// notionBundleBlockUntold is a bundle's block as Notion's form alone has it.
func notionBundleBlockUntold(raw json.RawMessage) (notionProviderObject, error) {
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return notionProviderObject{}, err
	}
	notionBundleObjects(value, func(object map[string]any) {
		// A date in a text read as its days do, where a bundle's reads as it
		// is written (notionBlockRichText).
		if mention, _ := object["mention"].(map[string]any); mention != nil && mention["type"] == "date" {
			if date, _ := mention["date"].(map[string]any); date != nil && date[notionBundleDateKey] != nil {
				start, _ := date["start"].(string)
				end, _ := date["end"].(string)
				object["plain_text"] = notionMentionDatePlainText(start, end)
			}
		}
	})
	notionBundleObjects(value, func(object map[string]any) {
		for key := range object {
			if strings.HasPrefix(key, notionBundleKeyPrefix) {
				delete(object, key)
			}
		}
	})
	encoded, err := json.Marshal(value)
	if err != nil {
		return notionProviderObject{}, err
	}
	plain := notionProviderObject{}
	err = json.Unmarshal(encoded, &plain)
	return plain, err
}

// notionBundleFileUntold is a file's staged text from before one knew a
// bundle's file for one (notionFileSourceMetadata.Brought).
func notionBundleFileUntold(text string) (string, error) {
	if !strings.HasPrefix(text, notionFileSourcePrefix) {
		return text, nil
	}
	metadata, err := decodeNotionFileSourceMetadata(text)
	if err != nil || !metadata.Brought {
		return text, err
	}
	metadata.Brought = false
	encoded, err := json.Marshal(metadata)
	return notionFileSourcePrefix + string(encoded), err
}

// notionBundleTold is what a run again is told more of a block a run made
// before, where that is all that differs from what that run was told.
type notionBundleTold struct {
	// Keys are the content keys it is told now.
	Keys []string
	// Theirs says somebody changed the block here since.
	Theirs bool
}

// notionImportStagedHistory is what a run keeps of a staged block beside it.
func notionImportStagedHistory(app core.App, jobID, sourceID string) (notionImportPageHistory, error) {
	encoded, history := "", notionImportPageHistory{}
	found, err := queryRow(app.DB().NewQuery(`
		SELECT [[history]] FROM {{leafen_notion_import_sources}} WHERE [[job_id]]={:jobId} AND [[source_id]]={:sourceId}
	`).Bind(dbx.Params{"jobId": jobID, "sourceId": sourceID}), &encoded)
	if err != nil || !found || encoded == "" {
		return history, err
	}
	return history, json.Unmarshal([]byte(encoded), &history)
}

// addedNotionBundleBlock says whether a block the source reads otherwise than
// the run that last took it was given differs only in what this Leafen is told
// and that run's wasn't; nil when the source changed it.
func addedNotionBundleBlock(
	app core.App, job storedJob, payload notionImportJobPayload, sourceID string, stored storedNotionBlock, document *notionYgoDocument,
) (*notionBundleTold, error) {
	history, err := notionImportStagedHistory(app, job.ID, sourceID)
	if err != nil || history.Untold == "" {
		return nil, err
	}
	taken, err := notionMigrationLedgerState(app, payload.MigrationID, sourceID, notionMigrationLedgerBlockSource)
	if err != nil || taken != history.Untold {
		return nil, err
	}
	theirs, err := notionMigrationBlockTheirs(app, payload.MigrationID, sourceID, stored, document)
	return &notionBundleTold{Keys: history.Told, Theirs: theirs}, err
}

// notionMigrationBlockTheirs says whether somebody changed a block since a run
// left it, as far as the ledger knows.
func notionMigrationBlockTheirs(
	app core.App, migrationID, sourceID string, stored storedNotionBlock, document *notionYgoDocument,
) (bool, error) {
	left, err := notionMigrationLedgerState(app, migrationID, sourceID, "block")
	if err != nil || left == "" {
		return false, err
	}
	if document == nil {
		if document, err = loadNotionYgoDocument(app, stored.PageID, map[string]*notionYgoDocument{}); err != nil {
			return false, err
		}
	}
	untouched, err := notionMigrationBlockAsLeft(stored, document, left)
	return err == nil && !untouched, err
}

// settledNotionBundleFile gives a file block's content the settings its bundle
// tells of it, in place of those a run left it: one the source took away goes,
// unless somebody changed the block here since. What the editor read for the
// block stays.
func settledNotionBundleFile(
	app core.App, job storedJob, payload notionImportJobPayload, sourceID string, stored storedNotionBlock,
	settings, content map[string]any,
) error {
	history, err := notionImportStagedHistory(app, job.ID, sourceID)
	if err != nil || !history.Bundle {
		return err
	}
	theirs, err := notionMigrationBlockTheirs(app, payload.MigrationID, sourceID, stored, nil)
	if err != nil {
		return err
	}
	for key := range notionBundleBlockSettings(stored.Type, content, map[string]any{}) {
		if _, told := settings[key]; !told && !theirs && !graphBlockFillKeys[stored.Type][key] {
			delete(content, key)
		}
	}
	maps.Copy(content, settings)
	return nil
}

// into gives a block somebody changed since what this Leafen is told more of
// it, where the block has none of its own; the rest of it stays theirs. It
// says whether that is anything.
func (told *notionBundleTold) into(stored string, now map[string]any) (json.RawMessage, bool, error) {
	content := map[string]any{}
	if err := json.Unmarshal([]byte(stored), &content); err != nil {
		return nil, false, err
	}
	added := false
	for _, key := range told.Keys {
		value, given := now[key]
		if _, has := content[key]; given && !has {
			content[key], added = value, true
		}
	}
	encoded, err := json.Marshal(content)
	return encoded, added, err
}
