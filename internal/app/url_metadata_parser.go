package app

import (
	"bytes"
	"fmt"
	"html"
	"io"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	nethtml "golang.org/x/net/html"
)

// parseURLMetadata is the card of a whole page given at once.
func parseURLMetadata(input io.Reader, finalURL string) (urlMetadata, error) {
	bounded, err := io.ReadAll(io.LimitReader(input, urlMetadataMaxDecodedBodyBytes+1))
	if err != nil {
		return urlMetadata{}, fmt.Errorf("%w: %v", errURLMetadataParserLimit, err)
	}
	if len(bounded) > urlMetadataMaxDecodedBodyBytes {
		return urlMetadata{}, errURLMetadataParserLimit
	}
	metadata, _, err := parseURLMetadataPage(&urlMetadataPage{
		source: bytes.NewReader(bounded), goesOn: func() bool { return true },
	}, finalURL)
	return metadata, err
}

// parseURLMetadataPage also gives the page's oEmbed address, where a video
// site says how big its player is. The page is read as it is parsed, no further
// than its card needs (urlMetadataPage).
func parseURLMetadataPage(page *urlMetadataPage, finalURL string) (urlMetadata, string, error) {
	tokenizer := nethtml.NewTokenizer(page)
	tokenizer.SetMaxBuf(urlMetadataFirstPartBytes)
	page.goingOn = func() { tokenizer.SetMaxBuf(urlMetadataMaxDecodedBodyBytes) }
	values := map[string]string{}
	icons := []urlMetadataIconLink{}
	oEmbed := ""
	// The page's own title, its first <title>: an icon's <title> in the
	// page's body (an inline SVG's) is no part of it.
	insideTitle, titleDone := 0, false
	var title strings.Builder
	for {
		tokenType := tokenizer.Next()
		switch tokenType {
		case nethtml.ErrorToken:
			if page.failed != nil {
				return urlMetadata{}, "", fmt.Errorf("%w: %v", errURLMetadataFetchFailed, page.failed)
			}
			if tokenErr := tokenizer.Err(); tokenErr != nil && tokenErr != io.EOF {
				return urlMetadata{}, "", fmt.Errorf("%w: %v", errURLMetadataParserLimit, tokenErr)
			}
			// A page without a description tag is described by its first
			// paragraph (example.com's, say).
			paragraph := ""
			if urlMetadataDescriptionTag(values) == "" {
				paragraph = urlMetadataParagraph(page.first.String())
			}
			return buildURLMetadata(values, icons, title.String(), paragraph, finalURL), oEmbed, nil
		case nethtml.StartTagToken, nethtml.SelfClosingTagToken:
			token := tokenizer.Token()
			switch token.Data {
			case "title":
				if tokenType == nethtml.StartTagToken {
					insideTitle++
				}
			case "body":
				if urlMetadataHeadSays(values, icons) {
					return buildURLMetadata(values, icons, title.String(), "", finalURL), oEmbed, nil
				}
			case "meta":
				captureURLMetadataMeta(values, token)
				if firstNonempty(values["og:title"], values["twitter:title"]) != "" {
					page.named()
				}
			case "link":
				if candidate, rank := urlMetadataIconCandidate(token); candidate != "" {
					icons = placeURLMetadataIcon(icons, candidate, rank)
				}
				if oEmbed == "" {
					oEmbed = urlMetadataOEmbedLink(token, finalURL)
				}
			}
		case nethtml.EndTagToken:
			name := tokenizer.Token().Data
			if name == "title" && insideTitle > 0 {
				insideTitle--
				titleDone = titleDone || strings.TrimSpace(title.String()) != ""
				if titleDone {
					page.named()
				}
			}
			if name == "head" && urlMetadataHeadSays(values, icons) {
				return buildURLMetadata(values, icons, title.String(), "", finalURL), oEmbed, nil
			}
		case nethtml.TextToken:
			text := tokenizer.Token().Data
			if insideTitle > 0 && !titleDone {
				title.WriteString(text)
			}
		}
	}
}

// urlMetadataDescriptionTag is the description a page's tags give it, none when they give none.
func urlMetadataDescriptionTag(values map[string]string) string {
	return firstNonempty(values["og:description"], values["twitter:description"], values["description"])
}

func captureURLMetadataMeta(values map[string]string, token nethtml.Token) {
	attributes := urlMetadataAttributes(token)
	name := strings.ToLower(firstNonempty(attributes["property"], attributes["name"], attributes["itemprop"]))
	if attributes["content"] == "" || values[name] != "" {
		return
	}
	switch name {
	case "og:title", "twitter:title", "og:site_name", "application-name",
		"og:description", "twitter:description", "description",
		"og:image", "og:image:secure_url", "og:image:url", "twitter:image", "twitter:image:src":
		values[name] = attributes["content"]
	}
}

// urlMetadataIconCandidate is a link's icon and how much the card wants it:
// a site's large icons first, its touch icon (0) and then its "fluid-icon"
// (1), and only then its tab icon (2): github.com's fluidicon.png, which
// shows on a dark page, over the dark favicon.png its tab uses; Wikipedia's
// apple-touch icon.
func urlMetadataIconCandidate(token nethtml.Token) (string, int) {
	attributes := urlMetadataAttributes(token)
	rank := -1
	for _, relation := range strings.Fields(strings.ToLower(attributes["rel"])) {
		switch relation {
		case "apple-touch-icon", "apple-touch-icon-precomposed":
			rank = 0
		case "fluid-icon":
			if rank < 0 || rank > 1 {
				rank = 1
			}
		case "icon", "shortcut":
			if rank < 0 {
				rank = 2
			}
		}
	}
	if rank < 0 {
		return "", rank
	}
	return attributes["href"], rank
}

