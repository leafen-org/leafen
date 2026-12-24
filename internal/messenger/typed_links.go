package messenger

import (
	"regexp"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// typedAddress is an address written as words in a message's text:
// http(s)://… or www.…, up to a space, a < or > or a quote — what the screens'
// composer makes a link of as it is typed (messenger-web/src/typedLinks.ts).
var typedAddress = regexp.MustCompile(`(?i)\b(?:https?://|www\.)[^\s<>"]+`)

// keptAsWritten is what in a message's text stays as it is: a code block (to
// the end, where it isn't closed, as the screens draw it), code in a line, and
// what is already between < and > — a link, a person, a channel.
var keptAsWritten = regexp.MustCompile("(?s)```.*?(?:```|\\z)|`[^`\\n]+`|<[^<>\\n]*>")

// textArg is the text a call gives a message, with the addresses written in
// it as words made links, as Slack's chat.postMessage makes them unless asked
// not to (parse=none): <https://…>, and www.… opened over http under its own
// words (<http://www.…|www.…>). Words longer than a message may hold are
// left as they are: making links only lengthens them, so the length check
// after refuses them all the same, and nothing is worked over first for
// what won't be kept.
func textArg(call *slackapi.Call) string {
	text, _ := call.Args["text"].(string)
	if arg(call, "parse") == "none" {
		return text
	}
	return linkedText(text)
}

// linkedText is a text with the addresses written in it made links.
func linkedText(text string) string {
	if tooLong(text) {
		return text
	}
	var linked strings.Builder
	from := 0
	for _, kept := range append(keptAsWritten.FindAllStringIndex(text, -1), []int{len(text), len(text)}) {
		linked.WriteString(typedAddress.ReplaceAllStringFunc(text[from:kept[0]], typedLinkOf))
		linked.WriteString(text[kept[0]:kept[1]])
		from = kept[1]
	}
	return linked.String()
}

// typedLinkOf is an address found in words as a link, the stops after it, a
// closing bracket it didn't open and a < or > written as mrkdwn writes them
// (&lt; &gt;) left as words. Its brackets are counted once, each one left off
// its end taken off the count, so the work goes with its length (the screens'
// trimmedLink, messenger-web/src/typedLinks.ts, does the same).
func typedLinkOf(found string) string {
	for _, sign := range []string{"&lt;", "&gt;"} {
		if at := strings.Index(found, sign); at >= 0 {
			return typedLinkOf(found[:at]) + found[at:]
		}
	}
	address := strings.TrimRight(found, `.,;:!?'"`)
	for _, pair := range [][2]string{{"(", ")"}, {"[", "]"}} {
		opened, closed := strings.Count(address, pair[0]), strings.Count(address, pair[1])
		for opened < closed && strings.HasSuffix(address, pair[1]) {
			address = address[:len(address)-1]
			closed--
		}
	}
	if len(address) < 8 {
		return found
	}
	after := found[len(address):]
	if strings.HasPrefix(strings.ToLower(address), "www.") {
		return "<http://" + address + "|" + address + ">" + after
	}
	return "<" + address + ">" + after
}
