package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/bringin"
)

// What is told of a thing as it is put away in leafen_held_things
// (keepHeldThing): where it sends to, whether it has anywhere to send, and
// what it is the same thing as.

// heldIDPattern is how a held thing's ID is written. A copy that has its own
// row is named by the one it was copied from, and what is its own after
// heldCopyMark: opening and shutting the first follows its copies.
var heldIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}(~[A-Za-z0-9_-]{1,64})?$`)

const heldCopyMark = "~"

// heldOriginalID is the ID of the thing a held thing is or was copied from.
func heldOriginalID(id string) string {
	original, _, _ := strings.Cut(id, heldCopyMark)
	return original
}

// heldBringIn names the part of what was brought in that a thing came with.
func heldBringIn(bringInID string, part int) string { return bringInID + ":" + strconv.Itoa(part) }

// heldStepTo are the places outside this server a step sends to, as a person
// reads them, whole: none for a step that reaches people and pages here. An
// app's action is outside, as what the app does with it isn't told by the step.
func heldStepTo(step any) []string {
	places := []string{}
	walkSendingSteps(step, func(step map[string]any) {
		switch mapString(step, "type") {
		case interactiveAutomationActionSendWebhook:
			places = append(places, mapString(step, "url"))
		case interactiveAutomationActionSendEmail:
			places = append(places, mapString(step, "recipientEmail"))
		case interactiveAutomationActionSendSlack:
			if channel := mapString(step, "channelId"); channel != "" {
				places = append(places, "Slack "+channel)
			}
		case interactiveAutomationActionRunAppAction:
			if installed := mapString(step, "appInstallId"); installed != "" {
				places = append(places, installed+" "+mapString(step, "appAction"))
			}
		}
	})
	places = slices.DeleteFunc(places, func(place string) bool { return strings.TrimSpace(place) == "" })
	slices.Sort(places)
	return slices.Compact(places)
}

// heldStepBlank is whether a step that sends has nowhere to send it yet: a
// file Leafen shares holds each such step by its kind alone.
func heldStepBlank(step any) bool {
	blank := false
	walkSendingSteps(step, func(step map[string]any) {
		switch mapString(step, "type") {
		case interactiveAutomationActionSendWebhook:
			blank = blank || mapString(step, "url") == ""
		case interactiveAutomationActionSendEmail:
			blank = blank || mapString(step, "recipientEmail") == ""
		case interactiveAutomationActionSendSlack:
			blank = blank || mapString(step, "connectionId") == "" || mapString(step, "channelId") == ""
		case interactiveAutomationActionRunAppAction:
			blank = blank || mapString(step, "appInstallId") == ""
		case interactiveAutomationActionSendNotification:
			people, _ := step["recipientIds"].([]any)
			sources, _ := step["recipientSources"].([]any)
			blank = blank || len(people)+len(sources) == 0
		}
	})
	return blank
}

// walkSendingSteps hands visit each step that sends something, a step itself
// or one of a button it puts on a page, however deep.
func walkSendingSteps(value any, visit func(step map[string]any)) {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			walkSendingSteps(item, visit)
		}
	case map[string]any:
		if sendingSteps[mapString(typed, "type")] {
			visit(typed)
			return
		}
		for _, item := range typed {
			walkSendingSteps(item, visit)
		}
	}
}

// heldDigest is of what was put away, without what a copy of it names anew:
// its own ID and those of the properties, databases and pages here it names.
// Brought in again, the same thing going to the same place has the same.
func heldDigest(what bringin.HeldWhat, value json.RawMessage) string {
	var kept any
	if json.Unmarshal(value, &kept) == nil {
		if encoded, err := json.Marshal(heldValueUnnamed("", kept)); err == nil {
			value = encoded
		}
	}
	digest := sha256.Sum256(append([]byte(string(what)+"\n"), value...))
	return hex.EncodeToString(digest[:])
}

func heldValueUnnamed(field string, value any) any {
	switch typed := value.(type) {
	case string:
		if field == "id" || buttonStepReferenceKind(field) != "" || workspaceImportArchiveIDShaped(typed) {
			return ""
		}
	case []any:
		unnamed := make([]any, len(typed))
		for index, item := range typed {
			unnamed[index] = heldValueUnnamed(field, item)
		}
		return unnamed
	case map[string]any:
		unnamed := make(map[string]any, len(typed))
		for key, item := range typed {
			unnamed[key] = heldValueUnnamed(key, item)
		}
		return unnamed
	}
	return value
}

// heldHTMLDigest is an HTML file's, by the SHA-256 of its bytes: a copy of the
// file, or the same file under another name, is the same screen.
func heldHTMLDigest(sha256Hex string) string { return "html:" + strings.ToLower(sha256Hex) }
