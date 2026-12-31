package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash"
	"io"
	"os"
	"path/filepath"
)

type workspaceImportArchiveChunkWriter struct {
	file        *os.File
	hasher      hash.Hash
	written     int64
	index       int
	chunkHashes []string
	pending     []workspaceImportStagedItem
}

func writeWorkspaceImportArchiveChunks(
	directory, jobID string,
	mapping *sql.DB,
) (storedWorkspaceImportSource, string, int, error) {
	storageKey := jobID + ".ndjson"
	finalPath := filepath.Join(directory, storageKey)
	temporaryPath := filepath.Join(directory, "."+storageKey+".tmp")
	if err := os.Remove(temporaryPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return storedWorkspaceImportSource{}, "", 0, workspaceImportStorageError(err)
	}
	file, err := os.OpenFile(temporaryPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return storedWorkspaceImportSource{}, "", 0, workspaceImportStorageError(err)
	}
	removeTemporary := true
	defer func() {
		if removeTemporary {
			_ = file.Close()
			_ = os.Remove(temporaryPath)
		}
	}()
	writer := &workspaceImportArchiveChunkWriter{file: file, hasher: sha256.New()}
	flushPending := func() error {
		if len(writer.pending) == 0 {
			return nil
		}
		return writer.flush(false)
	}
	// present says the archive holds entities of a kind; one not read keeps
	// its error in err, and nothing after it is written.
	present := func(kind string) bool {
		count, countErr := workspaceImportArchiveKindCount(mapping, kind)
		if countErr != nil && err == nil {
			err = countErr
		}
		return count > 0
	}
	title, pageItems, err := appendWorkspaceImportArchivePages(writer, mapping)
	if err == nil {
		err = ensureWorkspaceImportArchiveSourceLevels(mapping)
	}
	if err == nil {
		err = ensureWorkspaceImportArchiveRowPlaces(mapping)
	}
	if err == nil {
		operationsStarted := false
		var passes []workspaceImportArchiveTransformPass
		// The operations go in the order a prepared archive writes them, as
		// many levels as its databases nest.
		passes, err = workspaceImportArchiveTransformPassesOf(mapping)
		for _, pass := range passes {
			if !workspaceImportArchiveLeveledKind(pass.kind) && pass.kind != workspaceExportItemBlock &&
				pass.kind != workspaceExportItemRowPageBlock {
				continue
			}
			if !present(pass.kind) {
				if err != nil {
					break
				}
				continue
			}
			if !operationsStarted {
				err = flushPending()
				if err != nil {
					break
				}
				operationsStarted = true
			}
			err = appendWorkspaceImportArchiveOperations(writer, mapping, pass)
			if err != nil {
				break
			}
		}
	}
	if err == nil && present(workspaceExportItemTemplate) {
		if err = flushPending(); err == nil {
			err = appendWorkspaceImportArchiveTemplates(writer, mapping)
		}
	}
	if err == nil && present(workspaceExportItemComment) {
		if err = flushPending(); err == nil {
			err = appendWorkspaceImportArchiveComments(writer, mapping)
		}
	}
	if err == nil && present(workspaceExportItemBlockTrash) {
		if err = flushPending(); err == nil {
			err = appendWorkspaceImportArchiveBlockTrash(writer, mapping)
		}
	}
	if err == nil && present(workspaceExportItemRowBlockTrash) {
		if err = flushPending(); err == nil {
			err = appendWorkspaceImportArchiveRowBlocks(writer, mapping, workspaceExportItemRowBlockTrash)
		}
	}
	if err == nil && present(workspaceExportItemCustomEmoji) {
		if err = flushPending(); err == nil {
			err = appendWorkspaceImportArchiveCustomEmojis(writer, mapping)
		}
	}
	if err == nil && present(workspaceExportItemDatabaseAutomation) {
		if err = flushPending(); err == nil {
			err = appendWorkspaceImportArchiveAutomations(writer, mapping)
		}
	}
	if err == nil && present(workspaceExportItemTeamspace) {
		if err = flushPending(); err == nil {
			err = appendWorkspaceImportArchiveTeamspaces(writer, mapping)
		}
	}
	if err == nil {
		err = validateWorkspaceImportArchiveReferences(mapping)
	}
	operations := 0
	if err == nil {
		operations, err = workspaceImportArchiveOperationCount(mapping)
	}
	if err == nil {
		err = writer.finish()
	}
	if err != nil {
		return storedWorkspaceImportSource{}, "", 0, err
	}
	if err := errors.Join(file.Sync(), file.Close()); err != nil {
		return storedWorkspaceImportSource{}, "", 0, workspaceImportStorageError(err)
	}
	if err := os.Rename(temporaryPath, finalPath); err != nil {
		return storedWorkspaceImportSource{}, "", 0, workspaceImportStorageError(err)
	}
	removeTemporary = false
	if err := syncDirectory(directory); err != nil {
		_ = os.Remove(finalPath)
		return storedWorkspaceImportSource{}, "", 0, workspaceImportStorageError(err)
	}
	encodedHashes, err := json.Marshal(writer.chunkHashes)
	if err != nil {
		_ = os.Remove(finalPath)
		return storedWorkspaceImportSource{}, "", 0, err
	}
	return storedWorkspaceImportSource{
		JobID: jobID, SchemaVersion: 3, Format: workspaceImportFormatNativeArchiveV2,
		StorageKey: storageKey, SHA256: hex.EncodeToString(writer.hasher.Sum(nil)),
		SourceBytes: writer.written, ChunkCount: writer.index,
		ChunkHashesJSON: string(encodedHashes),
	}, title, pageItems + operations, nil
}

