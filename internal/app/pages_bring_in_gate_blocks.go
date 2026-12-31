package app

import (
	"encoding/json"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/bringin"
)

// What a block that comes in by the door keeps, and what is taken out of it:
// the address of another site's screen, player, picture or file, a button's
// steps that send, an app's settings from there (pages_bring_in_gate.go).

// broughtFrames are the kinds of block that show what is kept on another site.
var broughtFrames = map[string]bool{
	graphBlockTypeEmbed: true, graphBlockTypeVideo: true, graphBlockTypeImage: true, graphBlockTypeAudio: true,
	graphBlockTypePDF: true, graphBlockTypeFile: true,
}

// broughtFrameShape is what stays of such a block while it is shut: how large
// it is and what was written under it.
var broughtFrameShape = map[string]bool{
	"width": true, "height": true, "sizedWidth": true, "fullWidth": true, "align": true, "videoWidth": true, "videoHeight": true,
	"caption": true, "captionVisible": true, "color": true, "altText": true,
}

// blockOf gates a block as a line, a template or the trash has one.
func (line *broughtLine) blockOf(block map[string]any, blockID, at string) {
	content, _ := block["content"].(map[string]any)
	if content == nil {
		return
	}
	line.block(mapString(block, "type"), content, blockID, strings.TrimPrefix(at+".content", "."), "")
}

// block gates a block's content. named is what a button that puts the block in
// is called, "" for one that stands on a page.
func (line *broughtLine) block(blockType string, content map[string]any, blockID, at, named string) {
	if kept, was := takeKeptShut(content); was {
		// What the file says stood shut is looked at as what comes from anywhere is:
		// a page of its own said to be a picture is one all the same. No frame has steps.
		defer line.shutly()()
		nameBroughtFieldsWithin(kept, broughtContentFields)
		delete(kept, buttonBlockStepsKey)
		maps.Copy(content, kept)
	}
	// Whatever kind of block holds them: it may be turned into a button.
	if document, _ := content[buttonBlockStepsKey].(map[string]any); document != nil {
		line.steps(document, at+"."+buttonBlockStepsKey, blockID, "")
	}
	if !line.gate.Shut {
		if slices.ContainsFunc(line.heldBeside(), func(held heldInArchive) bool { return held.Field == heldFieldHTML }) {
			line.html(content, blockID, at)
		}
		return
	}
	switch {
	case blockType == graphBlockTypeEmbed && mapString(content, "service") == graphAppEmbedService:
		// What someone else wrote for an app to go by. An app installed here
		// that sends nothing out reads it all the same, which is seen as it is
		// read: what is installed changes.
		if props, _ := content["props"].(map[string]any); len(props) > 0 {
			delete(content, "props")
			content[heldKey] = line.hold(at, broughtHeld{What: bringin.HeldFrame, Name: mapString(content, "name"), Block: blockID,
				Value: broughtJSON(map[string]any{"props": props}), To: broughtAddresses(props, nil)})
		}
	case broughtFrames[blockType] && content[heldKey] == nil && content["fileId"] == nil && !broughtPlayer(blockType, content):
		// One of the file's own files stays; whatever else its block names goes
		// by itself below.
		if whole := withoutBroughtShape(content); len(broughtAddresses(whole, broughtFrameWords)) > 0 {
			for field := range whole {
				delete(content, field)
			}
			content[heldKey] = line.frame(whole, blockID, at)
		}
	case blockType == graphBlockTypeBookmark:
		// Pressed, it opens its address; its page isn't read again for the
		// picture that was taken out.
		if address := broughtAddress(mapString(content, "url")); address != "" {
			content["url"] = address
			content["metadataUrl"] = ""
			line.addresses("block", blockID, broughtInBlock(at), content, broughtBookmarkWords)
			content["metadataUrl"] = address
			if _, there := content["imageUrl"]; !there {
				content["imageUrl"] = ""
			}
			return
		}
	}
	if document, there := content[buttonBlockStepsKey]; there {
		delete(content, buttonBlockStepsKey)
		defer func() { content[buttonBlockStepsKey] = document }()
	}
	line.html(content, blockID, at)
	words := broughtBlockWords
	// A link's card is a link: nothing is asked of its address until it is pressed.
	if blockType == graphBlockTypeLinkPreview || broughtFrames[blockType] && broughtPlayer(blockType, content) {
		words = func(path []string) bool { return len(path) == 1 && path[0] == "url" || broughtBlockWords(path) }
	}
	line.addresses("block", blockID, broughtInBlock(at), content, words)
}

