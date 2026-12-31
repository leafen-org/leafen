package app

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// What an app writes in a page — one installed on the server, as a person who
// let it, or a page plugin — has nothing read from an address outside that the
// administrator didn't let the app reach. A picture, a video, a PDF, an embed,
// a bookmark, an icon or a cover at such an address is read as someone opens
// the page, by the server or by their browser, and what the app wrote into the
// address leaves with it; an HTML file it uploaded runs there, and reaches any address; and a
// button may send outside as someone presses it. So each is held to what every
// way out of the app is (appOutside.no), as an installed app's pictures in the
// messenger are. A link stays a link. What was in the page already goes
// nowhere it doesn't: an app may write back what it read there. A person's own
// change and their agent's are held to none of this.

// appOutsideNeed is something an app's writing would have read, run or sent
// outside: an address, or what may go to any (sends, an HTML file).
type appOutsideNeed struct {
	address string
	// file is an uploaded file drawn in a frame of the page, which runs what it holds where it is HTML.
	file string
	// sends is a button's step that sends outside, as it is written.
	sends string
}

// wordKeys are the parts of what a page holds that are words, or where a link
// leads: read by no one but whoever presses them.
var wordKeys = map[string]bool{
	"text": true, "link": true, "href": true, "label": true, "title": true, "name": true, "description": true, "equation": true,
	"commentId": true, "code": true, "language": true, "placeholder": true, "message": true, "subject": true,
}

// wordValueTypes are the kinds of a database's values that are words or links.
var wordValueTypes = map[string]bool{"title": true, "rich_text": true, "url": true, "email": true, "phone": true, "phone_number": true}

// linkSteps are a button's steps that open an address for whoever presses it.
var linkSteps = map[string]bool{"open_url": true, "open_link": true}

var outsideScheme = regexp.MustCompile(`(?i)https?:/*[^/\s]`)

// asBrowserReads is an address as a browser reads it: without the blanks and
// line breaks it passes over, a slash that leans the other way as any.
func asBrowserReads(address string) string {
	return strings.Map(func(one rune) rune {
		switch {
		case one == '\\':
			return '/'
		case unicode.IsSpace(one) || unicode.IsControl(one) || one == '\uFEFF':
			return -1
		}
		return one
	}, address)
}

// outsideAddress is a text read as an address of another site, "" for one
// that names none.
func outsideAddress(text string) string {
	read := asBrowserReads(text)
	switch {
	case strings.HasPrefix(read, "//"):
		return "https:" + read
	case outsideScheme.MatchString(read):
		// A picture within other words — a style's url(…) — by its own address.
		at := outsideScheme.FindStringIndex(read)[0]
		return strings.TrimRight(read[at:], `)'"`)
	}
	return ""
}

// shownAddress is what an address field of something shown — a picture's, an
// embed's, a bookmark's — has read as it is shown, "" for none: an address of
// another site, or one that names no site plainly (another scheme's, one with a
// sign in it no one sees), which is no app's to write, as what a browser or a
// later Leafen makes of it isn't known here. A picture written out as data
// reads nothing.
func shownAddress(kind, address string) string {
	if outside := outsideAddress(address); outside != "" {
		return outside
	}
	named := strings.TrimSpace(address)
	if kind == graphBlockTypeImage && strings.HasPrefix(strings.ToLower(named), "data:image/") {
		return ""
	}
	return named
}

// coverAddress is what a cover has read as it is shown, "" for none: a cover of
// colors is a style, whose escapes may write an address.
func coverAddress(cover string) string {
	if outside := outsideAddress(cover); outside != "" {
		return outside
	}
	read := strings.ToLower(cover)
	if strings.Contains(read, "gradient(") && slices.ContainsFunc([]string{`\`, "url", "image", "src"}, func(name string) bool { return strings.Contains(read, name) }) {
		return cover
	}
	return ""
}

// plainAddress is one a link may lead to.
func plainAddress(address string) bool {
	return strings.HasPrefix(address, "https://") || strings.HasPrefix(address, "http://")
}

// shownBlockTypes are the blocks that show what is at their address.
var shownBlockTypes = map[string]bool{
	graphBlockTypeImage: true, graphBlockTypeVideo: true, graphBlockTypeAudio: true, graphBlockTypePDF: true, graphBlockTypeFile: true,
	graphBlockTypeEmbed: true, graphBlockTypeBookmark: true, graphBlockTypeLinkPreview: true,
}

// needsOutside adds what a written part of a page would have go outside, by
// its JSON: whatever names an address and isn't words or a link, so a part a
// later Leafen adds counts until it is named here.
func needsOutside(needs *[]appOutsideNeed, key string, value any) {
	add := func(need appOutsideNeed) {
		if (need.address != "" || need.file != "" || need.sends != "") && !slices.Contains(*needs, need) {
			*needs = append(*needs, need)
		}
	}
	switch value := value.(type) {
	case string:
		switch {
		case wordKeys[key]:
		case key == "iconUrl" || key == "imageUrl":
			add(appOutsideNeed{address: shownAddress(graphBlockTypeImage, value)})
		case key == "cover":
			add(appOutsideNeed{address: coverAddress(value)})
		default:
			add(appOutsideNeed{address: outsideAddress(value)})
		}
	case []any:
		for _, each := range value {
			needsOutside(needs, key, each)
		}
	case map[string]any:
		kind, _ := value["type"].(string)
		if _, sends := automationStepsSentOutside[kind]; sends {
			step, _ := json.Marshal(value)
			address, _ := value["url"].(string)
			add(appOutsideNeed{sends: string(step), address: outsideAddress(address)})
			return
		}
		if content, _ := value["content"].(map[string]any); shownBlockTypes[kind] && content != nil {
			if kind == graphBlockTypeEmbed && content["service"] == graphAppEmbedService {
				// Another app's block, whose screen is held to that app's own reach.
				return
			}
			if file, _ := content["fileId"].(string); kind == graphBlockTypeEmbed {
				add(appOutsideNeed{file: file})
			}
			if address, _ := content["url"].(string); address != "" {
				add(appOutsideNeed{address: shownAddress(kind, address)})
			}
		}
		if icon, _ := value["icon"].(string); value["iconType"] == graphDataSourceIconImage {
			if _, uploaded := productFilePresentationID(icon); !uploaded {
				add(appOutsideNeed{address: shownAddress(graphBlockTypeImage, icon)})
			}
		}
		for part, each := range value {
			if part == "value" && wordValueTypes[kind] {
				if _, plain := each.(string); plain {
					continue
				}
			}
			if part == "url" && linkSteps[kind] {
				continue
			}
			needsOutside(needs, part, each)
		}
	}
}

// needsOf is needsOutside of anything written, as its JSON reads.
func needsOf(written ...any) ([]appOutsideNeed, error) {
	needs := []appOutsideNeed{}
	for _, each := range written {
		raw, isRaw := each.([]byte)
		if !isRaw {
			var err error
			if raw, err = json.Marshal(each); err != nil {
				return nil, err
			}
		}
		read := any(nil)
		if len(raw) == 0 || json.Unmarshal(raw, &read) != nil {
			continue
		}
		needsOutside(&needs, "", read)
	}
	return needs, nil
}
