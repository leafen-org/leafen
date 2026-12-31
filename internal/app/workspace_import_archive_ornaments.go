package app

import (
	"database/sql"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"
)

// A page, a database or a database page holds the rest of an archive up, and
// one that doesn't read stops the whole import. What it wears doesn't: an
// icon, a cover, a style, when it was made, a wiki's pair or who verified it,
// in a form no version reads, goes, and the page or database comes in with its
// title, its place and all that is on it, the import saying which it lost
// (workspace_import_archive_left_out.go). A wiki whose archive named no pair
// had cost its whole workspace.
//
// Only what is listed here goes. Where a page stands, what kind it is, whose
// it is, whether it is locked or in the trash, its title and its text, and a
// database's properties and rules still stop the import: without one of them
// it would come in as something else, or open to someone it wasn't.

// workspaceImportOrnament is one thing a line wears: its name in the import's
// answer and the fields it is made of, which go together.
type workspaceImportOrnament struct {
	name   string
	fields []string
}

var (
	workspaceImportLookOrnaments = []workspaceImportOrnament{
		{workspaceImportLostIcon, []string{"icon", "iconType", "customEmoji"}},
		{workspaceImportLostCover, []string{"cover"}},
		{workspaceImportLostCover, []string{"coverPosition"}},
	}
	workspaceImportPageOrnaments = slices.Concat(workspaceImportLookOrnaments, []workspaceImportOrnament{
		{workspaceImportLostStyle, []string{"font"}},
		{workspaceImportLostStyle, []string{"smallText"}},
		{workspaceImportLostStyle, []string{"fullWidth"}},
		{workspaceImportLostStyle, []string{"backlinksDisplay"}},
		{workspaceImportLostStyle, []string{"pageCommentsDisplay"}},
		{workspaceImportLostStyle, []string{"tableOfContentsDisplay"}},
		{workspaceImportLostStyle, []string{"inlineCommentsDisplay"}},
		{workspaceImportLostReactions, []string{"reactions"}},
		{workspaceImportLostVerification, []string{"verification"}},
		{workspaceImportLostTimes, []string{"createdAt"}},
		{workspaceImportLostTimes, []string{"updatedAt"}},
		{workspaceImportLostTimes, []string{"archivedAt"}},
		{workspaceImportLostTimes, []string{"trashedAt"}},
		{workspaceImportLostPeople, []string{"createdBy"}},
		{workspaceImportLostPeople, []string{"lastEditedBy"}},
		{workspaceImportLostPeople, []string{"keptCreatedBy"}},
		{workspaceImportLostPeople, []string{"keptLastEditedBy"}},
		{workspaceImportLostFormatting, []string{"titleSpans"}},
	})
	workspaceImportOrnaments = map[string][]workspaceImportOrnament{
		workspaceExportItemPage: workspaceImportPageOrnaments,
		// Whether a database page is in the trash is its trashedAt.
		workspaceExportItemRow: slices.DeleteFunc(slices.Clone(workspaceImportPageOrnaments), func(ornament workspaceImportOrnament) bool {
			return slices.Contains(ornament.fields, "trashedAt")
		}),
		workspaceExportItemDataSource: slices.Concat(workspaceImportLookOrnaments, []workspaceImportOrnament{
			// A wiki is one without the pair it names, too.
			{workspaceImportLostWiki, []string{"wiki"}},
			{workspaceImportLostWiki, []string{"wikiOwnerPropertyId", "wikiVerificationPropertyId"}},
			{workspaceImportLostVerification, []string{"verification"}},
			{workspaceImportLostTimes, []string{"createdAt"}},
			{workspaceImportLostTimes, []string{"updatedAt"}},
			{workspaceImportLostFormatting, []string{"titleSpans"}},
			{workspaceImportLostFormatting, []string{"descriptionSpans"}},
			{workspaceImportLostStyle, []string{"descriptionHidden"}},
			{workspaceImportLostStyle, []string{"starterIdentity"}},
		}),
	}
)

// workspaceImportArchiveUnadorned is a line without those of its ornaments that don't
// read, and what they are; "" where it doesn't read without any of them, what
// is wrong being none of theirs.
func workspaceImportArchiveUnadorned(
	db *sql.DB, pass workspaceImportArchiveTransformPass, row workspaceImportArchiveTransformRow,
) (string, []string, error) {
	line := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(row.encoded), &line) != nil {
		return "", nil, nil
	}
	reads := func(fields map[string]json.RawMessage) (string, error) {
		encoded, err := json.Marshal(fields)
		if err != nil {
			return "", nil
		}
		alone := row
		alone.encoded = string(encoded)
		if _, _, err := workspaceImportArchiveTransformItems(db, pass, alone); err == nil {
			return alone.encoded, nil
		} else if workspaceImportRefusal(err) == nil {
			return "", err
		}
		return "", nil
	}
	ornaments, bare := workspaceImportOrnaments[pass.kind], maps.Clone(line)
	for _, ornament := range ornaments {
		for _, field := range ornament.fields {
			delete(bare, field)
		}
	}
	kept, err := reads(bare)
	if err != nil || kept == "" {
		return "", nil, err
	}
	lost := []string{}
	for _, ornament := range ornaments {
		worn := maps.Clone(bare)
		for _, field := range ornament.fields {
			if value, given := line[field]; given {
				worn[field] = value
			}
		}
		if len(worn) == len(bare) {
			continue
		}
		shape, err := reads(worn)
		if err != nil {
			return "", nil, err
		}
		if shape != "" {
			bare, kept = worn, shape
			continue
		}
		if !slices.Contains(lost, ornament.name) {
			lost = append(lost, ornament.name)
		}
		// One archived at a time that doesn't read is archived all the same, now.
		var archived string
		if ornament.fields[0] == "archivedAt" && (json.Unmarshal(line["archivedAt"], &archived) != nil || strings.TrimSpace(archived) != "") {
			now, _ := json.Marshal(time.Now().UTC().Format(time.RFC3339Nano))
			bare["archivedAt"] = now
			if kept, err = reads(bare); err != nil {
				return "", nil, err
			}
		}
	}
	return kept, lost, nil
}
