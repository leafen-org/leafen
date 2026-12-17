package v3

import (
	"archive/zip"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

// When an archive's files were last changed at the source, and what of them
// says the source still has them as they came before.

// pacificTime is the zone Google Drive writes its downloads' times in,
// whatever the person's own: a file changed at 21:04 UTC in December is
// 13:04 in the ZIP Drive makes of its folder.
var pacificTime = func() *time.Location {
	if zone, err := time.LoadLocation("America/Los_Angeles"); err == nil {
		return zone
	}
	return time.FixedZone("PST", -8*60*60)
}()

// zonedTime says whether an entry carries a time of its own that says its
// zone — NTFS, Unix or extended — which Go reads in place of the MS-DOS one.
func zonedTime(extra []byte) bool {
	for len(extra) >= 4 {
		id, size := binary.LittleEndian.Uint16(extra), int(binary.LittleEndian.Uint16(extra[2:]))
		if id == 0x000a || id == 0x5455 || id == 0x5855 {
			return true
		}
		if len(extra) < 4+size {
			break
		}
		extra = extra[4+size:]
	}
	return false
}

// modifiedOf is when an entry was last changed, "" for no time at all. An
// MS-DOS time says no zone: it is the archive maker's, which Go takes for
// UTC; Google Drive's own downloads write US Pacific time.
func (layout archiveLayout) modifiedOf(entry *zip.File) string {
	at := entry.Modified
	if at.IsZero() || at.Year() <= 1980 {
		return ""
	}
	if layout.pacific && !zonedTime(entry.Extra) {
		at = time.Date(at.Year(), at.Month(), at.Day(), at.Hour(), at.Minute(), at.Second(), 0, pacificTime)
	}
	return at.UTC().Format(timeLayout)
}

// sign is an entry's mark: its content's CRC-32 and size, which the archive
// lists, so one unchanged since it came is known without unpacking, and when
// the source last changed it.
func (entry importEntry) sign(modified string) string {
	return fmt.Sprintf("crc32:%08x:%d:%s", entry.CRC32, entry.UncompressedSize64, modified)
}

// sameAtSource says whether what comes is what came before, by their marks.
// The same content is; so is a file of the same size the source last changed
// at the same time, as it came before, whose bytes are new only because the
// source wrote it out again — Google's own documents come as Word, Excel and
// PowerPoint files made anew at each export.
func sameAtSource(before, now string) bool {
	if before == now {
		return true
	}
	was, is := strings.SplitN(before, ":", 4), strings.SplitN(now, ":", 4)
	if len(was) < 3 || len(is) != 4 || was[0] != "crc32" || is[0] != "crc32" || was[2] != is[2] {
		return false
	}
	return was[1] == is[1] || len(was) == 4 && is[3] != "" && was[3] == is[3]
}
