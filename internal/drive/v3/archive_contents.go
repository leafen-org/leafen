package v3

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/unicode/norm"
	"unicode/utf8"
)

// What an archive holds, for the preview to list as Google's lists it: the
// names, sizes and times of a ZIP's entries, read from its directory alone —
// a ZIP of any size is not read through — or of a tar's, plain or gzipped,
// which has no directory and is read from its start, so far. Nothing in it
// is unpacked, kept or given out; what the list holds is its entries' names,
// at most as much of them as a ZIP's directory read for it is, whatever
// the server's memory.

const (
	// archiveReadMost is how much of a ZIP is read to list it: its directory,
	// some tens of thousands of names.
	archiveReadMost = 8 << 20
	// archiveEntriesMost is the most entries a list holds; a list with more
	// says it is incomplete.
	archiveEntriesMost = 20_000
	// tarReadMost and tarTimeMost are how far into a tar, unpacked, the list
	// goes, and how long it takes over it: read through as it comes, none of
	// it held but its entries' names.
	tarReadMost = 512 << 20
	tarTimeMost = 5 * time.Second
	// tarNamesMost is how much of its entries' names a tar's list holds, as
	// much as a ZIP's directory read; a list with more says it is
	// incomplete. (A tar's name may be a megabyte long, and one of a few
	// hundred of them, gzipped to a megabyte, held half a gigabyte.)
	tarNamesMost = archiveReadMost
)

var errNotArchive = errors.New("not an archive the drive lists")

// archiveEntry is one entry of an archive, by its path in it.
type archiveEntry struct {
	path     string
	folder   bool
	size     int64
	modified time.Time
	// zoned says the time is an instant, not a clock's reading.
	zoned bool
}

// listArchive answers GET files/{fileId}/archive (Leafen's): an archive's
// entries, for whoever may see it, as its preview shows them (seen.go).
func (api *API) listArchive(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	ctx := request.Context()
	item, _, err := api.find(ctx, api.store.DB(), person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	unlisted := func() {
		writeError(response, http.StatusBadRequest, "badRequest", "The file isn't a ZIP or tar archive the drive can list.")
	}
	if item.isFolder() || item.isShortcut() || !item.HeadRevision.Valid {
		unlisted()
		return
	}
	var blob string
	if err := api.store.DB().QueryRowContext(ctx, `SELECT blob FROM revisions WHERE id = ?`, item.HeadRevision.String).Scan(&blob); err != nil {
		writeBackendError(response)
		return
	}
	source, err := api.openContent(ctx, blob)
	if err != nil {
		writeError(response, http.StatusServiceUnavailable, "backendError", "Backend Error")
		return
	}
	defer source.Close()
	entries, incomplete, err := readArchive(ctx, source, item.Size.Int64, item.Name)
	if errors.Is(err, errNotArchive) {
		unlisted()
		return
	}
	if err != nil {
		writeError(response, http.StatusServiceUnavailable, "backendError", "Backend Error")
		return
	}
	list := make([]archiveEntryWire, 0, len(entries))
	for _, entry := range entries {
		one := archiveEntryWire{Path: entry.path, Folder: entry.folder}
		if !entry.folder && entry.size >= 0 {
			one.Size = strconv.FormatInt(entry.size, 10)
		}
		if !entry.modified.IsZero() && entry.modified.Year() > 1980 {
			// A ZIP's plain time is its maker's clock, in no zone said: it is
			// written without one, to be read as the reader's own clock.
			if entry.zoned {
				one.ModifiedTime = entry.modified.UTC().Format(timeLayout)
			} else {
				one.ModifiedTime = entry.modified.Format("2006-01-02T15:04:05")
			}
		}
		list = append(list, one)
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "*"
	}
	writeFields(response, fields, archiveContentsWire{Kind: "drive#archive", Entries: list, Incomplete: incomplete})
}

// readArchive lists an archive by what its bytes are, whatever its name says.
func readArchive(ctx context.Context, source io.ReadSeekCloser, size int64, name string) ([]archiveEntry, bool, error) {
	head := make([]byte, 512)
	n, err := io.ReadFull(source, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, false, err
	}
	head = head[:n]
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return nil, false, err
	}
	switch {
	case len(head) > 262 && string(head[257:262]) == "ustar":
		return readTar(ctx, source)
	case len(head) > 2 && head[0] == 0x1f && head[1] == 0x8b:
		return readGzip(ctx, source, name)
	}
	return readZip(source, size)
}

