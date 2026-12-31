package app

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// pageDuplicationRequestHash is what a page duplication asks, by which a
// request sent again is known as the same.
func pageDuplicationRequestHash(sourcePageID string, input pageDuplicationInput) string {
	parts := []string{pageDuplicationJobKind, sourcePageID, input.DestinationParentID, input.Title}
	if input.WithoutContent {
		parts = append(parts, "without-content")
	}
	if input.DestinationWorkspaceID != "" {
		parts = append(parts, "workspace", input.DestinationWorkspaceID)
	}
	if input.DestinationTeamspaceID != "" {
		parts = append(parts, "teamspace", input.DestinationTeamspaceID)
	}
	if input.ToPrivatePages {
		parts = append(parts, "private")
	}
	if input.Carried {
		parts = append(parts, "carried")
	}
	if input.DestinationDataSourceID != "" {
		parts = append(parts, "database", input.DestinationDataSourceID, input.DestinationPosition)
	}
	parts = append(parts, input.BesideCopyJobIDs...)
	digest := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(digest[:])
}
