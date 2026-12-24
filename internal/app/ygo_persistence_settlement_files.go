package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"github.com/reearth/ygo/crdt"
)

// Text waiting to be saved that the memory kept for it has no room for, and
// text a stopping server couldn't save, is written to the data folder, one
// file for what one page had waiting, and saved from there in the page's
// turns: once the store answers again, or as the server next starts. The page
// is in error until then. Let go of instead, as the text of the page waiting
// longest was once more than the limit waited, it was lost with the tab of
// whoever wrote it, and the page said it was recovered.
//
// What can't be written there — the disk is full, most likely what keeps the
// store from saving too — goes on waiting in memory, past the limit: its room
// is closed and takes no more meanwhile, and held the same text before.
//
// The files hold what the database's own tables do, a page's words, so they
// lie as open as it does, readable by the server's user alone. They are in
// every copy of the data folder — a backup, the replica, the point an upgrade
// can go back to —, as the database in it lacks their text: whatever server
// opens the copy saves it. One its database has already, the server having
// ended between the save and the file's removal or the copy's database being
// the newer, changes nothing again (saveFile).

const (
	ygoUnsavedTextFolder = ".leafen-unsaved-text"
	ygoUnsavedTextFormat = 1
	ygoUnsavedTextSuffix = ".json"
	// What is still being written, which no copy holds (data_folder_unfinished.go).
	ygoUnsavedTextPartSuffix = ".tmp"
	// One that can't be read, set aside for a person to look at.
	ygoUnsavedTextUnreadableSuffix = ".unreadable"
)

// errYgoUnsavedTextUnreadable is a file that isn't there any more or doesn't
// read as one the server wrote.
var errYgoUnsavedTextUnreadable = errors.New("the page's text kept in the data folder can't be read")

// ygoUnsavedTextHead begins a file; the updates follow, each a JSON value.
type ygoUnsavedTextHead struct {
	Format int    `json:"format"`
	Room   string `json:"room"`
}

type ygoUnsavedTextUpdate struct {
	Update     []byte                `json:"update"`
	ActorID    string                `json:"actorId,omitempty"`
	Connection pageHistoryConnection `json:"connection,omitzero"`
	// Texts are the names of the texts it changed.
	Texts []string  `json:"texts,omitempty"`
	At    time.Time `json:"at,omitzero"`
	// Whole is attributedYgoUpdate's; one an earlier version kept says nothing.
	Whole bool `json:"whole,omitzero"`
}

func (owner *ygoPersistenceSettlementOwner) unsavedTextFolder() string {
	return filepath.Join(owner.app.DataDir(), ygoUnsavedTextFolder)
}

// fileOver writes the text of the pages waiting longest to the data folder
// while more waits in memory than the limit.
func (owner *ygoPersistenceSettlementOwner) fileOver() {
	// dropped error: what couldn't be written waits on in memory, and is logged (fileText)
	_ = owner.fileText(func() bool { return owner.pendingBytes > owner.maxPendingBytes })
}

// fileText writes waiting text to the data folder, the page waiting longest
// first, while more, asked with mu held, says so. What can't be written goes
// on waiting in memory and ends it.
func (owner *ygoPersistenceSettlementOwner) fileText(more func() bool) error {
	owner.fileMu.Lock()
	defer owner.fileMu.Unlock()
	for {
		owner.mu.Lock()
		room := ""
		if more() {
			room = owner.oldestPendingRoomLocked()
		}
		if room == "" {
			owner.mu.Unlock()
			return nil
		}
		settlement := owner.pendingRooms[room]
		updates := settlement.updates
		bytes := attributedYgoUpdatesBytes(updates)
		settlement.filing, settlement.updates = true, nil
		owner.pendingBytes -= bytes
		owner.mu.Unlock()

		name := ""
		err := guardedError(owner.app, "collaboration text kept in the data folder", func() (err error) {
			name, err = owner.writeUnsavedText(room, updates)
			return err
		})

		owner.mu.Lock()
		settlement.filing = false
		if err == nil {
			settlement.files = append(settlement.files, name)
		} else {
			arrived := settlement.updates
			settlement.updates = updates
			owner.pendingBytes += bytes - attributedYgoUpdatesBytes(arrived)
			owner.addPendingUpdatesLocked(settlement, arrived)
		}
		owner.mu.Unlock()
		if err != nil {
			owner.app.Logger().Error("leafen page text waiting to be saved couldn't be kept in the data folder, and waits in memory",
				"code", errorCodeYgoPersistence, "page", room, "bytes", bytes, "error", err)
			return err
		}
		owner.app.Logger().Warn("leafen page text waiting to be saved is kept in the data folder",
			"page", room, "bytes", bytes, "file", name)
	}
}

