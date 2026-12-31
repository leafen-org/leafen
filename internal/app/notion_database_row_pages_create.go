package app

import (
	"context"
	"sort"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// The row pages one request makes in a data source are one content graph
// change: all of them, at the source's end in their order, or none. Made a
// change each, a server killed part way through a call of many kept the
// first of them and sent no answer (2026-11-29: 10 and 25 of an agent's 60
// rows), and the agent, sending the call again, made those twice. Each row's
// values are read inside the change as the row alone's are, the options the
// rows before it add counted as the property's own, so rows naming the same
// new option make it once, as made one after another they did. The rows
// share one created time, the first's, as the rows one call of Notion's
// makes do (seen 2026-11-17 in two calls, of three and four pages: one
// createdTime for all, read back newest first with those of the call in the
// order of their IDs, in rows and view mode alike — databaseNaturalOrder).
// Each takes a time of its own as it is made (nextDatabaseRowMadeOrder), so the
// change gives them the first's before it is told of: given after it, a
// table open on them showed them last first until reloaded.

// notionDatabaseRowPageCreation is a new row page in a data source: its
// values, from a template when one applies and then the request, its icon
// and cover, and its body.
type notionDatabaseRowPageCreation struct {
	Parent       notionDatabaseRowPageAuthorization
	RowID        string
	MutationID   string
	Template     notionPageTemplateRequest
	Content      notionPageCreateContentPlan
	Presentation notionPagePresentationRequest
	Properties   notionDatabaseRowPageProperties
	// InTrash is an item made in a data source in the trash, or under a
	// page in it: in the trash with it, as Notion makes one (seen
	// 2026-11-11).
	InTrash bool
}

// createNotionDatabaseRowPage makes a row page at the end of its data source
// as one content graph change, with the options its values add, and says
// whether it was made (createNotionDatabaseRowPages).
func createNotionDatabaseRowPage(
	ctx context.Context,
	ygo *pocketBaseYgoPersistence,
	creation notionDatabaseRowPageCreation,
) (bool, error) {
	return createNotionDatabaseRowPages(ctx, ygo, creation.MutationID, []notionDatabaseRowPageCreation{creation})
}

// notionDatabaseRowPageMaking is a row's template as one change makes it:
// the page a template_id names or the data source's template applied, and
// the one use that gives its values and its body their value.
type notionDatabaseRowPageMaking struct {
	source             notionPageTemplateSource
	fromPage           bool
	dataSourceTemplate bool
	applied            *storedDatabaseToolbarTemplate
	use                databaseTemplateUse
}

// createNotionDatabaseRowPages makes row pages of one data source, all of
// one parent, as one content graph change, and says whether it was made:
// what follows the change (a wiki's links, a template page's body) can fail
// once the rows are there.
func createNotionDatabaseRowPages(
	ctx context.Context,
	ygo *pocketBaseYgoPersistence,
	mutationID string,
	creations []notionDatabaseRowPageCreation,
) (bool, error) {
	if len(creations) == 0 {
		return false, nil
	}
	parent, inTrash := creations[0].Parent, creations[0].InTrash
	makings, rowIDs := make([]notionDatabaseRowPageMaking, len(creations)), make([]string, len(creations))
	for index, creation := range creations {
		rowIDs[index] = creation.RowID
		// A template_id naming another page the connection reaches makes that
		// page the template (notion_page_template_copy.go).
		source, fromPage, err := notionPageCreateTemplateSource(ygo.app, parent, creation.Template)
		if err != nil {
			return false, err
		}
		makings[index] = notionDatabaseRowPageMaking{
			source: source, fromPage: fromPage, dataSourceTemplate: creation.Template.applies() && !fromPage,
		}
	}
	_, err := ygo.applyContentGraphMutationContext(
		ctx, parent.Identity.PrincipalID, parent.Container.PageID,
		graphMutationInput{MutationID: mutationID},
		contentGraphMutationHooks{
			AllowTrashedPage: inTrash,
			Authorize: func(txApp core.App) (pageAuthorization, error) {
				current, err := authorizeNotionDataSourceItemParentReach(
					txApp, parent.Identity, parent.Container.DataSource, inTrash,
				)
				if err != nil || current.Container.PageID != parent.Container.PageID {
					return pageAuthorization{}, err
				}
				return current.Page, nil
			},
			Prepare: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) (contentGraphMutationPreparation, error) {
				current, err := authorizeNotionDataSourceItemParentReach(
					txApp, parent.Identity, parent.Container.DataSource, inTrash,
				)
				if err != nil || current.Container.PageID != parent.Container.PageID {
					return contentGraphMutationPreparation{}, err
				}
				// The pages go after the database's last, in their order, as
				// ones added in its table do.
				position, err := databaseRowPositionAtEnd(
					txApp, current.Page.Workspace.OwnerID, current.Container.PageID, current.Container.DataSource,
				)
				if err != nil {
					return contentGraphMutationPreparation{}, err
				}
				options := databaseRowPagesOptions{configs: map[string]string{}, planned: map[string]graphOperation{}}
				rows := make([]graphOperation, 0, len(creations))
				for index, creation := range creations {
					if index > 0 {
						if position, err = databasePositionAfter(position); err != nil {
							return contentGraphMutationPreparation{}, err
						}
					}
					values, err := makings[index].values(txApp, current, creation, &options)
					if err != nil {
						return contentGraphMutationPreparation{}, err
					}
					rows = append(rows, graphOperation{
						Kind: graphOperationKindUpsertRow,
						Row: &graphDatabaseRow{
							ID: creation.RowID, DataSourceID: current.Container.DataSource,
							Position: position, Values: values,
						},
					})
				}
				// The options the values add come with them, as Notion adds them.
				return contentGraphMutationPreparation{Operations: append(options.operations(), rows...)}, nil
			},
			// Its steps note the mentions to tell of and give each new row's
			// own page its look, which a read of the row takes in, its body
			// and its history, that page's own: its change says the rows
			// (StepsKeepGraph).
			StepsKeepGraph: true,
			AfterApply: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) error {
				for index, creation := range creations {
					if err := makings[index].afterApply(txApp, creation); err != nil {
						return err
					}
				}
				// They share its time, so the screens its change tells of them
				// read them in the order a reload reads them.
				return shareDatabaseRowsCreatedTime(txApp, rowIDs)
			},
		},
	)
	if err != nil {
		return false, err
	}
	// A page made in a wiki sits in the body of the wiki's page at its end,
	// as one a person adds to the wiki's view does (wiki_page_links.go), and
	// as Notion's API makes one (notion_page_body_wiki_items.go).
	if err := ygo.keepWikiPageLinks(ctx, parent.Identity.PrincipalID, rowIDs); err != nil {
		ygo.app.Logger().Warn("leafen wiki page link not kept", "pages", len(rowIDs), "error", err)
	}
	// A template page's body follows once its page is there.
	for index, creation := range creations {
		if !makings[index].fromPage {
			continue
		}
		if err := copyNotionPageTemplateBody(ctx, ygo.app, parent.Identity.PrincipalID, makings[index].source, creation.RowID); err != nil {
			return true, err
		}
	}
	return true, nil
}