// append puts an item in the chunk being filled, or begins the next where
// it is full. What a chunk's bytes don't hold goes in one of its own, with
// the table or view it can't come in without: a row whose texts came to
// more than a chunk's bytes was refused, and the whole archive with it, which
// the server that exported it had called complete.
func (w *workspaceImportArchiveChunkWriter) append(item workspaceImportStagedItem) error {
	limit := min(workspaceImportStagedRecordsPerChunk, workspaceImportMutationTurnItems)
	pairedTableRow := workspaceImportArchiveTableParentAndFirstRow(w.pending, item)
	if len(w.pending) >= limit && !pairedTableRow {
		if err := w.flush(false); err != nil {
			return err
		}
	}
	candidate := append(append([]workspaceImportStagedItem{}, w.pending...), item)
	encoded, err := json.Marshal(workspaceImportStagedChunk{
		SchemaVersion: 3, Index: w.index, Items: candidate,
	})
	if err != nil {
		return err
	}
	if len(encoded)+1 > workspaceImportStagedChunkBytes {
		alone := len(w.pending)
		if pairedTableRow {
			alone--
		}
		if alone > 0 {
			kept := append([]workspaceImportStagedItem{}, w.pending[alone:]...)
			w.pending = w.pending[:alone]
			if err := w.flush(false); err != nil {
				return err
			}
			w.pending = kept
		}
	}
	w.pending = append(w.pending, item)
	return nil
}

func workspaceImportArchiveTableParentAndFirstRow(
	pending []workspaceImportStagedItem,
	item workspaceImportStagedItem,
) bool {
	if len(pending) > 0 && workspaceImportArchiveLinkedPair(pending[len(pending)-1].Operation, item.Operation) {
		return true
	}
	if len(pending) == 0 || item.Operation == nil || item.Operation.Block == nil ||
		item.Operation.Kind != graphOperationKindUpsertBlock ||
		item.Operation.Block.Type != graphBlockTypeTableRow || item.Operation.Block.ParentID == nil {
		return false
	}
	parent := pending[len(pending)-1].Operation
	return parent != nil && parent.Kind == graphOperationKindUpsertBlock && parent.Block != nil &&
		parent.Block.Type == graphBlockTypeTable && parent.Block.ID == *item.Operation.Block.ParentID
}

func (w *workspaceImportArchiveChunkWriter) flush(last bool) error {
	// A bundle with nothing in it, a moved workspace without pages, is one
	// empty last chunk; so is the end of one whose last entities were left
	// out.
	if len(w.pending) == 0 && !last {
		return workspaceImportInputError()
	}
	chunk := workspaceImportStagedChunk{
		SchemaVersion: 3, Index: w.index, Last: last, Items: w.pending,
	}
	encoded, err := json.Marshal(chunk)
	if err != nil {
		return workspaceImportInputError()
	}
	encoded = append(encoded, '\n')
	digest := sha256.Sum256(encoded)
	w.chunkHashes = append(w.chunkHashes, hex.EncodeToString(digest[:]))
	written, err := io.MultiWriter(w.file, w.hasher).Write(encoded)
	if err != nil || written != len(encoded) {
		return workspaceImportStorageError(err)
	}
	w.written += int64(written)
	w.index++
	w.pending = nil
	return nil
}

func (w *workspaceImportArchiveChunkWriter) finish() error {
	return w.flush(true)
}