// writeUnsavedText writes a page's waiting text to a file of its own, whole
// or not at all, and gives its name. The names are in the order they were
// written in.
func (owner *ygoPersistenceSettlementOwner) writeUnsavedText(room string, updates []attributedYgoUpdate) (string, error) {
	folder := owner.unsavedTextFolder()
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", err
	}
	owner.filesWritten++
	name := fmt.Sprintf("%020d-%06d%s", time.Now().UnixNano(), owner.filesWritten, ygoUnsavedTextSuffix)
	path := filepath.Join(folder, name)
	part := path + ygoUnsavedTextPartSuffix
	file, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	buffered := bufio.NewWriter(file)
	encoder := json.NewEncoder(buffered)
	err = encoder.Encode(ygoUnsavedTextHead{Format: ygoUnsavedTextFormat, Room: room})
	for _, update := range updates {
		if err != nil {
			break
		}
		kept := ygoUnsavedTextUpdate{Update: update.update, ActorID: update.actorID, Connection: update.connection, At: update.at, Whole: update.whole}
		for _, change := range update.textChanges {
			kept.Texts = append(kept.Texts, change.Name)
		}
		err = encoder.Encode(kept)
	}
	if err = errors.Join(err, buffered.Flush(), file.Sync(), file.Close()); err == nil {
		err = os.Rename(part, path)
	}
	if err != nil {
		return "", errors.Join(err, os.Remove(part))
	}
	// With its folder not synced the text goes on waiting in memory as well;
	// the file changes nothing again at the next start.
	return name, syncDirectory(folder)
}

// readUnsavedTextHead reads whose text a file holds.
func readUnsavedTextHead(decoder *json.Decoder) (string, error) {
	head := ygoUnsavedTextHead{}
	if err := decoder.Decode(&head); err != nil {
		return "", errors.Join(errYgoUnsavedTextUnreadable, err)
	}
	if head.Format != ygoUnsavedTextFormat || head.Room == "" {
		return "", fmt.Errorf("%w: format %d", errYgoUnsavedTextUnreadable, head.Format)
	}
	return head.Room, nil
}

func readUnsavedText(path string) ([]attributedYgoUpdate, error) {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.Join(errYgoUnsavedTextUnreadable, err)
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	decoder := json.NewDecoder(bufio.NewReader(file))
	if _, err := readUnsavedTextHead(decoder); err != nil {
		return nil, err
	}
	updates := []attributedYgoUpdate{}
	for {
		kept := ygoUnsavedTextUpdate{}
		if err := decoder.Decode(&kept); errors.Is(err, io.EOF) {
			return updates, nil
		} else if err != nil {
			return nil, errors.Join(errYgoUnsavedTextUnreadable, err)
		}
		update := attributedYgoUpdate{update: kept.Update, actorID: kept.ActorID, connection: kept.Connection, at: kept.At, whole: kept.Whole}
		for _, name := range kept.Texts {
			update.textChanges = append(update.textChanges, crdt.TextChange{Name: name})
		}
		updates = append(updates, update)
	}
}