// readZip reads a ZIP's directory, at its end.
func readZip(source io.ReadSeekCloser, size int64) ([]archiveEntry, bool, error) {
	bounded := &boundedReaderAt{from: &archiveReader{from: source}, left: archiveReadMost}
	read, err := zip.NewReader(bounded, size)
	if err != nil {
		if bounded.failed != nil {
			return nil, false, bounded.failed
		}
		if bounded.left <= 0 {
			// A directory too large to read: an archive, whose list isn't shown.
			return nil, true, nil
		}
		return nil, false, errNotArchive
	}
	var entries []archiveEntry
	inKorean := namedInKorean(read)
	for _, entry := range read.File {
		if len(entries) == archiveEntriesMost {
			return entries, true, nil
		}
		name, ok := archivePath(entry.Name, inKorean && entry.NonUTF8)
		if !ok {
			continue
		}
		entries = append(entries, archiveEntry{path: name, folder: entry.FileInfo().IsDir(), size: int64(entry.UncompressedSize64),
			modified: entry.Modified, zoned: entry.Modified.Location() != time.UTC})
	}
	return entries, false, nil
}

// boundedReaderAt reads at offsets until it has read so much, remembering a
// failure of the storage under it, which the ZIP reader takes for the ZIP's.
type boundedReaderAt struct {
	from   io.ReaderAt
	left   int64
	failed error
}

func (reader *boundedReaderAt) ReadAt(buffer []byte, offset int64) (int, error) {
	if reader.left -= int64(len(buffer)); reader.left <= 0 {
		return 0, io.ErrShortBuffer
	}
	n, err := reader.from.ReadAt(buffer, offset)
	if err != nil && err != io.EOF {
		reader.failed = err
	}
	return n, err
}

// readGzip reads a gzipped tar's entries, or the one file a plain gzip holds.
func readGzip(ctx context.Context, source io.Reader, name string) ([]archiveEntry, bool, error) {
	unpacked, err := gzip.NewReader(bufio.NewReader(source))
	if err != nil {
		return nil, false, errNotArchive
	}
	defer unpacked.Close()
	ahead := bufio.NewReaderSize(unpacked, 1024)
	if head, _ := ahead.Peek(512); len(head) > 262 && string(head[257:262]) == "ustar" {
		return readTar(ctx, ahead)
	}
	inner, ok := archivePath(path.Base(unpacked.Name), false)
	if !ok || inner == "." {
		inner = strings.TrimSuffix(name, path.Ext(name))
	}
	// Its size unpacked isn't known without unpacking it.
	return []archiveEntry{{path: inner, size: -1, modified: unpacked.ModTime, zoned: true}}, false, nil
}

// readTar reads a tar's entries one after another, so far and no further.
func readTar(ctx context.Context, source io.Reader) ([]archiveEntry, bool, error) {
	until := time.Now().Add(tarTimeMost)
	limited := &io.LimitedReader{R: source, N: tarReadMost}
	read := tar.NewReader(limited)
	var entries []archiveEntry
	names := 0
	for {
		if len(entries) == archiveEntriesMost || limited.N <= 0 || names > tarNamesMost || time.Now().After(until) || ctx.Err() != nil {
			return entries, true, ctx.Err()
		}
		entry, err := read.Next()
		if err == io.EOF {
			return entries, limited.N <= 0, nil
		}
		if err != nil {
			if len(entries) == 0 {
				return nil, false, errNotArchive
			}
			return entries, true, nil
		}
		if names += len(entry.Name); names > tarNamesMost {
			continue
		}
		name, ok := archivePath(entry.Name, false)
		if !ok {
			continue
		}
		entries = append(entries, archiveEntry{path: name, folder: entry.Typeflag == tar.TypeDir, size: entry.Size, modified: entry.ModTime,
			zoned: true})
	}
}

// archivePath is an entry's path as it is shown: within the archive, its
// folders parted by /.
func archivePath(name string, inKorean bool) (string, bool) {
	name = strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(archiveText(name, inKorean), `\`, "/")), "/")
	return name, name != ""
}

// archiveText is a name in an archive as text, its letters composed: one in
// no said encoding is read as UTF-8 where it is, else, or where the archive's
// names are in it, in the Korean code page (949) that archives made on a
// Korean Windows name their files in.
func archiveText(name string, inKorean bool) string {
	if inKorean || !utf8.ValidString(name) {
		if read, err := korean.EUCKR.NewDecoder().String(name); err == nil && !strings.ContainsRune(read, utf8.RuneError) {
			name = read
		}
	}
	return norm.NFC.String(strings.ToValidUTF8(name, "\uFFFD"))
}

// namedInKorean says whether a ZIP's names that say no encoding are in the
// Korean code page: one of them isn't UTF-8, so the others aren't either,
// though a short one may read as it.
func namedInKorean(zipped *zip.Reader) bool {
	return slices.ContainsFunc(zipped.File, func(entry *zip.File) bool { return entry.NonUTF8 && !utf8.ValidString(entry.Name) })
}
