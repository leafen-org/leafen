package app

import (
	"context"
	"io"
	"slices"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/filetraces"
)

// The files that go are those the lines name, each without what it says of
// who made it and where (internal/filetraces). Which could run where they are
// taken to, and which may still name their maker, the sharer is told before.

// takenFile is a file of what is shared, and what goes of it.
type takenFile struct {
	workspaceExportFileSnapshot
	goes  filetraces.Said
	risky bringin.RiskyKind
	// bytes and sha256 are of it as it goes.
	bytes  int64
	sha256 string
}

// takenFiles gathers them.
type takenFiles struct {
	*takenPages
	files  *filesystem.System
	author string
	named  map[string]*takenFile
	order  []string
	missed map[string]bool
}

func (taken *takenPages) openFiles(people *takenPeople) (*takenFiles, error) {
	files, err := taken.server.NewFilesystem()
	if err != nil {
		return nil, err
	}
	author := "작성자"
	if people.person != "사람" {
		author = "Author"
	}
	return &takenFiles{takenPages: taken, files: files, author: author, named: map[string]*takenFile{}, missed: map[string]bool{}}, nil
}

// name puts, where a line names a file, the archive's name for it: one that is
// gone or still arriving is named nowhere.
func (files *takenFiles) name(item workspaceExportInventoryItem) error {
	met := map[string]struct{}{}
	workspaceFileIDsNamed(item.Value, met)
	if len(met) == 0 {
		return nil
	}
	unknown := slices.ContainsFunc(referenceIDs(met), func(id string) bool { return files.named[id] == nil && !files.missed[id] })
	if unknown {
		found, _, _, err := snapshotWorkspaceExportFiles(files.app, files.workspaceID(), []workspaceExportInventoryItem{item})
		if err != nil {
			return err
		}
		for _, file := range found {
			if files.named[file.RecordID] == nil {
				files.named[file.RecordID] = &takenFile{workspaceExportFileSnapshot: file}
				files.order = append(files.order, file.RecordID)
			}
		}
	}
	mapWorkspaceFileNames(item.Value, func(name workspaceFileName) (string, bool) {
		id, managed := name.fileID()
		if !managed {
			return name.Text, true
		}
		if files.named[id] != nil {
			return workspaceImportArchiveFileMarkerPrefix + id, true
		}
		files.missed[id] = true
		return name.Text, name.Loose && !name.addressed()
	})
	files.measured(item.Value)
	return nil
}

// measured puts beside a file's name its size and digest as it goes, once
// they are known: those of the file as it is kept tell which it was.
func (files *takenFiles) measured(value any) {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			files.measured(item)
		}
	case map[string]any:
		if id, named := strings.CutPrefix(mapString(typed, "fileId"), workspaceImportArchiveFileMarkerPrefix); named && files.named[id] != nil {
			if _, has := typed["sha256"]; has {
				typed["sha256"] = files.named[id].sha256
			}
			if _, has := typed["size"]; has {
				typed["size"] = float64(files.named[id].bytes)
			}
		}
		for _, item := range typed {
			files.measured(item)
		}
	}
}

// look reads a file through for what goes of it.
func (files *takenFiles) look(file *takenFile, use func(*filetraces.Copy) error) error {
	read, err := files.files.GetReader(file.StorageKey)
	if err != nil {
		return err
	}
	defer read.Close()
	source := &readerFromAnywhere{from: read}
	copied, err := filetraces.Look(files.ctx, source, file.Bytes, files.author)
	if err != nil {
		return err
	}
	file.goes, file.bytes, file.sha256 = copied.Said, copied.Bytes, copied.SHA256
	if use == nil {
		file.risky, err = bringin.Risky(file.Name, source, file.Bytes)
		return err
	}
	return use(copied)
}

// lookAtAll reads every file through.
func (files *takenFiles) lookAtAll() error {
	slices.Sort(files.order)
	for _, id := range files.order {
		if err := files.look(files.named[id], nil); err != nil {
			return err
		}
	}
	return nil
}

// tell adds the files to what goes.
func (files *takenFiles) tell(goes *bringin.Contents) {
	told := filetraces.Told{}
	for _, id := range files.order {
		file := files.named[id]
		told.Add(file.goes)
		if file.risky != "" {
			goes.Risky = append(goes.Risky, bringin.RiskyFile{ID: id, Name: bringin.ShownName(file.Name), Bytes: file.bytes, Why: file.risky})
		}
	}
	goes.Counts = append(goes.Counts, takenCounts([]string{"files"}, map[string]int{"files": len(files.order)})...)
	goes.Counts = append(goes.Counts, told.Counts()...)
}

// write writes a file as it goes, the same bytes its look counted.
func (files *takenFiles) write(ctx context.Context, file *takenFile, to io.Writer) error {
	said, sum := file.bytes, file.sha256
	return files.look(file, func(copied *filetraces.Copy) error {
		if copied.Bytes != said || copied.SHA256 != sum {
			return newWorkspaceExportFailure(errorCodeWorkspaceExportSourceChanged)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		_, err := copied.WriteTo(to)
		return err
	})
}

// readerFromAnywhere reads a kept file at any place of it.
type readerFromAnywhere struct {
	mu   sync.Mutex
	from io.ReadSeeker
	at   int64
}

func (read *readerFromAnywhere) ReadAt(into []byte, at int64) (int, error) {
	read.mu.Lock()
	defer read.mu.Unlock()
	if at != read.at {
		if _, err := read.from.Seek(at, io.SeekStart); err != nil {
			return 0, err
		}
		read.at = at
	}
	n, err := io.ReadFull(read.from, into)
	read.at += int64(n)
	if err == io.ErrUnexpectedEOF {
		err = io.EOF
	}
	return n, err
}

// takenCounts are counts by name, those there are.
func takenCounts(names []string, counts map[string]int) []bringin.Count {
	told := []bringin.Count{}
	for _, name := range names {
		if counts[name] > 0 {
			told = append(told, bringin.Count{Of: name, N: counts[name]})
		}
	}
	return told
}