// saveFile saves the text a file holds, but what the page has already, and
// removes the file.
func (owner *ygoPersistenceSettlementOwner) saveFile(ctx context.Context, room, name string) error {
	path := filepath.Join(owner.unsavedTextFolder(), name)
	updates, err := readUnsavedText(path)
	if err != nil {
		return err
	}
	// dropped read: only tells text the page has already; unread, all of it is saved
	if doc, found, err := loadYgoDoc(owner.app, room); err == nil && found {
		updates = slices.DeleteFunc(updates, func(update attributedYgoUpdate) bool {
			held, err := crdt.DocContainsUpdateV1(doc, update.update)
			return err == nil && held
		})
	}
	if len(updates) > 0 {
		if err := owner.persistence.storeAttributedUpdateBatchDurably(ctx, room, updates); err != nil {
			return err
		}
	}
	owner.removeUnsavedText(name)
	return nil
}

// removeUnsavedText removes a file whose text is saved, or belongs nowhere.
func (owner *ygoPersistenceSettlementOwner) removeUnsavedText(name string) {
	if err := os.Remove(filepath.Join(owner.unsavedTextFolder(), name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		owner.app.Logger().Warn("leafen page text kept in the data folder wasn't removed once saved", "file", name, "error", err)
	}
}

// setUnsavedTextAside takes a file that can't be read out of those to save,
// said in the log: tried again and again, it kept its page from ever opening
// for editing.
func (owner *ygoPersistenceSettlementOwner) setUnsavedTextAside(room, name string, cause error) {
	path := filepath.Join(owner.unsavedTextFolder(), name)
	err := os.Rename(path, path+ygoUnsavedTextUnreadableSuffix)
	owner.app.Logger().Error("leafen page text waiting to be saved is lost: its file in the data folder can't be read",
		"code", errorCodeYgoPersistence, "page", room, "file", name, "error", errors.Join(cause, err))
}

// Resume has the text the server's last run left in the data folder saved:
// its pages are in error, their rooms closed, until it is.
func (owner *ygoPersistenceSettlementOwner) Resume() {
	folder := owner.unsavedTextFolder()
	entries, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		owner.app.Logger().Error("leafen page text kept in the data folder couldn't be read", "code", errorCodeYgoPersistence, "error", err)
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasSuffix(name, ygoUnsavedTextPartSuffix) {
			// Never whole: the server ended as it was written.
			owner.removeUnsavedText(name)
			continue
		}
		if !strings.HasSuffix(name, ygoUnsavedTextSuffix) {
			continue
		}
		room, err := func() (string, error) {
			file, err := os.Open(filepath.Join(folder, name))
			if err != nil {
				return "", err
			}
			defer file.Close()
			return readUnsavedTextHead(json.NewDecoder(file))
		}()
		if err != nil {
			owner.app.Logger().Error("leafen page text kept in the data folder couldn't be read", "code", errorCodeYgoPersistence, "file", name, "error", err)
			continue
		}
		owner.mu.Lock()
		settlement, _ := owner.failedRoomLocked(room)
		settlement.files = append(settlement.files, name)
		reference := settlement.diagnosticReference
		owner.mu.Unlock()
		owner.app.Logger().Warn("leafen page text kept in the data folder is being saved",
			"diagnosticReference", reference, "page", room, "file", name)
		owner.Start()
		owner.notify()
	}
}

// pageGone is whether a room's page is deleted for good, its text with it.
// Every room that saves here is named by its page, a database's page or one
// of its own (evaluateRoomAccessAs opens no other): apps' rooms and the
// messenger's canvases are other servers', which keep their own. A page in
// the trash, or in the 30 days after it was deleted for good, is there still.
func (owner *ygoPersistenceSettlementOwner) pageGone(ctx context.Context, room string) bool {
	there := true
	err := owner.app.DB().NewQuery(`SELECT EXISTS(SELECT 1 FROM {{leafen_pages}} WHERE [[id]] = {:room})`).
		WithContext(ctx).Bind(dbx.Params{"room": room}).Row(&there)
	// dropped read: unread, the page is taken to be there and its text waits on
	return err == nil && !there
}
