package app

import (
	"archive/zip"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// What someone shared, read through before any of it is brought in: how many
// pages and databases it has, and what those are by name where that is asked
// (pages_bring_in_inside.go), which of its files could run on a computer, and
// how much of it comes in shut. It is counted of its lines and its files' bytes
// — what it says of itself is not read —, and by the very door they come in by
// (pages_bring_in_gate.go), so that what the window shows is what comes.

const (
	broughtCountPages       = "pages"
	broughtCountDatabases   = "databases"
	broughtCountRows        = "rows"
	broughtCountTemplates   = "templates"
	broughtCountAutomations = "automations"
	broughtCountFiles       = "files"
)

// broughtCounted are the lines counted one by one, by what they are called.
var broughtCounted = map[string]string{
	workspaceExportItemPage: broughtCountPages, workspaceExportItemDataSource: broughtCountDatabases, workspaceExportItemRow: broughtCountRows,
	workspaceExportItemTemplate: broughtCountTemplates, workspaceExportItemDatabaseAutomation: broughtCountAutomations,
}

// countShut counts what of a line comes in shut as a person sees it: a button
// that sends something by one or by five steps is one button, and so is an
// automation, whatever it does.
func countShut(shut map[bringin.HeldWhat]int, kind string, held []bringin.HeldWhat) {
	sends := false
	for _, what := range held {
		if kind == workspaceExportItemDatabaseAutomation {
			shut[bringin.HeldAutomation]++
			return
		}
		if what != bringin.HeldSends || !sends {
			shut[what]++
		}
		sends = sends || what == bringin.HeldSends
	}
}

// The most of pages, and of blocks, rows and all else a part is made of, that
// come in at once: a file of a hundred megabytes can hold a million lines, and
// bringing them in would keep the server at it for days.
const (
	broughtPagesMost = 50_000
	broughtLinesMost = 500_000
)

// refuseBroughtPages is a no with its reason, as whoever asked reads it.
func refuseBroughtPages(code string, why meant.Line) error {
	return &bringin.Refusal{Code: code, Why: why}
}

// broughtPagesRefusal is a failure to read what was shared as a no of the
// file's own, or the failure, which is tried again.
func broughtPagesRefusal(err error) error {
	switch refusal := workspaceImportRefusal(err); {
	case refusal == nil:
		return err
	case refusal.code == errorCodeWorkspaceImportArchiveNewer:
		return refuseBroughtPages(refusal.code, meant.PagesBringNewer)
	default:
		return refuseBroughtPages(refusal.code, meant.PagesBringBroken)
	}
}

// broughtThousands is a round number as a person reads it.
func broughtThousands(count int) meant.Value { return meant.Name(fmt.Sprintf("%d,000", count/1000)) }

// A part is looked through without the server too, by leafen share check.
func init() { pagesBringIn.Look = lookAtBroughtPages }

func lookAtBroughtPages(ctx context.Context, looking bringin.Looking) (bringin.Contents, error) {
	opened, err := looking.Open()
	if err != nil {
		return bringin.Contents{}, err
	}
	defer opened.Close()
	inside, seen := newBroughtInside(), (func(*broughtLine))(nil)
	if looking.Names {
		seen = inside.read
	}
	holds, err := countBroughtPages(ctx, opened, opened.Size(), seen)
	if err != nil {
		return bringin.Contents{}, broughtPagesRefusal(err)
	}
	holds.Inside = inside.told()
	return holds, nil
}

// countBroughtPages counts what a part holds. seen has each line once the door
// has gone through it.
func countBroughtPages(ctx context.Context, bytes io.ReaderAt, size int64, seen func(*broughtLine)) (bringin.Contents, error) {
	archive, err := zip.NewReader(bytes, size)
	if err != nil {
		return bringin.Contents{}, workspaceImportInvalid("the bundle isn't a ZIP file")
	}
	entries, descriptor, err := readWorkspaceImportArchiveEnvelope(archive)
	if err != nil {
		return bringin.Contents{}, err
	}
	if err := validateWorkspaceImportArchiveFileEnvelope(descriptor, entries); err != nil {
		return bringin.Contents{}, err
	}
	files, risky, err := lookAtBroughtFiles(ctx, bytes, entries)
	if err != nil {
		return bringin.Contents{}, err
	}
	gate := broughtGate{Shut: true, Share: true}
	counts, shut, lines := map[string]int{broughtCountFiles: len(files)}, map[bringin.HeldWhat]int{}, 0
	err = eachBroughtLine(ctx, entries[workspaceExportEntitiesPath], func(place string, raw []byte) error {
		entity, err := readWorkspaceImportArchiveEntity(raw)
		if err != nil {
			return workspaceImportAt(err, place)
		}
		if _, known := descriptorCounted[entity.Kind]; !known {
			return workspaceImportAt(workspaceImportInvalid("its kind isn't one a bundle holds"), place)
		}
		if comes, _, err := gate.hears(entity); err != nil {
			return workspaceImportAt(err, place)
		} else if !comes {
			return nil
		}
		if of := broughtCounted[entity.Kind]; of != "" {
			counts[of]++
		}
		if lines++; lines > broughtLinesMost || counts[broughtCountPages] > broughtPagesMost {
			return refuseBroughtPages(bringin.CodeTooLarge, meant.PagesBringTooMany(broughtThousands(broughtLinesMost), broughtThousands(broughtPagesMost)))
		}
		line := gate.line(entity, func(sourceID string) (broughtFile, error) { return files[sourceID], nil })
		if line.failed != nil {
			return line.failed
		}
		if seen != nil {
			seen(line)
		}
		held := []bringin.HeldWhat{}
		for _, one := range line.held {
			held = append(held, one.What)
		}
		countShut(shut, line.kind, held)
		return nil
	})
	if err != nil {
		return bringin.Contents{}, err
	}
	holds := bringin.Contents{Risky: risky, Shut: shut}
	for _, of := range []string{broughtCountPages, broughtCountDatabases, broughtCountRows, broughtCountTemplates, broughtCountAutomations, broughtCountFiles} {
		if counts[of] > 0 {
			holds.Counts = append(holds.Counts, bringin.Count{Of: of, N: counts[of]})
		}
	}
	return holds, nil
}

// descriptorCounted are the kinds of line a bundle holds.
var descriptorCounted = emptyWorkspaceExportCounts()

// lookAtBroughtFiles reads the list of a file's own files, by their names for
// them, and which could run on someone's computer.
func lookAtBroughtFiles(ctx context.Context, bytes io.ReaderAt, entries map[string]*zip.File) (map[string]broughtFile, []bringin.RiskyFile, error) {
	files, risky := map[string]broughtFile{}, []bringin.RiskyFile{}
	data := entries[workspaceExportFilesDataPath]
	from, err := data.DataOffset()
	if err != nil {
		return nil, nil, workspaceImportFilesMismatch()
	}
	at := int64(0)
	err = eachBroughtLine(ctx, entries[workspaceExportFilesIndexPath], func(place string, raw []byte) error {
		entry, err := decodeWorkspaceImportArchiveFile(raw, "", at)
		if err != nil {
			return workspaceImportAt(err, place)
		}
		if entry.Bytes > int64(data.UncompressedSize64)-at {
			return workspaceImportFilesMismatch()
		}
		if _, twice := files[entry.SourceID]; twice {
			return workspaceImportAt(workspaceImportInvalid("id is an earlier file's too"), place)
		}
		if entry, err = entry.broughtAs(); err != nil {
			return workspaceImportAt(err, place)
		}
		why, err := broughtRisky(entry, io.NewSectionReader(bytes, from+at, entry.Bytes))
		if err != nil {
			return err
		}
		if why != "" {
			risky = append(risky, bringin.RiskyFile{ID: entry.SourceID, Name: entry.Name, Bytes: entry.Bytes, Why: why})
		}
		files[entry.SourceID] = broughtFile{Name: entry.Name, ContentType: entry.ContentType, SHA256: entry.SHA256}
		at += entry.Bytes
		return nil
	})
	return files, risky, err
}

// eachBroughtLine hands visit each line of an entry, without its line break.
func eachBroughtLine(ctx context.Context, entry *zip.File, visit func(place string, line []byte) error) error {
	body, err := entry.Open()
	if err != nil {
		return workspaceImportInvalid(entry.Name + " doesn't open")
	}
	defer body.Close()
	lines, most := bufio.NewReaderSize(body, workspaceExportReaderWindowBytes), int(workspaceImportArchiveLineBytes())
	line := []byte{}
	for number := 1; ; {
		if err := ctx.Err(); err != nil {
			return err
		}
		piece, err := lines.ReadSlice('\n')
		line = append(line, piece...)
		place := fmt.Sprintf("%s line %d", entry.Name, number)
		if len(line) > most {
			return workspaceImportAt(workspaceImportInvalid("longer than a line of a bundle is"), place)
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(err, io.EOF) {
			if len(line) > 0 {
				return workspaceImportAt(workspaceImportInvalid(workspaceImportArchiveLineShape), place)
			}
			return nil
		}
		if errors.Is(err, zip.ErrChecksum) || errors.Is(err, io.ErrUnexpectedEOF) {
			return workspaceImportInvalid(entry.Name + " isn't whole")
		}
		if err != nil {
			return err
		}
		if err := visit(place, line[:len(line)-1]); err != nil {
			return err
		}
		line, number = line[:0], number+1
	}
}
