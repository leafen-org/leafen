package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A database page's property values are written the same way whoever asks:
// the Public API reads them from its request and MCP from its SQLite values,
// and both hand them to the row page planner inside the change, where the
// data source's current properties decide them.

// notionDatabaseRowPageProperties reads a request's property values as the
// Public API's property objects, against the row page or data source as it is
// inside the change.
type notionDatabaseRowPageProperties func(core.App, notionDatabaseRowPageAuthorization) (notionRequestProperties, error)

// writeNotionDatabaseRowPageValues writes a row page's property values as one
// content graph change; afterApply, when given, runs in its transaction and
// writes the row's own page alone (its look, archive, lock or style).
// asked, when given, is the request's own hash: a change mutationID took
// before for the same request is answered as taken, before the row is read
// again (its values are read over what they were written over only once).
// trashShown says its caller's reads name a relation's rows in the trash, as
// MCP's do and the Public API's don't (TrashedRelationsShown).
func writeNotionDatabaseRowPageValues(
	ctx context.Context,
	ygo *pocketBaseYgoPersistence,
	identity notionOAuthBearerIdentity,
	authority databaseRowPageAuthority,
	mutationID, asked string, trashShown bool,
	properties notionDatabaseRowPageProperties,
	afterApply func(core.App) error,
) error {
	// The sub-pages hanging on the cells it writes follow them, as a
	// person's or an integration's write leaves them (fieldAnchorsKept).
	cells := []pageFieldAnchor{}
	var resolved func(core.App, pageAuthorization, *crdt.Doc) (string, error)
	if asked != "" {
		resolved = func(core.App, pageAuthorization, *crdt.Doc) (string, error) { return asked, nil }
	}
	_, err := ygo.applyContentGraphMutationContext(
		ctx, identity.PrincipalID, authority.ContainerPageID,
		graphMutationInput{MutationID: mutationID},
		contentGraphMutationHooks{
			ResolveRequestHash: resolved,
			Authorize: func(txApp core.App) (pageAuthorization, error) {
				current, err := authorizeNotionDatabaseRowPageCurrent(
					txApp, identity, authority.RowID, permissionWorkspaceWrite,
				)
				if err != nil || current.Authority.ContainerPageID != authority.ContainerPageID {
					return pageAuthorization{}, err
				}
				return current.Page, nil
			},
			Prepare: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) (contentGraphMutationPreparation, error) {
				current, err := authorizeNotionDatabaseRowPageCurrent(
					txApp, identity, authority.RowID, permissionWorkspaceWrite,
				)
				if err != nil || current.Authority.ContainerPageID != authority.ContainerPageID {
					return contentGraphMutationPreparation{}, err
				}
				requested, err := properties(txApp, current)
				if err != nil {
					return contentGraphMutationPreparation{}, err
				}
				// Properties that name no value to write (a formula's, a
				// created time's) end the change; the caller writes the rest.
				if requested.count() == 0 {
					return contentGraphMutationPreparation{}, errNotionDatabaseRowPageValuesKept
				}
				values, optionOperations, err := planNotionDatabaseRowPageRequestValues(
					txApp, current, requested, false,
				)
				if err != nil {
					return contentGraphMutationPreparation{}, err
				}
				if len(values) == 0 {
					return contentGraphMutationPreparation{}, errNotionDatabaseRowPageProjectionInvalid
				}
				row := graphOperation{
					Kind: graphOperationKindUpsertRow,
					Row: &graphDatabaseRow{
						ID:              current.Authority.RowID,
						DataSourceID:    current.Authority.DataSourceID,
						SubitemParentID: optionalDatabaseRowParent(current.Authority.SubitemParentID),
						Position:        current.Authority.Position, Values: values,
					},
				}
				cells = rowCellFieldAnchors([]graphOperation{row})
				return contentGraphMutationPreparation{Operations: append(optionOperations, row)}, nil
			},
			// Its steps settle the sub-pages on the cells it writes, pages of
			// their own, and write the row's own page, which a read of the row
			// takes in: the change says the row (StepsKeepGraph).
			StepsKeepGraph:        true,
			TrashedRelationsShown: trashShown,
			AfterApply: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) error {
				if err := settleFieldAnchoredPages(
					txApp, identity.PrincipalID, mutationID+":cells", cells, fieldAnchorsKept(txApp),
				); err != nil || afterApply == nil {
					return err
				}
				return afterApply(txApp)
			},
		},
	)
	return err
}
