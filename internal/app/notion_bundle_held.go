package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
)

// A Leafen file another server made goes among a workspace's pages by way of a
// workspace of its own (docs/bundle.md), where the door every such file comes
// in by takes out of it what would reach another site by itself
// (pages_bring_in_gate.go). The migration that takes it on from there reads
// that workspace through the Notion-compatible API, which has no place for a
// thing kept shut: a screen's address came across as this server's own address
// of the thing, and with the workspace the thing went, its address with it.
//
// So the migration is told such a block by an address that names what was put
// away by its digest — the same however often the file is brought in again,
// for a run again to find it unchanged — and as the block is written here, the
// thing is kept here too, shut, under the block. What no block names is brought
// last (notion_bundle_held_fields.go).

// notionBundleHeldOrigin is on a name no one can hold, as a held thing's
// address written back is (heldNamedByAddress).
const notionBundleHeldOrigin = "https://held.invalid"

// heldNamed names what came in shut in a bundle's answer by its digest: a
// screen's block in its address, and an app's block, which has none, where the
// rest its workspace keeps of it is told (notion_bundle_block_settings.go).
func (ids notionBundleIDs) heldNamed(value any) error {
	named, blocks := []string{}, []map[string]any{}
	notionBundleObjects(value, func(object map[string]any) {
		told, _ := object[notionBundleBlockKey].(map[string]any)
		settings, _ := told["settings"].(map[string]any)
		if id := heldIDIn(settings); id != "" {
			named, blocks = append(named, id), append(blocks, settings)
		}
	})
	notionBundleStrings(value, func(text string) string {
		if id := heldIDOfAddress(text); id != "" {
			named = append(named, id)
		}
		return text
	})
	if len(named) == 0 {
		return nil
	}
	slices.Sort(named)
	things, err := heldThingsOf(ids.app, ids.stagingID, slices.Compact(named))
	if err != nil {
		return err
	}
	for _, settings := range blocks {
		if thing, found := things[heldIDIn(settings)]; found {
			settings[heldKey] = thing.Digest
		} else {
			delete(settings, heldKey)
		}
	}
	notionBundleStrings(value, func(text string) string {
		if thing, found := things[heldIDOfAddress(text)]; found {
			return notionBundleHeldOrigin + heldAddressPath + thing.Digest
		}
		return text
	})
	return nil
}

// notionBundleHeldDigest is the digest an address the migration was told
// names, "" for any other.
func notionBundleHeldDigest(address string) string {
	if !strings.HasPrefix(address, notionBundleHeldOrigin+heldAddressPath) {
		return ""
	}
	return heldIDOfAddress(address)
}

// notionBundleHeldID is what a thing brought so is named here: the same each
// time the file is brought in again, so one opened here stays open.
func notionBundleHeldID(workspaceID, at, field, digest string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(strings.Join([]string{"bundle-held", workspaceID, at, field, digest}, "\x00"))).String()
}

// keepNotionBundleHeld keeps here what came in shut of the blocks a migration
// writes, by the digest its bundle told each by.
func keepNotionBundleHeld(app core.App, workspaceID, pageID string, operations []graphOperation) ([]graphOperation, error) {
	kept := operations
	for index, operation := range operations {
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil ||
			!bytes.Contains(operation.Block.Content, []byte(notionBundleHeldOrigin)) && !bytes.Contains(operation.Block.Content, heldMark) {
			continue
		}
		content := map[string]any{}
		if json.Unmarshal(operation.Block.Content, &content) != nil {
			continue
		}
		digest := notionBundleHeldDigest(mapString(content, "url"))
		if name := heldIDIn(content); digest == "" && content["service"] == graphAppEmbedService && len(name) == 2*sha256.Size {
			digest = name
		}
		if digest == "" {
			continue
		}
		if err := holdNotionBundleFrame(app, workspaceID, pageID, operation.Block.ID, digest, content); err != nil {
			return nil, err
		}
		encoded, err := json.Marshal(content)
		if err != nil {
			return nil, err
		}
		if &kept[0] == &operations[0] {
			kept = slices.Clone(operations)
		}
		block := *operation.Block
		block.Content = encoded
		kept[index].Block = &block
	}
	return kept, nil
}

// holdNotionBundleFrame has a block's content name the thing kept here of the
// digest, in place of the address the migration read. One that shows that very
// address here already goes on showing it: nobody is asked again of what a run
// before brought open.
func holdNotionBundleFrame(app core.App, workspaceID, pageID, blockID, digest string, content map[string]any) error {
	things, err := heldThingRows(app, `[[digest]] = {:digest} AND [[what]] = 'frame' AND [[field]] = '' AND [[workspace_id]] IN (
			SELECT [[bundle]].[[staging_workspace_id]] FROM {{leafen_bundle_import_sources}} [[bundle]]
			JOIN {{leafen_notion_import_connections}} [[connection]] ON [[connection]].[[id]] = [[bundle]].[[connection_id]]
			WHERE [[connection]].[[workspace_id]] = {:workspace})`, dbx.Params{"digest": digest, "workspace": workspaceID}, nil)
	if err != nil {
		return err
	}
	if content["service"] != graphAppEmbedService {
		for field := range withoutBroughtShape(content) {
			delete(content, field)
		}
	}
	id := notionBundleHeldID(workspaceID, blockID, "", digest)
	content[heldKey] = id
	if len(things) == 0 {
		return nil // Its workspace is gone, and what it was with it.
	}
	thing, taken := things[0], map[string]any{}
	var stands string
	if found, err := queryRow(app.DB().NewQuery(`SELECT [[content]] FROM {{leafen_blocks}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": blockID}), &stands); err != nil {
		return err
	} else if found && json.Unmarshal(thing.Value, &taken) == nil {
		here := map[string]any{}
		if address := mapString(taken, "url"); json.Unmarshal([]byte(stands), &here) == nil && address != "" && here["url"] == address {
			delete(content, heldKey)
			for field, value := range taken {
				content[field] = value
			}
			return nil
		}
	}
	thing.ID, thing.WorkspaceID, thing.PageID, thing.BlockID, thing.State = id, workspaceID, pageID, blockID, heldShutAgain(thing.State)
	_, err = keepHeldThing(app, thing)
	return err
}

// takeNotionBundleFile gives a file's block a run made before the address its
// source has now, where the one it has was put away and is another.
func takeNotionBundleFile(app core.App, blockType, address string, content map[string]any) error {
	id := heldIDIn(content)
	if id == "" || address == "" {
		return nil
	}
	if digest := notionBundleHeldDigest(address); digest != "" {
		if same, err := heldThingRows(app, `[[id]] = {:id} AND [[digest]] = {:digest}`, dbx.Params{"id": id, "digest": digest}, nil); err != nil || len(same) > 0 {
			return err
		}
	}
	delete(content, heldKey)
	content["url"] = address
	if blockType == graphBlockTypeFile {
		content["source"] = graphExternalFileSource
	}
	return nil
}