// placeURLMetadataIcon keeps the icons best first, in page order within a rank.
func placeURLMetadataIcon(icons []urlMetadataIconLink, href string, rank int) []urlMetadataIconLink {
	at := len(icons)
	for at > 0 && icons[at-1].rank > rank {
		at--
	}
	icons = append(icons, urlMetadataIconLink{})
	copy(icons[at+1:], icons[at:])
	icons[at] = urlMetadataIconLink{href: href, rank: rank}
	return icons
}

type urlMetadataIconLink struct {
	href string
	rank int
}

// urlMetadataOEmbedLink is a page's JSON oEmbed address (oembed.com's
// discovery link), made whole against the page's own.
func urlMetadataOEmbedLink(token nethtml.Token, finalURL string) string {
	attributes := urlMetadataAttributes(token)
	if !strings.EqualFold(strings.TrimSpace(attributes["type"]), "application/json+oembed") {
		return ""
	}
	for _, relation := range strings.Fields(strings.ToLower(attributes["rel"])) {
		if relation == "alternate" {
			return resolveURLMetadataIcon(attributes["href"], finalURL)
		}
	}
	return ""
}

func urlMetadataAttributes(token nethtml.Token) map[string]string {
	result := map[string]string{}
	for _, attribute := range token.Attr {
		if _, exists := result[attribute.Key]; !exists {
			result[strings.ToLower(attribute.Key)] = attribute.Val
		}
	}
	return result
}

func buildURLMetadata(values map[string]string, icons []urlMetadataIconLink, title, paragraph, finalURL string) urlMetadata {
	metadata := urlMetadata{
		URL:      finalURL,
		Title:    truncateURLMetadataText(firstNonempty(values["og:title"], values["twitter:title"], title), urlMetadataMaxTitleRunes),
		SiteName: truncateURLMetadataText(firstNonempty(values["og:site_name"], values["application-name"]), urlMetadataMaxSiteNameRunes),
		Description: truncateURLMetadataText(
			firstNonempty(urlMetadataDescriptionTag(values), paragraph),
			urlMetadataMaxDescriptionRunes,
		),
	}
	// A page that names its site keeps its title whole, and one that doesn't
	// has the site's name it ends with moved out to be the site's name:
	// github.com's "GitHub · … · GitHub" under the site "GitHub" stays whole; a
	// Wikipedia article's "Eiffel Tower - Wikipedia", with no site name, is
	// "Eiffel Tower" of the site "Wikipedia".
	if metadata.SiteName == "" {
		metadata.Title, metadata.SiteName = urlMetadataTitleWithoutSite(metadata.Title, finalURL)
	}
	if metadata.Title == "" {
		metadata.Title = urlMetadataHostnameTitle(finalURL)
	}
	// The page's own picture, which the card shows beside the words.
	if image := firstNonempty(values["og:image:secure_url"], values["og:image"], values["og:image:url"],
		values["twitter:image"], values["twitter:image:src"]); image != "" {
		metadata.ImageURL = resolveURLMetadataIcon(image, finalURL)
	}
	for _, candidate := range append(icons, urlMetadataIconLink{href: "/favicon.ico", rank: 3}) {
		if normalized := resolveURLMetadataIcon(candidate.href, finalURL); normalized != "" {
			metadata.IconURL = normalized
			break
		}
	}
	return metadata
}

func truncateURLMetadataText(value string, limit int) string {
	cleaned := strings.Join(strings.Fields(html.UnescapeString(value)), " ")
	if utf8.RuneCountInString(cleaned) <= limit {
		return cleaned
	}
	return string([]rune(cleaned)[:limit])
}

func resolveURLMetadataIcon(candidate, baseURL string) string {
	base, err := url.Parse(baseURL)
	if err != nil {
		return ""
	}
	reference, err := url.Parse(strings.TrimSpace(candidate))
	if err != nil {
		return ""
	}
	normalized, err := normalizeOutboundPublicURL(
		base.ResolveReference(reference).String(), urlMetadataMaxURLChars, true,
	)
	if err != nil {
		return ""
	}
	return normalized
}

// urlMetadataTitleWithoutSite takes the site's name off the end of a page's
// title (a Wikipedia article titled "Eiffel Tower - Wikipedia" shows as
// "Eiffel Tower"): the words after the last " - ", " | ", " – ",
// " — " or " · " go when they name the site as its address does (wikipedia
// for en.wikipedia.org), and are given back as the site's name.
func urlMetadataTitleWithoutSite(title, pageURL string) (string, string) {
	name := ""
	if parsed, err := url.Parse(pageURL); err == nil {
		labels := strings.Split(strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www."), ".")
		if len(labels) >= 2 {
			name = urlMetadataNameKey(labels[len(labels)-2])
		}
	}
	if name == "" {
		return title, ""
	}
	cut, site := -1, ""
	for _, separator := range []string{" - ", " | ", " – ", " — ", " · "} {
		if index := strings.LastIndex(title, separator); index > cut {
			if tail := title[index+len(separator):]; urlMetadataNameKey(tail) == name {
				cut, site = index, strings.TrimSpace(tail)
			}
		}
	}
	if cut <= 0 {
		return title, ""
	}
	return strings.TrimSpace(title[:cut]), site
}

// urlMetadataNameKey is a name as letters and digits only, in lower case.
func urlMetadataNameKey(value string) string {
	var builder strings.Builder
	for _, r := range strings.ToLower(value) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

func urlMetadataHostnameTitle(value string) string {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Hostname() == "" {
		return "Link"
	}
	return strings.TrimPrefix(parsed.Hostname(), "www.")
}

func firstNonempty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
