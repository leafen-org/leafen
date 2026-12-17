package app

// A bulleted list item may carry its list's marker and a quote its size, as
// the block menu's "목록 형식" and "인용 크기" set them. A bullet that was
// a numbered item before keeps that list's
// format dormant, as a numbered item keeps its own.

var bulletedListFormats = map[string]bool{
	"disc": true, "circle": true, "square": true,
	numberedListFormatNumbers: true, numberedListFormatLetters: true, numberedListFormatRoman: true,
}

func validateBlockMarkerContent(blockType string, content map[string]any) error {
	switch blockType {
	case graphBlockTypeBulletedListItem:
		if raw, present := content["listFormat"]; present {
			if format, ok := raw.(string); !ok || !bulletedListFormats[format] {
				return graphContentRefused("Check the bulleted list format.", "content.listFormat is disc, circle, square, numbers, letters or roman, or left out")
			}
		}
	case graphBlockTypeQuote:
		if raw, present := content["quoteSize"]; present && raw != "large" {
			return graphContentRefused("Check the quote size.", "content.quoteSize is large, or left out")
		}
	}
	return nil
}