// databaseRowPagesOptions are the options the rows of one change add: each
// property's settings as the rows so far left them, and its one operation.
type databaseRowPagesOptions struct {
	configs map[string]string
	planned map[string]graphOperation
}

// add takes a row's operations on the properties as the settings the rows
// after it read.
func (options *databaseRowPagesOptions) add(operations []graphOperation) {
	for _, operation := range operations {
		if operation.Property == nil {
			continue
		}
		options.configs[operation.Property.ID] = string(operation.Property.Config)
		options.planned[operation.Property.ID] = operation
	}
}

// operations are the change's operations on the properties, one each, in
// their IDs' order.
func (options databaseRowPagesOptions) operations() []graphOperation {
	ids := make([]string, 0, len(options.planned))
	for id := range options.planned {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	operations := make([]graphOperation, 0, len(ids))
	for _, id := range ids {
		operations = append(operations, options.planned[id])
	}
	return operations
}

// values are a new row's values inside its change: a template's first, the
// request's properties replacing them, read over the options the rows before
// it add.
func (making *notionDatabaseRowPageMaking) values(
	txApp core.App, current notionDatabaseRowPageAuthorization, creation notionDatabaseRowPageCreation, options *databaseRowPagesOptions,
) (map[string]graphRowValue, error) {
	values := map[string]graphRowValue{}
	making.applied = nil
	var err error
	if making.fromPage {
		if values, err = notionPageTemplateRowValues(
			txApp, creation.Parent.Identity.PrincipalID, making.source, current.Container.DataSource,
		); err != nil {
			return nil, err
		}
	}
	if making.dataSourceTemplate {
		stored, authority, err := notionPageCreateTemplate(txApp, current, creation.Template)
		if err != nil {
			return nil, err
		}
		if making.use, err = newDatabaseTemplateUse(txApp, creation.Parent.Identity.PrincipalID, notionTemplateZone(creation.Parent.Identity, creation.Template.Timezone)); err != nil {
			return nil, err
		}
		if values, _, err = databaseToolbarTemplateRowValues(txApp, authority, stored, making.use); err != nil {
			return nil, refusedUnlessStorage(errDatabaseRowPageConflict, err)
		}
		making.applied = &stored
	}
	properties, err := creation.Properties(txApp, current)
	if err != nil {
		return nil, err
	}
	requested, optionOperations, err := planNotionDatabaseRowPageRequestValuesOver(
		txApp, current, properties, !making.dataSourceTemplate, options.configs,
	)
	if err != nil {
		return nil, err
	}
	options.add(optionOperations)
	for propertyID, value := range requested {
		values[propertyID] = value
	}
	return values, nil
}

// afterApply gives a new row's own page, once its change applied, its look,
// its template's body, the body written with it and its history.
func (making *notionDatabaseRowPageMaking) afterApply(txApp core.App, creation notionDatabaseRowPageCreation) error {
	parent, rowID := creation.Parent, creation.RowID
	if !making.dataSourceTemplate {
		if err := expectPagePersonMentions(txApp, rowID, time.Now().UTC().UnixMilli()); err != nil {
			return err
		}
	}
	if making.applied != nil {
		if err := applyDatabaseToolbarTemplateRowPresentation(txApp, *making.applied, rowID); err != nil {
			return refusedUnlessStorage(errDatabaseRowPageConflict, err)
		}
	}
	// The request's own icon and cover replace the template page's.
	if err := applyNotionPageTemplateRowLook(txApp, parent.Identity.PrincipalID, making.source, rowID); err != nil {
		return err
	}
	if err := applyNotionDatabaseRowPagePresentation(
		txApp, rowID, parent.Container.WorkspaceID, parent.Container.PageID,
		parent.Identity.PrincipalID, creation.Presentation,
	); err != nil {
		return err
	}
	// A template the Public API or MCP applies takes its synced block
	// originals as new ones, as Notion's (seen 2026-11-14).
	if making.applied != nil {
		if err := applyDatabaseToolbarTemplateRowBody(
			txApp, *making.applied, rowID, parent.Container.WorkspaceID, making.use, rowPageBodySyncedNew,
		); err != nil {
			return err
		}
	}
	// A body written after the row is checked as the row is made, its
	// values, icon and cover passed (checkDeferred).
	if err := creation.Content.checkDeferred(txApp, parent.Identity, rowID); err != nil {
		return err
	}
	if len(creation.Content.Operations) > 0 || creation.Content.ContentRefused != nil {
		current, err := authorizeNotionDatabaseRowPageCurrent(
			txApp, parent.Identity, rowID, permissionWorkspaceWrite,
		)
		if err != nil {
			return err
		}
		if err := applyNotionDatabaseRowPageCreateContent(
			txApp, current, creation.Content, parent.Identity.PrincipalID,
		); err != nil {
			return err
		}
	}
	// A database page made through a connection starts its history naming
	// it, as a page made so does (ensureCreatedPageHistoryBaseline), so its
	// first version and its menus' last edit say who made it.
	return ensurePageHistoryBaselineAs(txApp, rowID, pageHistoryConnectionOf(txApp))
}

// shareDatabaseRowsCreatedTime gives rows the first's place among the rows
// made (database_row_made_order.go); their pages say they were made at once.
func shareDatabaseRowsCreatedTime(app core.App, rowIDs []string) error {
	if len(rowIDs) < 2 {
		return nil
	}
	ids := make([]any, 0, len(rowIDs)-1)
	for _, id := range rowIDs[1:] {
		ids = append(ids, id)
	}
	return app.RunInTransaction(func(txApp core.App) error {
		var created, made int64
		if err := txApp.DB().NewQuery(`
			SELECT [[row]].[[created]], [[page]].[[created]] FROM {{leafen_database_rows}} AS [[row]]
			JOIN {{leafen_database_row_pages}} AS [[page]] ON [[page]].[[row_id]] = [[row]].[[id]] WHERE [[row]].[[id]] = {:id}
		`).Bind(dbx.Params{"id": rowIDs[0]}).Row(&created, &made); err != nil {
			return err
		}
		if _, err := txApp.DB().Update("leafen_database_rows", dbx.Params{"created": created}, dbx.In("id", ids...)).Execute(); err != nil {
			return err
		}
		_, err := txApp.DB().Update("leafen_database_row_pages", dbx.Params{"created": made}, dbx.In("row_id", ids...)).Execute()
		return err
	})
}
