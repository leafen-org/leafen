package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"leafen.org/leafen/internal/directions"
)

// An outside service's tool, or an app's action that reaches outside, goes to
// whom its input says, and only the tool knows which of its fields say so: a
// conversation's number, who is let see it, a search asked of someone else's
// server. So all it is given is where it goes, and a yes to one is to that one
// alone, but for the words it says there, which are given by a name everyone
// calls them by.

var (
	outsideSaysTool      = mcpWords{"연결한 서비스 %s의 “%s” 도구를 씁니다", "Uses “%[2]s” of %[1]s, a connected service"}
	outsideSaysApp       = mcpWords{"앱을 실행합니다: ‘%s’의 ‘%s’", "Runs an app’s action: “%[2]s” of “%[1]s”"}
	outsideSaysAppSeen   = mcpWords{"밖의 사람이 들어오는 앱을 실행합니다: ‘%s’의 ‘%s’", "Runs an action of an app that people from outside come to: “%[2]s” of “%[1]s”"}
	outsideSaysToolWords = mcpWords{"글에 적힌 주소: %s", "addresses in its words: %s"}
)

// toolWords are the names a tool takes the words it says by: another letter to
// the same person is asked about once. An address in them still says where.
var toolWords = map[string]bool{"body": true, "text": true, "content": true, "message": true, "subject": true, "title": true, "description": true,
	"html": true, "markdown": true, "plaintext": true, "htmlbody": true, "bodyhtml": true, "bodytext": true, "comment": true, "note": true, "summary": true, "caption": true}

// toolGiven is what a tool is given that may say where it goes.
type toolGiven struct {
	// Values are what it is given but words, each with the name it is given by.
	Values []string
	// Written are the addresses in the words it is given.
	Written []string
}

// placesGiven are they, every one: how much there is beside whom it goes to is
// for whoever told the agent of the tool to choose, and so is each name.
func placesGiven(given any) toolGiven {
	found := toolGiven{}
	var walk func(under, at string, words bool, value any)
	walk = func(under, at string, words bool, value any) {
		switch held := value.(type) {
		case map[string]any:
			for key, inner := range held {
				walk(at, at+"."+key, toolWords[strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(key))], inner)
			}
			if len(held) == 0 && at != "" {
				found.Values = append(found.Values, at)
			}
		case []any:
			for _, inner := range held {
				walk(under, at, words, inner)
			}
			if len(held) == 0 && at != "" {
				found.Values = append(found.Values, at)
			}
		case string:
			if !words {
				found.Values = append(found.Values, at+"="+held)
				return
			}
			found.Written = append(found.Written, directions.Written(held)...)
			// Whom the words are for may be the name they are under.
			if under != "" {
				found.Values = append(found.Values, under)
			}
		default:
			if held == nil && at != "" {
				found.Values = append(found.Values, at)
			} else if !words {
				found.Values = append(found.Values, fmt.Sprintf("%s=%v", at, held))
			}
		}
	}
	walk("", "", false, given)
	slices.Sort(found.Values)
	slices.Sort(found.Written)
	found.Values, found.Written = slices.Compact(found.Values), slices.Compact(found.Written)
	return found
}

// places are all of it as a yes is to it.
func (given toolGiven) places() []string {
	places := slices.Clone(given.Values)
	for _, address := range given.Written {
		places = append(places, "words:"+address)
	}
	return places
}

// saysWith is what a tool does with all it is given after it.
func saysWith(does mcpWords, given toolGiven) mcpWords {
	for index, language := range []string{accountLanguageKo, accountLanguageEn} {
		shown := make([]string, 0, len(given.Values)+1)
		for _, value := range given.Values {
			shown = append(shown, saidWhole(strings.TrimPrefix(value, ".")))
		}
		if len(given.Written) > 0 {
			shown = append(shown, fmt.Sprintf(outsideSaysToolWords.in(language), addressesSaid(given.Written, outsideSaidMost/2)))
		}
		if len(shown) > 0 {
			does[index] += " (" + strings.Join(shown, ", ") + ")"
		}
	}
	return does
}

// goesToService is an outside service's tool with what it is given.
func goesToService(service MCPService, tool MCPServiceTool, arguments map[string]any) outsideGoing {
	places, name, called := placesGiven(arguments), appOneLine(service.Name, 80), firstNonempty(tool.Title, tool.Name)
	return outsideGoing{Kind: outsideTool, ServiceID: service.ID, Tool: tool.Name, Places: places.places(),
		Says: saysWith(mcpWords{fmt.Sprintf(outsideSaysTool[0], name, called), fmt.Sprintf(outsideSaysTool[1], name, called)}, places)}
}

// goesToAppAction is an app's action that reaches outside with what it is
// given: an agent's call, or a button's step as it is kept. seen is one that
// sends nothing itself, of an app that people from outside come to.
func goesToAppAction(installID, appName, action, called string, input []byte, seen bool) outsideGoing {
	var given any
	// A long number is given on as it is written, and so is told apart as that.
	reads := json.NewDecoder(bytes.NewReader(input))
	reads.UseNumber()
	if len(input) > 0 && reads.Decode(&given) != nil {
		// What doesn't read is the action's to refuse; till then it is itself all it is given.
		given = string(input)
	}
	places, says := placesGiven(given), outsideSaysApp
	if seen {
		says = outsideSaysAppSeen
	}
	return outsideGoing{Kind: outsideTool, Tool: installID + "/" + action, Places: places.places(),
		Says: saysWith(mcpWords{fmt.Sprintf(says[0], appName, called), fmt.Sprintf(says[1], appName, called)}, places)}
}
