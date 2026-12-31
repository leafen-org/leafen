package app

import (
	"archive/zip"
	"context"
	"io"
	"maps"
	"time"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// A part of the pages is an archive a workspace's import reads
// (docs/bundle.md), with less in it (pages_bring_in_lines.go), and nothing of
// when, where and by whom it was made: the same pages and roles give the same
// bytes. It has no seal of this server's: that is for what a workspace's own
// people move (archive_seal.go).
//
// The lines are read twice, once for what they name — the roles, the files —
// and again as they are written, from the one moment, so that neither the
// lines nor the files are held.

const (
	pagesPartVersion = 1
	// pagesPartNeeds is the oldest Leafen that brings in all of one.
	pagesPartNeeds = "1.0.2"
	// pagesPartWorkspace stands for the workspace, which isn't said.
	pagesPartWorkspace = "shared"
)

func init() {
	pagesBringIn.Pack = packPages
}

// takenWhole is what is shared, read through once.
type takenWhole struct {
	held   *takenHeld
	people *takenPeople
	lines  *takenLines
	files  *takenFiles
	counts map[string]int
	emojis map[string]struct{}
}

// readThrough reads what goes, and what stays.
func (taken *takenPages) readThrough(role func(userID string) string) (*takenWhole, error) {
	whole := &takenWhole{counts: emptyWorkspaceExportCounts(), emojis: map[string]struct{}{}}
	var err error
	if whole.held, err = taken.gather(taken.eachAhead); err != nil {
		return nil, err
	}
	if whole.people, err = taken.people(whole.held, role); err != nil {
		return nil, err
	}
	if whole.lines, err = taken.lines(whole.held, whole.people); err != nil {
		return nil, err
	}
	if whole.files, err = taken.openFiles(whole.people); err != nil {
		return nil, err
	}
	err = taken.eachWritten(whole, func(item workspaceExportInventoryItem) error {
		whole.counts[item.Kind]++
		if item.Kind == workspaceExportItemPage && mapString(item.Value, "id") == taken.payload.Scope.TargetID {
			taken.title = mapString(item.Value, "title")
		}
		return nil
	})
	if err == nil {
		err = whole.files.lookAtAll()
	}
	if err != nil {
		_ = whole.files.files.Close()
	}
	return whole, err
}

// eachWritten gives each line as it is written, its files named, and after them the
// workspace's emoji a page of it uses.
func (taken *takenPages) eachWritten(whole *takenWhole, give func(workspaceExportInventoryItem) error) error {
	err := whole.lines.each(func(item workspaceExportInventoryItem) error {
		if err := whole.files.name(item); err != nil {
			return err
		}
		if taken.payload.Scope.Kind != workspaceExportScopeWorkspace {
			usedCustomEmojiIDs(item.Value, whole.emojis)
		}
		return give(item)
	})
	if err != nil || len(whole.emojis) == 0 {
		return err
	}
	emojis, err := loadCarriableCustomEmojis(taken.app, taken.workspaceID(), referenceIDs(whole.emojis))
	if err != nil {
		return err
	}
	for _, emoji := range emojis {
		item := workspaceExportInventoryItem{Kind: workspaceExportItemCustomEmoji, Value: map[string]any{
			"id": emoji.ID, "name": emoji.Name, "fileId": emoji.FileID, "createdAt": emoji.CreatedAt, "updatedAt": emoji.UpdatedAt, "carried": true,
		}}
		if err := whole.files.name(item); err != nil {
			return err
		}
		// One whose picture is gone is none.
		if mapString(item.Value, "fileId") == "" {
			continue
		}
		if err := give(item); err != nil {
			return err
		}
	}
	return nil
}

// goes is what is told of what goes.
func (whole *takenWhole) goes() bringin.Contents {
	goes := bringin.Contents{Counts: takenCounts([]string{"pages", "databases", "rows", "templates", "automations", "teamspaces"}, map[string]int{
		"pages": whole.counts[workspaceExportItemPage], "databases": whole.counts[workspaceExportItemDataSource],
		"rows": whole.counts[workspaceExportItemRow], "templates": whole.counts[workspaceExportItemTemplate],
		"automations": whole.counts[workspaceExportItemDatabaseAutomation], "teamspaces": whole.counts[workspaceExportItemTeamspace],
	})}
	whole.files.tell(&goes)
	goes.Counts = append(goes.Counts, takenCounts([]string{"emails"}, map[string]int{"emails": len(whole.lines.emails)})...)
	if len(whole.lines.shut) > 0 {
		goes.Shut = maps.Clone(whole.lines.shut) // Counted on as the lines are read again.
	}
	return goes
}

// packPages writes a page, a database or a workspace as a part.
func packPages(ctx context.Context, packing bringin.Packing) (bringin.Packed, error) {
	packed, went := bringin.Packed{Version: pagesPartVersion, NeedsLeafen: pagesPartNeeds}, &takenGoing{}
	err := readTakenPages(ctx, packing.By, packing.Thing, packing.ShapeOnly, packing.Public, func(taken *takenPages) error {
		whole, err := taken.readThrough(packing.Role)
		if err != nil {
			return err
		}
		defer whole.files.files.Close()
		packed.Title, packed.Holds = taken.title, whole.goes()
		if err := taken.goingOf(whole.held, went); err != nil {
			return err
		}
		return taken.write(whole, packing.Out)
	})
	if err == nil {
		takenReachesKept.went(packing.By, packing.Thing, went)
	}
	return packed, takenRefusal(err)
}

// write writes the part.
func (taken *takenPages) write(whole *takenWhole, out io.Writer) error {
	at := time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	// What is in a file someone put in is looked at as a file (files.look), not
	// for what may not leave in the words around it (bringin.Unwatched).
	watched := &takenOut{words: out, files: bringin.Unwatched(out)}
	archive := zip.NewWriter(watched)
	entry := func(name string) (*workspaceExportStreamWriter, error) {
		made, err := archive.CreateHeader(workspaceExportZipHeader(name, at))
		return newWorkspaceExportStreamWriter(made), err
	}
	entities, err := entry(workspaceExportEntitiesPath)
	if err != nil {
		return err
	}
	counts := emptyWorkspaceExportCounts()
	if err := taken.eachWritten(whole, func(item workspaceExportInventoryItem) error {
		counts[item.Kind]++
		return entities.writeJSONLine(workspaceExportEntityLine{Kind: item.Kind, Value: item.Value})
	}); err != nil {
		return err
	}
	index, err := entry(workspaceExportFilesIndexPath)
	if err != nil {
		return err
	}
	var size int64
	for _, id := range whole.files.order {
		file := whole.files.named[id]
		if err := index.writeJSONLine(workspaceExportFileLine{ID: id, Offset: size, Name: file.Name, ContentType: file.ContentType, Scope: file.Scope,
			Bytes: file.bytes, SHA256: file.sha256}); err != nil {
			return err
		}
		size += file.bytes
	}
	data, err := entry(workspaceExportFilesDataPath)
	if err == nil {
		err = archive.Flush()
	}
	if err != nil {
		return err
	}
	watched.inFiles = true
	for _, id := range whole.files.order {
		if err := whole.files.write(taken.ctx, whole.files.named[id], data); err != nil {
			return err
		}
	}
	if err := archive.Flush(); err != nil {
		return err
	}
	watched.inFiles = false
	kind, roots := "subtree", []string{taken.payload.Scope.TargetID}
	if taken.payload.Scope.Kind == workspaceExportScopeWorkspace {
		kind, roots = workspaceExportScopeWorkspace, []string{}
	}
	about, err := entry(workspaceExportDescriptorPath)
	if err != nil {
		return err
	}
	if err := about.writeJSONLine(workspaceExportArchiveDescriptor{
		Format: workspaceExportArchiveFormat, FormatVersion: workspaceExportArchiveFormatVersion, GeneratedAt: at.Format(time.RFC3339),
		Scope: workspaceExportArchiveScope{Kind: kind, RootIDs: roots}, Source: nativeWorkspaceExportSource{WorkspaceID: pagesPartWorkspace},
		Counts: publicWorkspaceExportCounts(counts),
		Files:  map[string]any{"included": true, "count": len(whole.files.order), "bytes": size, "strippedReferences": 0},
		Streams: map[string]workspaceExportStreamDescriptor{
			"entities": entities.descriptor(workspaceExportEntitiesPath), "fileIndex": index.descriptor(workspaceExportFilesIndexPath),
			"fileData": data.descriptor(workspaceExportFilesDataPath),
		},
	}); err != nil {
		return err
	}
	return archive.Close()
}

// takenOut is where a part is written: its files' bytes apart from its words.
type takenOut struct {
	words, files io.Writer
	inFiles      bool
}

func (out *takenOut) Write(written []byte) (int, error) {
	if out.inFiles {
		return out.files.Write(written)
	}
	return out.words.Write(written)
}

// takenRefusal says a reading that can't go on as whoever shares it reads why.
func takenRefusal(err error) error {
	if stableWorkspaceExportFailureCode(err) == errorCodeWorkspaceExportDocumentTooLarge {
		return &bringin.Refusal{Code: errorCodeWorkspaceExportDocumentTooLarge, Why: meant.PagesSharesTooLarge}
	}
	return err
}
