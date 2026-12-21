package v3

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"path"
	"regexp"
	"strings"
	"sync"

	"golang.org/x/text/unicode/norm"
)

// archiveReader reads a ZIP's stored bytes at offsets, as a ZIP is read. An
// error of the store's own is kept apart (failed): it says nothing of the
// archive, only that it can't be read now.
type archiveReader struct {
	sync.Mutex
	from   io.ReadSeekCloser
	failed error
}

func (reader *archiveReader) ReadAt(buffer []byte, offset int64) (int, error) {
	reader.Lock()
	defer reader.Unlock()
	if _, err := reader.from.Seek(offset, io.SeekStart); err != nil {
		return 0, err
	}
	read, err := io.ReadFull(reader.from, buffer)
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		return read, io.EOF
	}
	if err != nil {
		reader.failed = err
	}
	return read, err
}

func (reader *archiveReader) storeFailed() error {
	reader.Lock()
	defer reader.Unlock()
	return reader.failed
}

// importArchive is one of an import's ZIPs.
type importArchive struct {
	seq, next          int
	name, upload, blob string
	counted            bool
}

// errArchivesGone is an import whose archives were let go of.
var errArchivesGone = errors.New("drive: the import's archives are gone")

// openArchive opens a ZIP where it waits: in the pieces it was sent in, or
// in the drive. zip.ErrFormat is one that isn't a ZIP, or not all of one.
func (api *API) openArchive(ctx context.Context, archive importArchive) (*zip.Reader, *archiveReader, error) {
	var stored io.ReadSeekCloser
	var size int64
	if archive.upload != "" {
		parts, err := api.uploadParts(ctx, archive.upload)
		if err != nil {
			return nil, nil, err
		}
		if len(parts) == 0 {
			return nil, nil, errArchivesGone
		}
		joined := &pieces{ctx: ctx, area: api.files}
		for _, part := range parts {
			joined.list = append(joined.list, piece{key: part.key, size: part.size})
			joined.starts = append(joined.starts, joined.size)
			joined.size += part.size
		}
		stored, size = joined, joined.size
	} else {
		opened, err := api.openContent(ctx, archive.blob)
		if err != nil {
			return nil, nil, err
		}
		if size, err = opened.Seek(0, io.SeekEnd); err != nil {
			opened.Close()
			return nil, nil, err
		}
		stored = opened
	}
	reader := &archiveReader{from: stored}
	zipped, err := zip.NewReader(reader, size)
	if err != nil {
		stored.Close()
		if failed := reader.storeFailed(); failed != nil {
			return nil, nil, failed
		}
		return nil, nil, zip.ErrFormat
	}
	return zipped, reader, nil
}

// importEntry is an entry as it comes in: where in the import's folder, or
// why it stays out.
type importEntry struct {
	*zip.File
	path   string // in the import's folder, "" for one that is no file of the person's
	folder bool
	// left is why it is left out, "" when it comes; leftAs is what the
	// report names then, one line for all that share it.
	left, leftAs string
}

// archiveLayout says where an archive's entries go.
type archiveLayout struct {
	// drives are the folders under "Takeout/" that are Google Drive's when
	// some are known to be: the export's other products aren't the drive's.
	drives map[string]bool
	// many is a Takeout of several products none of which is known as
	// Drive's: each keeps its folder.
	many bool
	// wrap is the folder an archive's own entries go in, for one named
	// after the one folder it holds (Dropbox and OneDrive leave the name off).
	wrap string
	// korean is whether the names that say no encoding are in Korean Windows'.
	korean bool
	// pacific is whether it is Google Drive's own download, whose times are in
	// US Pacific time (import_times.go).
	pacific bool
}

// takeoutDrive are the names Google Takeout gives Drive's folder, by the
// language of the export.
var takeoutDrive = map[string]bool{
	"Drive": true, "Google Drive": true, "드라이브": true, "Google 드라이브": true, "ドライブ": true, "Google ドライブ": true,
	"云端硬盘": true, "Google 云端硬盘": true, "雲端硬碟": true, "Google 雲端硬碟": true, "Диск": true, "Google Диск": true,
	"ไดรฟ์": true, "Google ไดรฟ์": true, "Disk": true, "Disco": true, "Google Disk": true,
}

