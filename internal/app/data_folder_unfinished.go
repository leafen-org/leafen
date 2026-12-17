package app

import (
	"errors"
	"io/fs"
	"os"
	"regexp"
	"strings"

	"leafen.org/leafen/internal/storedfiles"
)

// What writes a file into the data folder gives it a name of its own until
// it is whole, then the name it keeps. No record points to the first: read
// for a backup, it is half a file, and by the time its turn comes it has
// mostly gone. So backups leave these names out:
//
//   - in the large-file folder — attachments, apps' files, the services' —
//     the store's "<name>.<when, in hexadecimal>.tmp";
//   - exports, imports and moves under way, the first setup's notes, the
//     desktop app's small files, Tailscale's state: "<name>.tmp", with the
//     digits Tailscale adds;
//   - what is downloaded or made again: "<name>.part", a folder of pages
//     being unpacked ("<name>.tmp-<digits>"), an app's screenshot, the office
//     engine's fonts and gzipped files (".shot-", ".reading-", ".making-").
//
// A restore of one service puts its files together, and keeps those it
// replaced, in folders of its own in the service's area (storedfiles.OfRestore):
// neither is the data's, so they are left out too.
var (
	storedFileUnfinishedName = regexp.MustCompile(`\.[0-9a-f]+\.tmp$`)
	workFileUnfinishedName   = regexp.MustCompile(`\.(tmp[0-9]*|tmp-[0-9]+|part)$|^\.(shot|reading|making)-[0-9]+$`)
)

// dataFolderUnfinished says whether the entry at path, name its place in the
// data folder, is a file or a folder still being written.
func dataFolderUnfinished(path, name string) bool {
	base := name[strings.LastIndexByte(name, '/')+1:]
	if !strings.HasPrefix(name, storedfiles.Folder+"/") {
		return workFileUnfinishedName.MatchString(base)
	}
	// Asked of every stored file, each time the replica looks for new ones.
	if strings.HasPrefix(base, ".") && storedfiles.OfRestore(name) {
		return true
	}
	if !strings.HasSuffix(base, ".tmp") || !storedFileUnfinishedName.MatchString(base) {
		return false
	}
	// A file a person put in may be named so itself. The store writes a
	// file's attributes beside it before the file has its name.
	_, err := os.Lstat(path + storedFileAttributesSuffix)
	return errors.Is(err, fs.ErrNotExist)
}