// broughtInBlock is where a field stands in the content of the block a held
// thing names, "" for the content itself.
func broughtInBlock(at string) string {
	if _, nested, found := strings.Cut(at, "content."); found {
		return nested
	}
	return ""
}

// broughtBlockWords are the fields of a block that are pressed, or only read.
func broughtBlockWords(path []string) bool {
	switch path[len(path)-1] {
	case "imageLink", "altText", "label", "expression":
		return true
	}
	return false
}

func broughtBookmarkWords(path []string) bool {
	switch path[len(path)-1] {
	case "url", "title", "description", "provider":
		return len(path) == 1
	}
	return false
}

func withoutBroughtShape(content map[string]any) map[string]any {
	whole := map[string]any{}
	for field, value := range content {
		if !broughtFrameShape[field] && field != heldKey {
			whole[field] = value
		}
	}
	return whole
}

// frame keeps apart what a block that shows another site's was given.
func (line *broughtLine) frame(whole map[string]any, blockID, at string) string {
	name := mapString(whole, "title")
	if name == "" {
		name = mapString(whole, "name")
	}
	return line.hold(at, broughtHeld{What: bringin.HeldFrame, Value: broughtJSON(whole), To: broughtAddresses(whole, broughtFrameWords), Name: name, Block: blockID})
}

// broughtFrameWords is what of a frame a person presses.
func broughtFrameWords(path []string) bool { return path[len(path)-1] == "imageLink" }

// html notes a web page among the file's own files, which runs in a frame as
// the page it is on opens. The block and its file come in as they are; whether
// the frame opens is asked of its bytes, by their SHA-256 counted here.
func (line *broughtLine) html(content map[string]any, blockID, at string) {
	sourceID, marked := strings.CutPrefix(mapString(content, "fileId"), workspaceImportArchiveFileMarkerPrefix)
	if !marked || line.file == nil {
		return
	}
	file, err := line.file(sourceID)
	if err != nil {
		line.failed = err
		return
	}
	if !strings.HasPrefix(file.ContentType, "text/html") {
		return
	}
	line.hold(at+"\x00html", broughtHeld{What: bringin.HeldFrame, Name: file.Name, Block: blockID, Record: "html", Path: file.SHA256,
		Value: broughtJSON(map[string]any{"sha256": file.SHA256, "name": file.Name})})
}

// broughtPlayers are the addresses of a known player's videos, and how each is
// written: a video's own page, or its player. Nothing else of those sites is
// left open — an address of theirs that sends on to another is one of them.
var broughtPlayers = regexp.MustCompile(`^https://(?:` +
	`(?:www\.|m\.)?youtube\.com/(?:embed|shorts)/[A-Za-z0-9_-]+/?|(?:www\.)?youtube-nocookie\.com/embed/[A-Za-z0-9_-]+/?|youtu\.be/[A-Za-z0-9_-]+/?|` +
	`(?:www\.|m\.)?youtube\.com/watch|` +
	`(?:www\.)?vimeo\.com/[0-9]+/?|player\.vimeo\.com/video/[0-9]+/?|` +
	`(?:www\.)?loom\.com/(?:share|embed)/[A-Za-z0-9_-]+/?` +
	`)(?:\?[!-~]*)?$`)

