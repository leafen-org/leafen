package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A revert is undone as a connection's changes are: by a revert of the
// versions it made, so what anyone changed after it stays. It is named by
// the request that made it (undoes); undone again, the undoing is, and the
// changes are reverted anew — the ⌘Z and ⌘⇧Z after one. Its receipt says
// where the page's history stood as it began, which its hash carries, and
// where as it ended. A revert asked nothing and could not be undone, and ⌘Z
// after it took back what the person had done before it (2026-12-29).

// The kinds of a revert's receipt, by the prefix of its hash: a whole one,
// which the app's "한 일" reads as its run's changes taken back, one of some
// items alone, and the undoing of either.
const (
	// Both a restore and a revert keep the version they acted on: the prefix
	// marks a revert's (2026-11-06: reopened, an app's "한 일" offered the
	// undo again).
	pageHistoryRevertHashPrefix     = "revert:"
	pageHistoryRevertPartHashPrefix = "revert-part:"
	pageHistoryRevertUndoneSuffix   = "-undone:"
)

// pageHistoryRevertUndone is a revert being undone: the versions of its page
// after from and through to are what it made, those that are its maker's.
type pageHistoryRevertUndone struct {
	hash, actorID string
	from, to      int
	at            int64
}

// pageHistoryRevertRequestHash is what a revert's request asks, by its kind,
// with the revision it began at.
func pageHistoryRevertRequestHash(pageID, versionID string, input pageHistoryRevertRequest, undone *pageHistoryRevertUndone) string {
	value := fmt.Sprintf("page-history-revert\x00%s\x00%s\x00%d\x00%t\x00%d", pageID, versionID, input.BaseRevision, input.Connection, input.Through)
	prefix := pageHistoryRevertHashPrefix
	if len(input.Items) > 0 {
		prefix, value = pageHistoryRevertPartHashPrefix, value+"\x00"+strings.Join(input.Items, "\x00")
	}
	if undone != nil {
		value += "\x00undoes\x00" + input.Undoes
		kind, _, _ := strings.Cut(undone.hash, ":")
		if made, again := strings.CutSuffix(kind+":", pageHistoryRevertUndoneSuffix); again {
			prefix = made + ":"
		} else {
			prefix = kind + pageHistoryRevertUndoneSuffix
		}
	}
	digest := sha256.Sum256([]byte(value))
	return prefix + hex.EncodeToString(digest[:]) + "@" + strconv.Itoa(input.BaseRevision)
}

// pageHistoryRevertRequestDigest is the digest in a revert's hash.
func pageHistoryRevertRequestDigest(requestHash string) string {
	_, digest, _ := strings.Cut(requestHash, ":")
	return digest
}

// loadPageHistoryRevertUndone reads the revert a request undoes, by its
// maker's request that made it; nil when it undoes none.
func loadPageHistoryRevertUndone(
	app core.App, actorID, pageID, versionID string, input pageHistoryRevertRequest,
) (*pageHistoryRevertUndone, error) {
	if input.Undoes == "" {
		return nil, nil
	}
	receipt := struct {
		storedPageHistoryRestoreReceipt
		CreatedAt int64 `db:"created_at"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[actor_id]],[[page_id]],[[request_id]],[[request_hash]],[[restored_version_id]],[[revision]],[[created_at]]
		FROM {{leafen_page_history_restore_receipts}} WHERE [[actor_id]]={:actorId} AND [[request_id]]={:requestId}
	`).Bind(dbx.Params{"actorId": actorID, "requestId": input.Undoes}).One(&receipt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errPageHistoryRevertNotUndone
	}
	if err != nil {
		return nil, err
	}
	// One made before reverts could be undone doesn't say where it began, nor
	// is one whose later steps aren't done (pageHistoryRevertUnfinished) whole.
	_, began, told := strings.Cut(receipt.RequestHash, "@")
	from, err := strconv.Atoi(began)
	if !told || err != nil || strings.HasPrefix(receipt.RequestHash, pageHistoryRevertUnfinishedPrefix) ||
		receipt.PageID != pageID || receipt.RestoredVersionID != versionID {
		return nil, errPageHistoryRevertNotUndone
	}
	return &pageHistoryRevertUndone{
		hash: receipt.RequestHash, actorID: actorID, from: from, to: receipt.Revision, at: receipt.CreatedAt,
	}, nil
}

