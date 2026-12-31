package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// pagesArchivedAsRead keeps, of pages their reader may open, those a line
// naming them in another page draws archived — a faint title with the
// archive box after it: a page archived itself, and one under an archived
// page the reader may open too. A page above them that is closed to the
// reader says nothing of itself, its archive among it, as the page they do
// open shows no band for it (the web's pageArchiveRoot).
func pagesArchivedAsRead(app core.App, principalID string, pageIDs []string) (map[string]bool, error) {
	archived := map[string]bool{}
	effects, err := loadPageArchiveEffects(app, pageIDs)
	if err != nil || len(effects) == 0 {
		return archived, err
	}
	above := make([]string, 0, len(effects))
	for pageID, effect := range effects {
		if effect.RootID == pageID {
			archived[pageID] = true
		} else {
			above = append(above, effect.RootID)
		}
	}
	if len(above) == 0 {
		return archived, nil
	}
	openable, err := openablePageIDs(app, principalID, above)
	if err != nil {
		return nil, err
	}
	for pageID, effect := range effects {
		if openable[effect.RootID] {
			archived[pageID] = true
		}
	}
	return archived, nil
}

// markArchivedPageLinkTargets says which of the pages a page's links name
// are archived as their reader reads it. One in the trash says that instead.
func markArchivedPageLinkTargets(app core.App, principalID string, targets []pageLinkTarget) error {
	pageIDs := make([]string, 0, len(targets))
	for _, target := range targets {
		if target.namesArchivable() {
			pageIDs = append(pageIDs, target.PageID)
		}
	}
	archived, err := pagesArchivedAsRead(app, principalID, pageIDs)
	if err != nil {
		return err
	}
	for index := range targets {
		targets[index].Archived = targets[index].namesArchivable() && archived[targets[index].PageID]
	}
	return nil
}

func (target pageLinkTarget) namesArchivable() bool {
	return target.Kind == "page" && target.Available && !target.InTrash && target.PageID != "" && target.BlockID == ""
}
