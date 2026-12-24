package app

import (
	"context"
	"math"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The pages of a notion-create-pages call under a page, or at the top of a
// workspace or a teamspace: made whole, or none of them. A few are made in
// one transaction. More than one short write makes go in steps, out of
// sight, and are shown together at the end (page_creation_unseen.go), so
// that everyone else's saves go between them.

// mcpPagesToMake is what a call's pages are made of, read and checked.
type mcpPagesToMake struct {
	authority     mcpAuthority
	parent        pageAuthorization
	definitions   []notionMCPCreatePageDefinition
	admissions    []pageCreationAdmissionInput
	bodies        [][]newRowPageBlock
	presentations []*notionPagePresentationRequest
	// seed tells the call apart, and keyed that it may be sent again with it.
	seed  string
	keyed bool
}

// mcpPageSteps sizes a call's steps by what its pages hold (weight).
var mcpPageSteps = writeSteps{first: 80, least: 16}

// weight is what making the page at index takes, about, in its body's
// blocks: the page itself as much as some eight of them.
func (pages mcpPagesToMake) weight(index int) int {
	return 8 + len(pages.bodies[index])
}

// step is the end of the step that starts with the page at from.
func (pages mcpPagesToMake) step(from int) (to, weight int) {
	room := mcpPageSteps.next(math.MaxInt)
	for to = from; to < len(pages.admissions); to++ {
		more := pages.weight(to)
		if to > from && weight+more > room {
			break
		}
		weight += more
	}
	return to, weight
}

// make makes the call's pages and answers with them.
func (pages mcpPagesToMake) make(ctx context.Context, app core.App) ([]notionMCPCreatedPage, error) {
	if pages.keyed {
		done, err := unseenPagesOf(app).alone(ctx, pages.seed)
		if err != nil {
			return nil, err
		}
		defer done()
	}
	made := make([]notionMCPCreatedPage, 0, len(pages.admissions))
	if to, weight := pages.step(0); to == len(pages.admissions) || app.IsTransactional() {
		// A commit that failed is asked about by the pages' request IDs (transaction_outcome.go).
		began := time.Now()
		if err := onceMoreWhenUnsure(func() error {
			return app.RunInTransaction(func(txApp core.App) error {
				began = time.Now()
				defer namePageHistoryConnection(txApp, ctx)()
				made = made[:0]
				_, err := pages.makeStep(ctx, txApp, 0, len(pages.admissions), &made, false)
				return err
			})
		}); err != nil {
			return nil, err
		}
		mcpPageSteps.took(weight, time.Since(began))
		return made, nil
	}
	unseen, unseenApp := []string{}, unseenWriteApp(app)
	err := func() error {
		for from := 0; from < len(pages.admissions); {
			to, weight := pages.step(from)
			stepIDs, before, began := []string(nil), len(made), time.Now()
			done := writeInBulk(ctx)
			err := onceMoreWhenUnsure(func() error {
				return unseenApp.RunInTransaction(func(txApp core.App) (err error) {
					began = time.Now()
					defer namePageHistoryConnection(txApp, ctx)()
					made = made[:before]
					stepIDs, err = pages.makeStep(ctx, txApp, from, to, &made, true)
					return err
				})
			})
			done()
			if err != nil {
				return err
			}
			mcpPageSteps.took(weight, time.Since(began))
			unseen, from = append(unseen, stepIDs...), to
		}
		if len(unseen) == 0 {
			return nil // all made before, by the call this one is again
		}
		done := writeInBulk(ctx)
		defer done()
		return onceMoreWhenUnsure(func() error {
			return app.RunInTransaction(func(txApp core.App) error {
				// Asked again after a commit that failed though it was kept, they are shown.
				if page, err := txApp.FindRecordById(pagesCollection, unseen[0]); err != nil || !page.GetBool("notion_import_staging") {
					return err
				}
				defer namePageHistoryConnection(txApp, ctx)()
				return pages.show(ctx, txApp, made, unseen)
			})
		})
	}()
	if err != nil {
		// None is shown; what a stopping server can't take away now it does as it starts again.
		if left := removeUnseenPages(context.WithoutCancel(ctx), unseenApp, unseen); left != nil {
			app.Logger().Warn("leafen pages left unseen not removed", "pages", len(unseen), "error", left)
		}
		return nil, err
	}
	return made, nil
}

// makeStep makes the pages from from until to, adding them to made, and
// answers with the IDs of those it made.
func (pages mcpPagesToMake) makeStep(
	ctx context.Context, txApp core.App, from, to int, made *[]notionMCPCreatedPage, unseen bool,
) ([]string, error) {
	now, pageIDs := time.Now().UTC().UnixMilli(), make([]string, 0, to-from)
	parentID := pages.admissions[from].ParentID
	for index := from; index < to; index++ {
		input := pages.admissions[index]
		input.Place.After, input.Unseen = mcpPageMadeBefore(*made), unseen
		// Their blocks go in the parent's body together, below.
		input.BodyBlockPlaced = parentID != ""
		response, status, err := admitPageCreationTransactionWithLock(txApp, pages.authority.PrincipalID, input, pageLockIgnored)
		if err != nil {
			return nil, err
		}
		if status != pageCreationApplied {
			return nil, &mcpPageCreationFailure{status: status}
		}
		if response.Duplicate && unseen {
			// Asked again after a commit that failed though it was kept, the
			// step's pages are there, to be shown with the rest.
			page, err := txApp.FindRecordById(pagesCollection, response.Page.ID)
			if err != nil {
				return nil, err
			}
			if page.GetBool("notion_import_staging") {
				pageIDs, response.Duplicate = append(pageIDs, page.Id), false
			}
		} else if !response.Duplicate {
			pageIDs = append(pageIDs, response.Page.ID)
			if len(pages.bodies[index]) > 0 {
				page, err := txApp.FindRecordById(pagesCollection, response.Page.ID)
				if err != nil {
					return nil, err
				}
				if err := writeNewPageBody(txApp, page, pages.authority.PrincipalID, pages.bodies[index], now); err != nil {
					return nil, err
				}
			}
			if !unseen {
				if err := pages.dress(ctx, txApp, index, response.Page.ID); err != nil {
					return nil, err
				}
			}
		}
		*made = append(*made, notionMCPCreatedPage{
			ID: response.Page.ID, URL: mcpPageURL(pages.authority, response.Page.ID), Duplicate: response.Duplicate,
			Properties: mcpCreatedUntitledLeftOut(mcpCreatedPageProperties(definitionProperties(pages.definitions, index))),
		})
	}
	if unseen {
		return pageIDs, nil
	}
	return pageIDs, placeMadeChildPageBlocks(
		txApp, pages.parent.Workspace.OwnerID, pages.parent.Workspace.WorkspaceID, parentID, pages.authority.PrincipalID, pageIDs,
	)
}

// show shows the pages made in steps, all of them at once.
func (pages mcpPagesToMake) show(ctx context.Context, txApp core.App, made []notionMCPCreatedPage, unseen []string) error {
	status, err := showUnseenPages(txApp, pages.authority.PrincipalID, pages.admissions[0], unseen)
	if err != nil {
		return err
	}
	if status != pageCreationApplied {
		return &mcpPageCreationFailure{status: status}
	}
	for index, page := range made {
		if page.Duplicate {
			continue
		}
		if err := pages.dress(ctx, txApp, index, page.ID); err != nil {
			return err
		}
	}
	return nil
}

// dress gives the page made at index its icon and cover, when it was given one.
func (pages mcpPagesToMake) dress(ctx context.Context, txApp core.App, index int, pageID string) error {
	if pages.presentations[index] == nil {
		return nil
	}
	return applyMCPPageMetadata(
		ctx, txApp, pages.authority.PrincipalID, pages.parent.Workspace.WorkspaceID, pageID, nil, *pages.presentations[index],
	)
}