// picks are the versions the revert made.
func (undone *pageHistoryRevertUndone) picks() pageHistoryRevertPicked {
	return pageHistoryRevertPicked{
		from: undone.from + 1,
		here: func(version storedPageHistoryVersion) bool {
			return version.VersionCursor > undone.from && version.VersionCursor <= undone.to && version.ActorID == undone.actorID
		},
		with: func(version storedPageHistoryVersion) bool {
			return version.ActorID == undone.actorID && version.CreatedAt <= undone.at
		},
	}
}

// pageHistoryVersionRevertedBy says whether the person took back the changes
// from that version on: by a revert's receipt, no later one of its undoing.
func pageHistoryVersionRevertedBy(app core.App, actorID, pageID, versionID string) bool {
	var hash string
	err := app.DB().NewQuery(`SELECT [[request_hash]] FROM {{leafen_page_history_restore_receipts}}
		WHERE [[page_id]] = {:page} AND [[actor_id]] = {:actor} AND [[restored_version_id]] = {:version}
			AND ([[request_hash]] LIKE {:revert} OR [[request_hash]] LIKE {:undone})
		ORDER BY [[created_at]] DESC, [[revision]] DESC LIMIT 1`).
		Bind(dbx.Params{"page": pageID, "actor": actorID, "version": versionID, "revert": pageHistoryRevertHashPrefix + "%",
			"undone": strings.TrimSuffix(pageHistoryRevertHashPrefix, ":") + pageHistoryRevertUndoneSuffix + "%"}).Row(&hash)
	return err == nil && strings.HasPrefix(hash, pageHistoryRevertHashPrefix) // dropped read: shown in an app run's history only; unread, the version isn't marked reverted
}

// storePageHistoryRevertReceipt keeps a revert's receipt at the history's
// frontier after it, so the same request again answers as it did, and the
// app's "한 일" says the person took that version's changes back
// (pageHistoryVersionRevertedBy). A revert of a page's only version, which
// leaves the page as it is, keeps one too. Its page's change keeps it
// unfinished (pageHistoryRevertUnfinished) until the steps after it are done.
func storePageHistoryRevertReceipt(
	app core.App, actorID, workspaceID, pageID, versionID, requestID, requestHash string, revision int,
) error {
	_, err := app.DB().Insert("leafen_page_history_restore_receipts", dbx.Params{
		"actor_id": actorID, "workspace_id": workspaceID,
		"page_id": pageID, "request_id": requestID,
		"request_hash": requestHash, "restored_version_id": versionID,
		"revision": revision, "created_at": time.Now().UTC().UnixMilli(),
	}).Execute()
	return err
}

// settlePageHistoryRevertReceipt finishes a revert's receipt once its last
// step is done, at the frontier its changes reached and that moment, after
// the receipt, so the same request again answers as the first did.
func settlePageHistoryRevertReceipt(app core.App, actorID, pageID, requestID, requestHash string) (int, error) {
	revision, err := pageHistorySnapshotFrontier(app, pageID)
	if err != nil {
		return 0, err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_page_history_restore_receipts}}
		SET [[revision]]={:revision}, [[request_hash]]={:hash}, [[created_at]]={:at}
		WHERE [[actor_id]]={:actor} AND [[request_id]]={:request} AND [[page_id]]={:page}`).
		Bind(dbx.Params{"revision": revision, "hash": requestHash, "at": time.Now().UTC().UnixMilli(),
			"actor": actorID, "request": requestID, "page": pageID}).Execute()
	return revision, err
}
