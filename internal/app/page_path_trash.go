package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page goes to the trash with the page it is under, a database's page
// among them: a page under a database item in the trash is in the trash with
// the item: it opens under the trash's banner, its links to the pages under
// it marked "휴지통에 있음", its public read in_trash, and search leaves it
// out. The app's page list holds no
// database pages, so it found nothing in the trash above such a page and
// opened it as a page outside the trash, edits refused; the path the app
// reads above it names each page above that is in the trash itself, by the
// trash's one rule (pageTrashWalkSQL), with when it went there and who sent
// it (pageTrash.ts).

// markPagePathTrash marks the pages of a path that are in the trash
// themselves: when each went there, and who sent it — a database page by
// its row's trash or by who sent its source there, a page by its last edit,
// as the app names a page's (pageTrashedByOrSourceSQL).
func markPagePathTrash(app core.App, pieces []pagePathPieceWire) error {
	pageIDs := []string{}
	for _, piece := range pieces {
		if piece.Kind == pagePathPiecePage {
			pageIDs = append(pageIDs, piece.ID)
		}
	}
	effects, err := loadPageTrashEffects(app, pageIDs)
	if err != nil {
		return err
	}
	for index := range pieces {
		effect, trashed := effects[pieces[index].ID]
		if pieces[index].Kind != pagePathPiecePage || !trashed || effect.RootID != pieces[index].ID {
			continue
		}
		pieces[index].InTrash, pieces[index].TrashedAt = true, effect.TrashedAt
		if err := app.DB().NewQuery(`SELECT COALESCE((SELECT ` + pageTrashedByOrSourceSQL("[[page]]") + `
			FROM {{leafen_pages}} AS [[page]] WHERE [[page]].[[id]] = {:id}), '')`).
			Bind(dbx.Params{"id": pieces[index].ID}).Row(&pieces[index].TrashedBy); err != nil {
			return err
		}
	}
	return nil
}