// broughtPlayer is whether a block shows a known player's video, which stays
// open: nobody but the player is told of the page it is on.
func broughtPlayer(blockType string, content map[string]any) bool {
	if blockType != graphBlockTypeEmbed && blockType != graphBlockTypeVideo {
		return false
	}
	address := mapString(content, "url")
	if !broughtPlayers.MatchString(address) || strings.ContainsAny(address, `\"'<>`) {
		return false
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.User != nil || parsed.Port() != "" {
		return false
	}
	if parsed.Path != "/watch" {
		return true
	}
	video := parsed.Query().Get("v")
	return video != "" && !strings.ContainsFunc(video, func(letter rune) bool {
		return !(letter >= 'a' && letter <= 'z' || letter >= 'A' && letter <= 'Z' || letter >= '0' && letter <= '9' || letter == '_' || letter == '-')
	})
}

// takeKeptShut takes out what a file says stood shut where it was made, and
// whether it said so: what was kept there, nil where only a number came. A
// number is another server's, and names nothing here.
func takeKeptShut(holder map[string]any) (map[string]any, bool) {
	kept, there := holder[heldKey]
	if !there {
		return nil, false
	}
	delete(holder, heldKey)
	whole, _ := kept.(map[string]any)
	value, _ := whole["value"].(map[string]any)
	return value, true
}

// shutly has what is gone through until it is ended come in as it does from
// anywhere, whoever made the file.
func (line *broughtLine) shutly() (ended func()) {
	was := line.gate.Shut
	line.gate.Shut = true
	return func() { line.gate.Shut = was }
}

// steps gates the steps of a button, or of an automation (automationID). A step
// that sends is taken out whole, and keeps its place by its kind and its ID; a
// button that another puts in a page is gone through as one that stands on it.
// It gives where they send, outside this server.
func (line *broughtLine) steps(document map[string]any, at, blockID, automationID string) []string {
	label := mapString(document, "label")
	if automationID != "" {
		label = mapString(line.value, "name")
	}
	to := []string{}
	actions, _ := document["actions"].([]any)
	for index, raw := range actions {
		step, _ := raw.(map[string]any)
		if step == nil {
			continue
		}
		if closed := line.stepClosedThere(step, index); closed != nil && automationID == "" {
			actions[index] = closed
			continue
		}
		stepAt := at + ".actions." + strconv.Itoa(index)
		whole, shut := line.stepShut(step, index, func(kept map[string]any) { line.insertedBlocks(kept, blockID, stepAt, label) })
		if !shut {
			line.insertedBlocks(whole, blockID, stepAt, label)
			// Where it sends from a place no one has heard of.
			if shut = line.gate.Shut && broughtStillSends(whole); !shut {
				continue
			}
		}
		held := broughtHeld{What: bringin.HeldSends, Blank: heldStepBlank(whole), Value: broughtJSON(whole), To: heldStepTo(whole), Name: label, Block: blockID}
		if !stepSends(whole) {
			held.To = broughtAddresses(whole, broughtStepWords)
		}
		switch {
		case automationID != "":
			held.Record, held.RecordID = "step", automationID
		case blockID == "":
			held.Record, held.RecordID = "step", line.id
		}
		to = append(to, held.To...)
		actions[index] = map[string]any{"id": whole["id"], "type": whole["type"], heldKey: line.hold(stepAt, held)}
	}
	slices.Sort(to)
	return slices.Compact(to)
}

// stepClosedThere is a button's step as whoever made the file had it who was
// shown nothing of it, nil for any other. The file has nothing of it to bring, and
// nothing else it says beside that is taken: whoever brings it in is told that it
// waits to be chosen again (settingsSight.keepSteps).
func (line *broughtLine) stepClosedThere(step map[string]any, index int) map[string]any {
	if !line.gate.Shut || step[settingClosedKey] != true || step[heldKey] != nil {
		return nil
	}
	id := mapString(step, "id")
	if id == "" {
		id = "step-" + strconv.Itoa(index+1)
	}
	return map[string]any{"id": id, "type": step["type"], settingClosedKey: true}
}

// stepShut is a step as the file has it, and whether it comes in shut: one that
// sends, one that stood shut where the file was made, and one that would put
// another site's picture or file in a page. What one that stood shut puts in is
// gone through too (inserted): it says nothing of that by standing shut.
func (line *broughtLine) stepShut(step map[string]any, index int, inserted func(kept map[string]any)) (map[string]any, bool) {
	// Said to be closed to somebody, or allowed: another's word.
	whole, was := takeKeptShut(step)
	stood := whole != nil
	if stood {
		nameBroughtFieldsWithin(whole, broughtContentFields)
		whole["id"], whole["type"] = step["id"], step["type"]
	} else {
		whole = step
	}
	if line.gate.Shut || was {
		for _, said := range []string{settingClosedKey, settingClosedWithoutEditKey, "approved", heldKey} {
			delete(whole, said)
		}
	}
	if (line.gate.Shut || was) && mapString(whole, "id") == "" {
		whole["id"] = "step-" + strconv.Itoa(index+1)
	}
	if stood {
		defer line.shutly()()
		inserted(whole)
		return whole, true
	}
	if !line.gate.Shut {
		return whole, false
	}
	return whole, sendingSteps[mapString(whole, "type")] || len(broughtAddresses(whole, broughtStepWords)) > 0
}

// broughtStepWords are the fields of a step that are pressed, or only read, and
// the blocks it puts in, which are gone through one by one (insertedBlocks).
func broughtStepWords(path []string) bool {
	return path[0] == "blocks" || len(path) == 1 && path[0] == "url" || broughtRecordWords(path)
}

// broughtStillSends is whether anything of a step sends that isn't shut.
func broughtStillSends(value any) bool {
	switch typed := value.(type) {
	case []any:
		return slices.ContainsFunc(typed, broughtStillSends)
	case map[string]any:
		if typed[heldKey] != nil {
			return false
		}
		if sendingSteps[mapString(typed, "type")] {
			return true
		}
		for _, one := range typed {
			if broughtStillSends(one) {
				return true
			}
		}
	}
	return false
}

// insertedBlocks gates the blocks a step puts in, and those under them.
func (line *broughtLine) insertedBlocks(holder map[string]any, blockID, at, label string) {
	for _, field := range []string{"blocks", "children"} {
		blocks, _ := holder[field].([]any)
		for index, raw := range blocks {
			block, _ := raw.(map[string]any)
			if block == nil {
				continue
			}
			blockAt := at + "." + field + "." + strconv.Itoa(index)
			if content, _ := block["content"].(map[string]any); content != nil {
				line.block(mapString(block, "type"), content, blockID, blockAt+".content", label)
			}
			line.insertedBlocks(block, blockID, blockAt, label)
		}
	}
}

// automation gates a database's automation: it comes in off, whatever the file
// says it was, and one that was on is kept as such beside its steps, to be
// turned on with them. One that was off is off, and stays so once its steps are
// opened.
func (line *broughtLine) automation() {
	document, _ := line.value["actionDocument"].(map[string]any)
	status := mapString(line.value, "status")
	stoodShut := false
	for _, held := range line.heldBeside() {
		was := struct {
			Status string `json:"status"`
		}{}
		if held.What == bringin.HeldAutomation && held.Field == "" && json.Unmarshal(held.Value, &was) == nil && was.Status == databaseAutomationStatusActive {
			status, stoodShut = was.Status, true
		}
	}
	to := line.steps(document, "actionDocument", "", line.id)
	if !line.gate.Shut && !stoodShut || status != databaseAutomationStatusActive {
		return
	}
	line.value["status"], line.value["pausedReason"] = databaseAutomationStatusDisabled, ""
	line.hold("automation", broughtHeld{
		What: bringin.HeldAutomation, To: to, Name: mapString(line.value, "name"), Record: "step", RecordID: line.id,
		Value: broughtJSON(map[string]any{"status": status}),
	})
}
