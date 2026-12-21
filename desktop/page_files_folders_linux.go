//go:build linux && !android

package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A folder dropped on a window or pasted into it is given to the page as a
// browser gives one (page_files_linux.go): by its name at once, and what is
// in it a hundred or so at a time as the page's reader asks
// (FileSystemDirectoryReader.readEntries), each time with those files alone.
// A page can't ask the app of itself, so while the folders are read the app
// asks the page now and then which it waits for.

const (
	// folderReadAtOnce is how much of one folder one answer reads, as a
	// browser's reader gives it.
	folderReadAtOnce = 100
	// folderReadAhead bounds one answer: the folders the page waits for
	// first, then the folders found in them, up to so many in all.
	folderReadAhead = 1000
	// folderReadLook is how often a page that waits for nothing is asked,
	// and folderReadTaken how soon again while what was read last is on its
	// way to the page's readers.
	folderReadLook  = 40 * time.Millisecond
	folderReadTaken = 5 * time.Millisecond
	// folderReadIdle is how long the folders stay open for a page that asks
	// for nothing more.
	folderReadIdle = 30 * time.Second
)

// droppedFolder is a folder the page may read, with how far it has.
type droppedFolder struct {
	path  string
	dir   *os.File
	ended bool
}

// folderListing is what of one folder an answer carries.
type folderListing struct {
	ID      string      `json:"id"`
	Entries []givenFile `json:"entries"`
	Ended   bool        `json:"ended,omitempty"`
}

// folderReads are the folders of the last drop or paste: a new one lets go
// of those before.
var folderReads struct {
	mu      sync.Mutex
	reads   int
	folders map[string]*droppedFolder
	// ahead are the folders found and not read yet, in the order found.
	ahead []string
}

// newFolderReads lets go of the folders given before and starts on those of
// a drop or a paste: named names each folder it gives, for the page to ask
// for it by.
func newFolderReads() (named func(path string) string, reads int) {
	folderReads.mu.Lock()
	defer folderReads.mu.Unlock()
	closeFoldersLocked()
	folderReads.reads++
	reads = folderReads.reads
	return func(path string) string {
		folderReads.mu.Lock()
		defer folderReads.mu.Unlock()
		if folderReads.reads != reads {
			return ""
		}
		return addFolderLocked(path)
	}, reads
}

func addFolderLocked(path string) string {
	random := make([]byte, 12)
	_, _ = rand.Read(random)
	id := hex.EncodeToString(random)
	folderReads.folders[id] = &droppedFolder{path: path}
	return id
}

func closeFoldersLocked() {
	for _, folder := range folderReads.folders {
		if folder.dir != nil {
			_ = folder.dir.Close()
		}
	}
	folderReads.folders = map[string]*droppedFolder{}
	folderReads.ahead = nil
}

func foldersAmong(given []givenFile) bool {
	for _, each := range given {
		if each.Folder {
			return true
		}
	}
	return false
}

// followFolderReads answers the page's reads of the folders it was given,
// until a new drop or paste or until it has asked for nothing a while: then
// what is left of them ends, for the page as well, so no read waits on.
func followFolderReads(window *application.WebviewWindow, reads int) {
	defer func() {
		folderReads.mu.Lock()
		ended := []folderListing{}
		if folderReads.reads == reads {
			for id, folder := range folderReads.folders {
				if !folder.ended {
					ended = append(ended, folderListing{ID: id, Entries: []givenFile{}, Ended: true})
				}
			}
			closeFoldersLocked()
		}
		folderReads.mu.Unlock()
		if len(ended) > 0 {
			askPageOfFiles(window, "read", toldOfFiles{Listed: ended})
		}
	}()
	asked := time.Now()
	for time.Since(asked) < folderReadIdle {
		folderReads.mu.Lock()
		current := folderReads.reads == reads
		folderReads.mu.Unlock()
		if !current {
			return
		}
		answer, ran := pageOfFiles(window, "wanted", toldOfFiles{})
		var wanted []string
		switch {
		// What was read last is still on its way to the page's readers.
		case ran && answer == `"busy"`:
			asked = time.Now()
			time.Sleep(folderReadTaken)
			continue
		case !ran || json.Unmarshal([]byte(answer), &wanted) != nil || len(wanted) == 0:
			time.Sleep(folderReadLook)
			continue
		}
		listed, files := readFolders(reads, wanted)
		told := toldOfFiles{Name: fileFieldName(), Count: len(files), Listed: listed}
		if len(files) > 0 {
			giveFiles(told.Name, files)
		}
		askPageOfFiles(window, "read", told)
		asked = time.Now()
	}
}

// readFolders reads on in the folders the page waits for, then in those
// found and not read yet, in the order they were found, up to
// folderReadAhead entries: their listings, and the files in them in the
// order the listings count them.
func readFolders(reads int, wanted []string) ([]folderListing, []string) {
	folderReads.mu.Lock()
	defer folderReads.mu.Unlock()
	listed, files := []folderListing{}, []string{}
	queue := append(append([]string{}, wanted...), folderReads.ahead...)
	folderReads.ahead = nil
	seen := map[string]bool{}
	left := folderReadAhead
	for at := 0; at < len(queue); at++ {
		id := queue[at]
		if seen[id] {
			continue
		}
		seen[id] = true
		folder := folderReads.folders[id]
		if folderReads.reads != reads || folder == nil || folder.ended {
			if at < len(wanted) {
				listed = append(listed, folderListing{ID: id, Entries: []givenFile{}, Ended: true})
			}
			continue
		}
		if left <= 0 {
			folderReads.ahead = append(folderReads.ahead, queue[at:]...)
			break
		}
		listing := folderListing{ID: id, Entries: []givenFile{}}
		for left > 0 && !listing.Ended {
			entries, ended := folder.read(min(folderReadAtOnce, left))
			listing.Ended = ended
			left -= len(entries)
			for _, entry := range entries {
				path := filepath.Join(folder.path, entry.Name())
				about, err := os.Stat(path)
				if err != nil {
					continue
				}
				name := entry.Name()
				switch {
				// A folder linked from inside itself would never end.
				case about.IsDir() && entry.Type()&os.ModeSymlink == 0:
					inside := addFolderLocked(path)
					listing.Entries = append(listing.Entries, givenFile{Name: name, Folder: true, ID: inside})
					queue = append(queue, inside)
				case about.Mode().IsRegular():
					listing.Entries = append(listing.Entries, givenFile{Name: name, Type: typeByName(name), File: len(files)})
					files = append(files, path)
				}
			}
		}
		listed = append(listed, listing)
	}
	return listed, files
}

// read reads on in a folder, and says whether that is all of it.
func (folder *droppedFolder) read(count int) ([]os.DirEntry, bool) {
	if folder.dir == nil {
		dir, err := os.Open(folder.path)
		if err != nil {
			folder.ended = true
			return nil, true
		}
		folder.dir = dir
	}
	entries, err := folder.dir.ReadDir(count)
	if err != nil || len(entries) < count {
		_ = folder.dir.Close()
		folder.dir, folder.ended = nil, true
	}
	return entries, folder.ended
}
