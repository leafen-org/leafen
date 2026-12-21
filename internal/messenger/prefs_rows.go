package messenger

import (
	"regexp"
	"slices"
	"strings"
)

// More of the preferences a person keeps, as the rows of Slack's preferences
// window name them ("" as each comes by default), kept with the others
// (prefRules) as the package starts.
var rowPrefRules = map[string]func(string) bool{
	// 가용성: "In a huddle" as one's status while in one ("" on).
	prefHuddleStatus: trueOrFalse,
	// 알림: notices on computers and on phones ("" on); thread replies and
	// new huddles heard of ("" on); phones by a level of their own ("" off,
	// "" as the computers' level); a reminder set for a day alone at a time
	// ("" 9 in the morning); how long phones wait for one to be away
	// (phoneWaits); a phone's word on what one missed after two weeks away
	// ("" on); messages' words in notices ("" on); no sound for messages'
	// notices nor for huddles' ("" off), and the huddles' sound.
	"notify_desktop":      trueOrFalse,
	"notify_mobile":       trueOrFalse,
	"notify_threads":      trueOrFalse,
	"notify_huddles":      trueOrFalse,
	"mobile_override":     trueOrFalse,
	"notify_mobile_level": oneOf("", "all", "mentions", "nothing"),
	"reminder_time":       clockOrNone,
	"mobile_push_after":   oneOf(phoneWaits...),
	"inactive_summary":    trueOrFalse,
	"notify_preview":      trueOrFalse,
	// Told in a direct message as someone they invited comes ("" on).
	prefArrivals:    trueOrFalse,
	"mute_messages": trueOrFalse,
	"mute_huddles":  trueOrFalse,
	"huddle_sound":  oneOf(huddleSounds...),
	// 홈: suggestions for starting out in a new channel ("" on).
	"channel_suggestions": trueOrFalse,
	// 언어 및 지역: the keyboard's layout, by which the shortcuts' keys read
	// ("" English (US)).
	"keyboard_layout": oneOf(keyboardLayouts...),
	// 접근성: the simplified layout ("" never turned on, so it introduces
	// itself), and whether a message's tools come whole under the pointer
	// there ("" folded, "hover"); a rail tab's preview while the pointer
	// rests on it ("" on);
	// links underlined, animation ("" off, on); ↑ in a message
	// field ("" to the list while it is empty, "list" from its first line
	// too, "edit" editing one's last message); a list's keys ("" data
	// entry, "full"); new messages and a huddle's emoji told a screen
	// reader as they come, and a sound as an emoji is sent or comes in a
	// huddle ("" on); the parts it says of a message in their order, "-"
	// before one left out ("" as they come).
	"simple_layout":           trueOrFalse,
	"simple_tools":            oneOf("", "hover"),
	"tab_previews":            trueOrFalse,
	"underline_links":         trueOrFalse,
	"animations":              trueOrFalse,
	"empty_up":                oneOf("", "list", "edit"),
	"list_keyboard":           oneOf("", "full"),
	"message_reading":         messageParts,
	"reader_new_messages":     trueOrFalse,
	"reader_huddle_reactions": trueOrFalse,
	"reader_huddle_sounds":    trueOrFalse,
	// 오디오 및 비디오: one's background blurred as a huddle starts one's
	// camera ("" off).
	"huddle_blur": trueOrFalse,
	// 연결된 계정: apps may ask to connect one's account ("" on).
	"app_connections": trueOrFalse,
}

// prefArrivals is whether one hears that someone they invited came.
const prefArrivals = "invite_arrivals"

func init() {
	for name, rule := range rowPrefRules {
		prefRules[name] = rule
	}
}

// prefHuddleStatus is whether one's status says one is in a huddle.
const prefHuddleStatus = "auto_status_huddle"

// huddleSounds are the sounds a huddle's ring may make, Slack's list.
var huddleSounds = []string{"", "ding", "wow", "here", "hi", "knock", "hold", "haha", "hummus", "boop", "boop_plus"}

// keyboardLayouts are the layouts the shortcuts' keys may be read by.
var keyboardLayouts = []string{"", "pt-BR", "pt-BR-abnt", "de", "en-GB", "en-US", "es", "fr", "it", "zh-Hant", "zh-Hans", "ja", "ko"}

// messagePart is a part of a message a screen reader says, as the screens
// name it (messenger-web/src/messageReading.ts), "-" before one not said.
var messagePart = regexp.MustCompile(`^-?[a-z]{2,20}$`)

// messageParts is an order of them, each once: one the screens don't know
// is left out by them, so a newer screen's is kept for it.
func messageParts(value string) bool {
	if value == "" {
		return true
	}
	seen := map[string]bool{}
	for part := range strings.SplitSeq(value, ",") {
		name := strings.TrimPrefix(part, "-")
		if !messagePart.MatchString(part) || seen[name] || len(seen) == 40 {
			return false
		}
		seen[name] = true
	}
	return true
}

func oneOf(values ...string) func(string) bool {
	return func(value string) bool { return slices.Contains(values, value) }
}
