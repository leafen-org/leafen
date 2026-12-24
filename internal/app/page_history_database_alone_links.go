package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A database restored alone (page_history_database_alone_restore.go) leaves
// its page's blocks as they are, its own among them. One that owned a source
// at the version which moved since to another database, its tabs with it,
// shows nothing of the source now, so the source's tabs of then had nowhere
// to come back to: a page's restore writes the block of then, which links the
// source through the database owning it now (page_history_source_owners.go).
// Alone, the database's block takes that link and nothing else of then; its
// tabs come back with its views, as they do where the move left them behind.

// linkPageHistoryMovedSources links, in the database restored alone, the
// sources it owned at the version that another database owns now.
func (p *pocketBaseYgoPersistence) linkPageHistoryMovedSources(
	ctx context.Context, actorID, pageID, requestID, databaseID, owner string, state pageHistoryMaterializedState,
) error {
	then, err := structuralMetadata(state.Structural)
	if err != nil {
		return err
	}
	was, held := pageHistoryDatabaseContent(then[databaseID])
	if !held || was.LinkedDatabaseSource {
		return nil
	}
	digest := sha256.Sum256([]byte(strings.Join([]string{pageID, databaseID, requestID}, "\x00")))
	id := "page-history-restore-links:" + hex.EncodeToString(digest[:])[:40]
	link := func(app core.App, doc *crdt.Doc) (*graphBlock, error) {
		now, err := structuralMetadata(doc)
		if err != nil {
			return nil, err
		}
		is, stands := pageHistoryDatabaseContent(now[databaseID])
		if !stands || is.LinkedDatabaseSource {
			return nil, nil
		}
		owners, err := pageHistorySourceOwnersNow(app, was.ownDataSourceIDs(), nil)
		if err != nil {
			return nil, err
		}
		own, linked := is.ownDataSourceIDs(), slices.Clone(is.LinkedMembers)
		for _, sourceID := range was.ownDataSourceIDs() {
			holder := owners[sourceID]
			if holder == "" || holder == databaseID || slices.Contains(own, sourceID) ||
				slices.ContainsFunc(linked, func(member databaseContainerLinkedMember) bool { return member.DataSourceID == sourceID }) {
				continue
			}
			linked = append(linked, databaseContainerLinkedMember{DataSourceID: sourceID, SourceContainerID: holder})
		}
		if len(linked) == len(is.LinkedMembers) {
			return nil, nil
		}
		return notionDataSourceMoveBlock(
			app, now[databaseID], databaseID, pageID, owner, withDatabaseContainerMembers(now[databaseID].Content, own, linked),
		)
	}
	// Read first, as most restores have nothing to link.
	doc, found, err := loadYgoStructuralDoc(p.app, pageID)
	if err != nil || !found {
		return err
	}
	if block, err := link(p.app, doc); err != nil || block == nil {
		return err
	}
	_, err = p.applyContentGraphMutationContext(ctx, actorID, pageID, graphMutationInput{MutationID: id}, contentGraphMutationHooks{
		StoredBlocks: true,
		ResolveRequestHash: func(core.App, pageAuthorization, *crdt.Doc) (string, error) {
			return hex.EncodeToString(digest[:]), nil
		},
		Prepare: func(txApp core.App, _ pageAuthorization, doc *crdt.Doc) (contentGraphMutationPreparation, error) {
			block, err := link(txApp, doc)
			if err != nil || block == nil {
				return contentGraphMutationPreparation{Deferred: block == nil}, err
			}
			return contentGraphMutationPreparation{Operations: []graphOperation{{Kind: graphOperationKindUpsertBlock, Block: block}}}, nil
		},
	})
	return err
}
