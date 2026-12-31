package app

import (
	"net/url"
	"path"
	"regexp"
	"strings"

	"leafen.org/leafen/internal/outbound"
)

// What someone pastes where a link is brought in from: in most, the link of
// another Leafen, by itself or in the sentence it was sent with. It is read
// here once for every place it may be pasted at, and before anything is asked
// of anyone: this server's own link isn't gone to over the network, and what
// is no Leafen's is said to be what it is.

type bringInLinkKind string

const (
	// bringInLinkTake is a Leafen's link, and bringInLinkHere one of this server's own.
	bringInLinkTake bringInLinkKind = "take"
	bringInLinkHere bringInLinkKind = "here"
	// bringInLinkPage is a page of this server's.
	bringInLinkPage bringInLinkKind = "page"
	// bringInLinkPublished is a page published by another Leafen, which is asked for its link.
	bringInLinkPublished bringInLinkKind = "published"
	// bringInLinkApp is an app's repository or release on GitHub, which the apps' own install takes.
	bringInLinkApp bringInLinkKind = "app"
	// bringInLinkFile is any other address of https, taken for a file's.
	bringInLinkFile bringInLinkKind = "file"
	// bringInLinkTool is another tool's page, which is moved another way.
	bringInLinkTool bringInLinkKind = "tool"
	// bringInLinkPlain is an address of http that is no Leafen's link, which no file is taken from.
	bringInLinkPlain bringInLinkKind = "plain"
	// bringInLinkNone is nothing that can be brought in from.
	bringInLinkNone bringInLinkKind = "none"
)

// bringInLink is what was pasted: the Leafen it leads to and its token, the
// address as it is gone to or opened, and the tool it is of.
type bringInLink struct {
	Kind    bringInLinkKind
	Origin  string
	Token   string
	Address string
	Tool    string
}

// leads says it is a link or a page of a Leafen, which is asked what it gives, and no file of its own.
func (link bringInLink) leads() bool {
	return link.Kind == bringInLinkTake || link.Kind == bringInLinkHere || link.Kind == bringInLinkPublished
}

var (
	bringInTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	// bringInAddressPattern finds an address in a sentence: one with its scheme, or a host with a link's path.
	bringInAddressPattern = regexp.MustCompile(`(?i)https?://[^\s<>"'` + "`" + `]+|(?:[\p{L}\p{N}][\p{L}\p{N}.\-]*|\[[0-9a-f:.]+\])(?::\d{1,5})?/take/[A-Za-z0-9_-]{43}`)

	// bringInTools are the hosts of the tools people have what they want to bring in at, each with its subdomains.
	bringInTools = map[string]string{
		"notion.so": "notion", "notion.site": "notion", "notion.com": "notion", "slack.com": "slack",
		"docs.google.com": "google", "drive.google.com": "google", "sheets.google.com": "google", "forms.gle": "google",
	}
)

// bringInFileExtension is how a file made for a link is named.
const bringInFileExtension = ".leafenshare"

// bringInPasteMost is how much of what was pasted is read.
const bringInPasteMost = 20_000

// readBringInLink reads what was pasted. own says whether an origin is this
// server's, one it was reached at before too.
func readBringInLink(pasted string, own func(origin string) bool) bringInLink {
	if len(pasted) > bringInPasteMost {
		pasted = pasted[:bringInPasteMost]
	}
	found, best := bringInLink{Kind: bringInLinkNone}, 0
	// Of several addresses in a sentence, a Leafen's link is the one meant.
	for _, given := range bringInAddressPattern.FindAllString(strings.TrimSpace(pasted), 50) {
		read := readBringInAddress(given, own)
		if rank := bringInLinkRank[read.Kind]; rank > best {
			found, best = read, rank
		}
	}
	return found
}

var bringInLinkRank = map[bringInLinkKind]int{
	bringInLinkTake: 6, bringInLinkHere: 6, bringInLinkPublished: 5, bringInLinkApp: 4, bringInLinkFile: 3, bringInLinkPage: 3, bringInLinkTool: 2, bringInLinkPlain: 1,
}

func readBringInAddress(given string, own func(origin string) bool) bringInLink {
	// The mark that ends the sentence, or closes what the address stands in, isn't of it.
	given = strings.TrimRight(given, ".,;:!?)]}>’”」』")
	if !strings.Contains(given, "://") {
		given = "https://" + given
	}
	address, err := url.Parse(given)
	if err != nil {
		return bringInLink{Kind: bringInLinkNone}
	}
	origin, err := outbound.LeafenOrigin(address)
	if err != nil {
		return bringInLink{Kind: bringInLinkNone}
	}
	here := own(origin)
	if token, found := strings.CutPrefix(path.Clean(address.Path), "/take/"); found && bringInTokenPattern.MatchString(token) {
		kind := bringInLinkTake
		if here {
			kind = bringInLinkHere
		}
		return bringInLink{Kind: kind, Origin: origin, Token: token, Address: origin + "/take/" + token}
	}
	// What follows "#" is the page's own, and what may be a secret of someone's there is nothing to go on.
	address.Fragment, address.RawFragment = "", ""
	read := bringInLink{Origin: origin, Address: address.String()}
	host := strings.ToLower(address.Hostname())
	switch {
	case here:
		read.Kind = bringInLinkPage
	case host == "github.com" || host == "www.github.com":
		read.Kind = bringInLinkApp
		if strings.EqualFold(path.Ext(address.Path), bringInFileExtension) {
			read.Kind = bringInLinkFile
		}
	case bringInToolOf(host) != "":
		read.Kind, read.Tool = bringInLinkTool, bringInToolOf(host)
	case strings.HasPrefix(address.Path, "/site/") || strings.HasPrefix(address.Path, "/pages/share/") || strings.HasPrefix(address.Path, "/share/"):
		read.Kind = bringInLinkPublished
	case strings.EqualFold(address.Scheme, "https"):
		read.Kind = bringInLinkFile
	default:
		read.Kind = bringInLinkPlain
	}
	return read
}

// bringInToolOf is the tool a host is of, "" for none.
func bringInToolOf(host string) string {
	for ; host != ""; _, host, _ = strings.Cut(host, ".") {
		if tool := bringInTools[host]; tool != "" {
			return tool
		}
	}
	return ""
}
