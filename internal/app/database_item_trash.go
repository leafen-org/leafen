package app

import (
	"cmp"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whether a database item is in the trash is its page's life (page_life.go),
// stepped by the trash's one rule (pageInTrashSQL): the item is there itself
// — on its own, by its row's trash event; with its data source, in whichever
// way that went there (dataSourceInTrashSQL: kept in its database where it
// stands, with its database's block, or with its database deleted from its
// page); or, a template's page, with its template deleted — or under a page
// that is, the page holding its database among them. When it went there and
// who sent it are its life's too: of the page in the trash that holds it,
// itself where it is there itself (pageTrashedAtOrSourceSQL,
// pageTrashedByOrSourceSQL). Every read of an item asks it there: its own
// page's read and banner (readTrashedSourceRowPage), the refusal of its
// changes (its own read leaves out one whose source is in the trash, by the
// same source rule), the path above a page under it (markPagePathTrash), its
// mention (pageMentionTrashOf), the trash's actions on it, and the API's and
// agents' reads; a list counts the same rule in its own query.
//
// The item's own read asked instead a list of the workspace's sources in
// the trash (trashedDataSourcesCTE), and its row read a rule of its own that
// counted a database deleted from its page as out of the trash, so an item of
// such a database opened with no banner and took changes, while the page
// under it opened under the trash's banner (2026-11-30); an item of a
// database on a page under an item in the trash, which that list never
// reached, did too.

// trashedSourcePlace is where a page of a data source sits: its data source,
// the page holding that source's database, and their owner and workspace.
type trashedSourcePlace struct {
	OwnerID         string `db:"owner"`
	WorkspaceID     string `db:"workspace_id"`
	DataSourceID    string `db:"data_source_id"`
	ContainerPageID string `db:"page_id"`
}

// trashedSourceSent is when a database item went to the trash with its data
// source, in milliseconds, and who sent it there.
type trashedSourceSent struct {
	At int64
	By string
}

// readItemSourceTrash is when a database item went to the trash with its
// data source, and who sent it, as its life reads them: zero for one out of
// the trash, or in it only on its own. It is there with its source while its
// source is in the trash itself (dataSourceInTrashSQL), or the page holding
// its database is in the trash or under a page that is.
func readItemSourceTrash(app core.App, rowID string, place trashedSourcePlace) (trashedSourceSent, error) {
	life, withSource, err := itemTrashLifeWithSource(app, rowID, place)
	if err != nil || !withSource {
		return trashedSourceSent{}, err
	}
	sent := trashedSourceSent{}
	err = app.DB().NewQuery(`SELECT
			COALESCE(CAST(ROUND((julianday(NULLIF({:at}, '')) - 2440587.5) * 86400000) AS INTEGER), 0),
			COALESCE((SELECT `+pageTrashedByOrSourceSQL("[[root]]")+`
				FROM {{leafen_pages}} AS [[root]] WHERE [[root]].[[id]] = {:root}), '')`).
		Bind(dbx.Params{"at": life.TrashedAt, "root": life.TrashRootID}).Row(&sent.At, &sent.By)
	return sent, err
}

type dataSourceInTrashMemoKey struct{ sourceID string }

// itemTrashLifeWithSource is a database item's life with its trash, and
// whether it is there with its data source. Within a read scope the source is
// asked of once for all its items.
func itemTrashLifeWithSource(app core.App, rowID string, place trashedSourcePlace) (pageLife, bool, error) {
	life, err := readPageTrashLife(app, rowID)
	if err != nil || life.TrashRootID == "" {
		return life, false, err
	}
	withSource, err := remembered(app, dataSourceInTrashMemoKey{place.DataSourceID}, func() (bool, error) {
		in := false
		err := app.DB().NewQuery(`SELECT ` + dataSourceInTrashSQL("{:sourceId}")).
			Bind(dbx.Params{"sourceId": place.DataSourceID}).Row(&in)
		return in, err
	})
	if err == nil && !withSource && place.ContainerPageID != "" {
		withSource, err = pageInTrashPath(app, place.ContainerPageID)
	}
	return life, withSource, err
}

// trashedSourceContainer authorizes the person on the page holding the
// database of an item in the trash with its data source, which answers for
// the item, and says when the item went there with it and who sent it.
func trashedSourceContainer(
	app core.App, principalID, rowID string, place trashedSourcePlace, requirement permissionRequirement,
) (pageAuthorization, trashedSourceSent, error) {
	sent, err := readItemSourceTrash(app, rowID, place)
	if err != nil {
		return pageAuthorization{}, trashedSourceSent{}, err
	}
	if sent.At == 0 {
		return pageAuthorization{}, trashedSourceSent{}, errDatabaseRowPageNotFound
	}
	container, err := authorizeTrashedSourceContainer(app, principalID, place, requirement)
	if err != nil {
		return pageAuthorization{}, trashedSourceSent{}, err
	}
	return container, sent, nil
}

// authorizeTrashedSourceContainer authorizes the person on the page holding
// the database of an item known to be in the trash with its data source: the
// item sits there with its source (page_ancestry.go), so that page answers
// for it.
func authorizeTrashedSourceContainer(
	app core.App, principalID string, place trashedSourcePlace, requirement permissionRequirement,
) (pageAuthorization, error) {
	container, err := authorizePageBody(app, principalID, place.ContainerPageID, requirement)
	if isPermissionDenied(err) {
		return pageAuthorization{}, errDatabaseRowPageNotFound
	}
	if err != nil {
		return pageAuthorization{}, err
	}
	if container.Workspace.OwnerID != place.OwnerID || container.Workspace.WorkspaceID != place.WorkspaceID {
		return pageAuthorization{}, errDatabaseRowPageNotFound
	}
	return container, nil
}

// readTrashedSourceRowPage reads, for its own page, an item its life puts in
// the trash with its data source — which its own read leaves out, its source
// in the trash itself, or reads as out of the trash, the page holding its
// database in the trash or under one — as a page in the trash since then,
// sent there by whoever its life names (by its last editor where the trash
// kept no name): its band reads "…님이 이 페이지를 6분 전에 휴지통으로
// 이동했습니다." with 페이지 복원 and 영구 삭제하기, an item of a database
// whose block was sent to the trash from its block menu too. Any
// other page keeps what its own read found.
func readTrashedSourceRowPage(
	app core.App, principalID, rowID string, found databaseRowPageAuthority, readErr error,
) (databaseRowPageAuthority, bool, error) {
	if readErr != nil && !errors.Is(readErr, errDatabaseRowPageNotFound) {
		return found, false, readErr
	}
	if readErr == nil && found.Template {
		return found, false, nil
	}
	if life, err := readPageTrashLife(app, rowID); err != nil {
		return databaseRowPageAuthority{}, false, err
	} else if life.TrashRootID == "" {
		return found, false, readErr
	}
	authority, sent, err := trashedSourceRowAuthoritySent(app, principalID, rowID, permissionWorkspaceRead)
	if errors.Is(err, errDatabaseRowPageNotFound) {
		return found, false, readErr
	}
	if err != nil {
		return databaseRowPageAuthority{}, false, err
	}
	// One sent there before its source keeps when and by whom.
	if authority.TrashedAt == 0 {
		authority.TrashedAt, authority.TrashedBy = sent.At, cmp.Or(sent.By, authority.LastEditedBy)
	}
	return authority, true, nil
}
