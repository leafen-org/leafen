package app

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// A page metadata change's input as the transaction reads it
// (page_metadata.go): its identifiers tidied, its fields checked, and the
// hash its receipt keeps of the request.

// normalizePageMetadataInput tidies a metadata change's identifiers; its
// title is kept as written, spaces around it too, typed in the app or
// written through the API ("앱제목 끝 " and " 바꾼 끝 " read back so): a
// change that only carries the title
// the page has — a move, a trash, an icon — leaves it as it is.
func normalizePageMetadataInput(input pageMetadataInput) pageMetadataInput {
	input.ParentID = strings.TrimSpace(input.ParentID)
	if input.TeamspaceID != nil {
		teamspaceID := strings.TrimSpace(*input.TeamspaceID)
		input.TeamspaceID = &teamspaceID
	}
	input.MutationID = strings.TrimSpace(input.MutationID)
	trimPagePresentationInput(&input)
	return input
}

func validPageMetadataMutationInput(pageID string, input pageMetadataInput) bool {
	return pageID != "" && len([]rune(input.Title)) <= maxGraphTitleRunes &&
		len(input.ParentID) <= maxWorkspacePermissionIdentifierLength && input.ParentID != pageID &&
		(input.TeamspaceID == nil || len(*input.TeamspaceID) <= maxWorkspacePermissionIdentifierLength) &&
		input.MutationID != "" && len([]rune(input.MutationID)) <= 255 && input.BaseCursor >= 0 &&
		validPageTitleSpansInput(input) && validPagePresentationInput(input) && validPageStyleMetadataInput(input) &&
		validPageCustomizationMetadataInput(input) && validPagePositionInput(input.Position) && pageMetadataMadeProblem(input.MadeMsAgo) == ""
}

func pageMetadataRequestHash(pageID string, input pageMetadataInput) string {
	return pageMetadataSentRequestHash(pageID, input, pageMetadataSentFields{
		Title: &input.Title, ParentID: &input.ParentID, InTrash: &input.InTrash,
	})
}

// pageMetadataSentRequestHash is a change's request hash, which names the
// always-written fields its request left out; one that sent them all hashes
// as it always did.
func pageMetadataSentRequestHash(pageID string, input pageMetadataInput, sent pageMetadataSentFields) string {
	payload := "metadata\x00" + pageID + "\x00" + strconv.Itoa(input.BaseCursor) + "\x00" + input.Title +
		"\x00" + input.ParentID + "\x00" + strconv.FormatBool(input.InTrash)
	if input.TitleEdited {
		payload += "\x00title-edited-v1"
	}
	payload += pageTitleSpansRequestHashInput(input)
	if input.Icon != nil || input.IconType != nil || input.Cover != nil || input.CoverPosition != nil {
		payload += "\x00presentation-v1\x00" + pageMetadataOptionalStringHash(input.Icon) +
			pageMetadataOptionalStringHash(input.IconType) + pageMetadataOptionalStringHash(input.Cover) +
			pageMetadataOptionalIntHash(input.CoverPosition)
	}
	if input.Position != nil {
		payload += "\x00position-v1\x00" + pageMetadataOptionalFloatHash(input.Position)
	}
	if input.TeamspaceID != nil {
		payload += "\x00place-v1\x00" + pageMetadataOptionalStringHash(input.TeamspaceID)
	}
	if input.IsLocked != nil {
		payload += "\x00lock-v1\x00" + pageMetadataOptionalBoolHash(input.IsLocked)
	}
	if input.IsArchived != nil {
		payload += "\x00archive-v1\x00" + pageMetadataOptionalBoolHash(input.IsArchived)
	}
	if input.Font != nil || input.SmallText != nil || input.FullWidth != nil {
		payload += "\x00style-v1\x00" + pageMetadataOptionalStringHash(input.Font) +
			pageMetadataOptionalBoolHash(input.SmallText) + pageMetadataOptionalBoolHash(input.FullWidth)
	}
	if input.BacklinksDisplay != nil || input.PageCommentsDisplay != nil {
		payload += "\x00customization-v1\x00" + pageMetadataOptionalStringHash(input.BacklinksDisplay) +
			pageMetadataOptionalStringHash(input.PageCommentsDisplay)
	}
	payload += pageCustomizationRequestHashInput(input) + sent.leftOut()
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}
