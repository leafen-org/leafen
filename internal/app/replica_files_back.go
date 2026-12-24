package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Files a record names that aren't in the data folder any more, brought back
// from the replica. It kept its copy of them and nothing else did: they
// opened for nobody here, though a restore elsewhere would have had them. A
// minute after one is found missing, when what was on its way in or out has
// come or gone, its content is read from the place, checked, and put where it
// was; the next look finds it there.
//
// Reading a content is also how a file is found lost. A listing without it,
// or a place that answers it isn't there, may be the place's own going for a
// moment. So a content counts as gone, or as not whole, once reading it said
// so twice, a while apart, and the place showed whose it is before and after
// each. Whatever else keeps it from being read decides nothing.

// replicaContentAskAgain is how long after a content wasn't there it is asked
// for once more.
const replicaContentAskAgain = 2 * time.Second

// errReplicaContentUnread is a content the place holds none of, or not whole.
var errReplicaContentUnread = errors.New("the replica's place doesn't hold the file's content")

// replicaFilesBack is a session's bringing of files back.
type replicaFilesBack struct {
	runs  sync.WaitGroup
	mu    sync.Mutex
	going bool
	// over has nothing more brought back: the session ends.
	over bool
	// gone are the files whose contents weren't there, by path.
	gone   map[string]replicaContentGone
	untold []string
}

// replicaContentGone is a file's content that the place doesn't hold, or
// holds damaged.
type replicaContentGone struct {
	content string
	damaged bool
}

// proved is whether a file's content turned out not to be at the place, said
// once of one that isn't there at all: the file may come again, and go.
func (back *replicaFilesBack) proved(path, content string) bool {
	back.mu.Lock()
	defer back.mu.Unlock()
	gone, found := back.gone[path]
	if found && !gone.damaged {
		delete(back.gone, path)
	}
	return found && gone.content == content
}

// damaged is whether what is there of a file's content was read, and isn't it.
func (back *replicaFilesBack) damaged(path, content string) bool {
	back.mu.Lock()
	defer back.mu.Unlock()
	return back.gone[path] == replicaContentGone{content, true}
}

// told are the files newly found gone, said once.
func (back *replicaFilesBack) told() []string {
	back.mu.Lock()
	defer back.mu.Unlock()
	told := back.untold
	back.untold = nil
	return told
}

// mends is whether a file on its way is one whose content was found damaged
// at the place, said once: what is there gives way to it.
func (back *replicaFilesBack) mends(path, content string) bool {
	if !back.damaged(path, content) {
		return false
	}
	back.forget(path)
	return true
}

func (back *replicaFilesBack) forget(path string) {
	back.mu.Lock()
	defer back.mu.Unlock()
	delete(back.gone, path)
}

// begins is whether files may be brought back now: one session's go one
// after another.
func (back *replicaFilesBack) begins() bool {
	back.mu.Lock()
	defer back.mu.Unlock()
	if back.going || back.over {
		return false
	}
	back.going = true
	return true
}

func (back *replicaFilesBack) end() {
	back.mu.Lock()
	defer back.mu.Unlock()
	back.over = true
}

// bringBack brings files back beside the sending, at the comparing's pace,
// until ctx ends.
func (sync *replicaFileSync) bringBack(ctx context.Context, files []scheduledBackupEntry) {
	if len(files) == 0 || !sync.back.begins() {
		return
	}
	sync.back.runs.Go(func() {
		came, gone, failed, failure := []string{}, 0, 0, error(nil)
		runGuarded(sync.app, "replica files back", func() {
			pace := &replicaComparePace{ctx: ctx, since: time.Now()}
			for _, file := range files {
				back, err := sync.bringOneBack(ctx, file)
				switch {
				case ctx.Err() != nil:
					return
				case back:
					came = append(came, file.Path)
				case errors.Is(err, errReplicaContentUnread):
					gone++
				case err != nil:
					failed, failure = failed+1, err
				}
				if pace.rest() != nil {
					return
				}
			}
		})
		sync.back.mu.Lock()
		sync.back.going = false
		sync.back.mu.Unlock()
		if len(came) > 0 {
			sync.app.Logger().Warn("replica: files that were missing from the data folder are back from the replica", "files", len(came), "first", came[0])
		}
		if failed > 0 {
			sync.app.Logger().Warn("replica: couldn't bring files missing from the data folder back from the replica; trying again", "files", failed, "error", failure)
		}
		if len(came) > 0 || gone > 0 {
			sync.sending.lookSoon()
		}
	})
}

// bringOneBack brings a file back, unless no record names it any more; one
// whose content the place turns out not to hold is errReplicaContentUnread.
func (sync *replicaFileSync) bringOneBack(ctx context.Context, file scheduledBackupEntry) (bool, error) {
	if named, err := sync.named(ctx, file.Path); err != nil || !named {
		return false, err
	}
	for asked := 0; ; asked++ {
		if err := sync.placeHere(ctx); err != nil {
			return false, err
		}
		there, err := sync.readBack(ctx, file)
		if err == nil {
			break
		}
		if !errors.Is(err, errReplicaContentUnread) {
			return false, err
		}
		if err := sync.placeHere(ctx); err != nil {
			return false, err
		}
		if asked > 0 {
			sync.back.mu.Lock()
			defer sync.back.mu.Unlock()
			if sync.back.gone == nil {
				sync.back.gone = map[string]replicaContentGone{}
			}
			sync.back.gone[file.Path] = replicaContentGone{file.SHA256, there}
			sync.back.untold = append(sync.back.untold, file.Path)
			return false, err
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(replicaContentAskAgain):
		}
	}
	// Deleted meanwhile, its bytes had gone before these came.
	if named, err := sync.named(ctx, file.Path); err == nil && !named {
		return false, os.Remove(filepath.Join(sync.app.DataDir(), filepath.FromSlash(file.Path)))
	}
	return true, nil
}

// placeHere is an error unless the place shows, read now, that the replica
// there is this server's.
func (sync *replicaFileSync) placeHere(ctx context.Context) error {
	if owner, err := readReplicaOwner(sync.store); err != nil {
		return err
	} else if owner == nil {
		return errReplicaMissing
	}
	return sync.guard(ctx)
}

// readBack reads a file's content from the place into the data folder. there
// is whether any was, where it is errReplicaContentUnread.
func (sync *replicaFileSync) readBack(ctx context.Context, file scheduledBackupEntry) (there bool, err error) {
	content, err := sync.key.reader(sync.store, scheduledBackupBlobStorePath(sync.root, sync.key.blobName(file.SHA256)))
	if errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("%w: %w", errReplicaContentUnread, err)
	} else if damagedBackup(err) {
		return true, fmt.Errorf("%w: %w", errReplicaContentUnread, err)
	} else if err != nil {
		return true, err
	}
	defer content.Close()
	return true, putStoredFileBack(sync.app, file.Path, file.Bytes, func(output io.Writer) error {
		hash := sha256.New()
		bytes, err := io.Copy(io.MultiWriter(output, hash), readerUntil(ctx)(content))
		if damagedBackup(err) {
			return fmt.Errorf("%w: %w", errReplicaContentUnread, err)
		} else if err != nil {
			return err
		}
		if bytes != file.Bytes || hex.EncodeToString(hash.Sum(nil)) != file.SHA256 {
			return fmt.Errorf("%w: what is there isn't the file it was sent as", errReplicaContentUnread)
		}
		return nil
	})
}