// entryName is an entry's path as text, parted by "/".
func entryName(entry *zip.File, korean bool) string {
	name := archiveText(entry.Name, korean && entry.NonUTF8)
	// Windows' own tools part folders by "\", which the format doesn't allow.
	if !strings.Contains(name, "/") {
		name = strings.ReplaceAll(name, `\`, "/")
	}
	return strings.TrimPrefix(path.Clean("/"+name), "/")
}

// sentAs is the end Google Drive's and a browser's downloads put on an
// archive's name: when it was made and its number, or " (1)" for one
// downloaded again.
var sentAs = regexp.MustCompile(`(-\d{8}T\d{6}Z(-\d+)*|\s*\(\d+\))$`)

// driveNamed is the name Google Drive gives a ZIP it makes for a download:
// what it holds, when it was made in UTC and its number,
// "Plans-20261217T031500Z-1-001.zip". A ZIP of another name is one somebody
// made, whatever drive its files are said to come from.
var driveNamed = regexp.MustCompile(`-\d{8}T\d{6}Z-`)

// unnamed are the names a drive gives a download of several things picked
// together, which keep their own folders in it.
var unnamed = regexp.MustCompile(`(?i)^(drive-download|takeout|onedrive_.*|dropbox|files|archive)$`)

// layoutOf reads how an archive is laid out; tops collects the folders under
// "Takeout/" of all of an import's archives.
func layoutOf(source, name string, zipped *zip.Reader, tops map[string]bool) archiveLayout {
	base := strings.TrimSpace(norm.NFC.String(name))
	if strings.EqualFold(path.Ext(base), ".zip") {
		base = base[:len(base)-len(".zip")]
	}
	for sentAs.MatchString(base) {
		base = strings.TrimSpace(sentAs.ReplaceAllString(base, ""))
	}
	takeout, outside, korean := false, false, namedInKorean(zipped)
	for _, entry := range zipped.File {
		named := entryName(entry, korean)
		if named == "" || importJunk(named) {
			continue
		}
		top, rest, inside := strings.Cut(named, "/")
		if source == "googleDrive" && top == "Takeout" {
			takeout = true
			if product, _, deeper := strings.Cut(rest, "/"); deeper {
				tops[product] = true
			}
			continue
		}
		if top != base || !inside && !entry.FileInfo().IsDir() {
			outside = true
		}
	}
	layout := archiveLayout{korean: korean, pacific: source == "googleDrive" && !takeout && driveNamed.MatchString(name)}
	if !takeout && outside && base != "" && !unnamed.MatchString(base) {
		layout.wrap = strings.ReplaceAll(base, "/", "_")
	}
	return layout
}

// under settles a layout once every archive's folders under "Takeout/" are known.
func (layout archiveLayout) under(tops map[string]bool) archiveLayout {
	layout.drives = map[string]bool{}
	for top := range tops {
		if takeoutDrive[top] {
			layout.drives[top] = true
		}
	}
	layout.many = len(layout.drives) == 0 && len(tops) > 1
	return layout
}

// importJunk are files systems make for themselves, which aren't the person's.
func importJunk(name string) bool {
	return strings.HasPrefix(name, "__MACOSX/") || name == "__MACOSX" || davJunk(path.Base(name))
}

// place says where an entry goes.
func (layout archiveLayout) place(source string, entry *zip.File) importEntry {
	placed := importEntry{File: entry, folder: entry.FileInfo().IsDir()}
	name := entryName(entry, layout.korean)
	if name == "" || importJunk(name) {
		return placed
	}
	if rest, ok := strings.CutPrefix(name+"/", "Takeout/"); ok && source == "googleDrive" {
		product, inner, _ := strings.Cut(strings.TrimSuffix(rest, "/"), "/")
		switch {
		case inner == "" && !placed.folder, product == "":
			// Takeout's own page about the export (archive_browser.html).
			return placed
		case len(layout.drives) > 0 && !layout.drives[product]:
			if !placed.folder {
				placed.path, placed.left, placed.leftAs = inner, "otherProduct", "Takeout/"+product
			}
			return placed
		case layout.many:
			placed.path = product + "/" + inner
			placed.path = strings.TrimSuffix(placed.path, "/")
		default:
			placed.path = inner
		}
	} else if layout.wrap != "" {
		placed.path = layout.wrap + "/" + name
	} else {
		placed.path = name
	}
	if !placed.folder {
		switch {
		case entry.Flags&0x1 != 0:
			placed.left = "encrypted"
		case entry.Method != zip.Store && entry.Method != zip.Deflate:
			placed.left = "unsupported"
		}
		placed.leftAs = placed.path
	}
	return placed
}
