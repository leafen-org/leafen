package app

import (
	"math"
	"strings"
)

// A page metadata change's look as it is checked before it is saved: its
// icon, cover and place among the pages beside it.

// trimPagePresentationInput tidies a change's icon and cover. A page made
// without an icon keeps an empty kind for it, and reads back so, as a page
// whose icon was taken off reads back "none": an empty icon of an empty kind
// sent back — an undo of the first icon given, a reader writing back what
// it read — is no icon, as "none" is, and is kept as "none".
func trimPagePresentationInput(input *pageMetadataInput) {
	for _, value := range []**string{&input.Icon, &input.IconType, &input.Cover} {
		if *value == nil {
			continue
		}
		normalized := strings.TrimSpace(**value)
		*value = &normalized
	}
	if input.Icon != nil && input.IconType != nil && *input.Icon == "" && *input.IconType == "" {
		none := "none"
		input.IconType = &none
	}
}

func validPagePresentationInput(input pageMetadataInput) bool {
	if (input.Icon == nil) != (input.IconType == nil) {
		return false
	}
	if input.Icon != nil {
		if len([]rune(*input.Icon)) > maxPageIconRunes || len([]rune(*input.IconType)) > maxPageIconType {
			return false
		}
		switch *input.IconType {
		case "none":
			if *input.Icon != "" {
				return false
			}
		case "emoji", "image", "custom_emoji":
			if *input.Icon == "" {
				return false
			}
		case nativeIconType:
			if !validNativeIconValue(*input.Icon) {
				return false
			}
		default:
			return false
		}
	}
	if input.Cover != nil && len([]rune(*input.Cover)) > maxPageCoverRunes {
		return false
	}
	return input.CoverPosition == nil || (*input.CoverPosition >= 0 && *input.CoverPosition <= 100)
}

func validPagePositionInput(position *float64) bool {
	return position == nil || (!math.IsNaN(*position) && !math.IsInf(*position, 0))
}
