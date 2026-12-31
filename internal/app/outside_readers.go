package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an agent writes on a page people elsewhere read reaches them as a
// message would, by whichever door they come (outside_doors.go). So after it
// read what came from outside its person is asked first here too, once a day for
// the same readers and not for each page of theirs. Making a page readable to
// them asks by itself (outsideKinds).

var (
	outsideSaysPublished = mcpWords{"웹에 게시한 페이지에 씁니다. 링크를 아는 사람은 누구나 봅니다: %s", "Writes on a page published to the web, where anyone with its link sees it: %s"}
	outsideSaysReaders   = mcpWords{"워크스페이스 밖의 사람이 함께 보는 페이지에 씁니다: %s", "Writes on a page people outside the workspace see: %s"}
	outsideSaysTaken     = mcpWords{"링크로 나누고 고친 것도 바로 나가는 곳에 씁니다. 링크가 있는 사람은 누구나 가져갑니다: %s",
		"Writes where a link gives what is there now, for anyone who has it to take: %s"}
	outsideSaysInvites = mcpWords{"초대 링크가 있는 사람은 누구나 게스트로 들어와 보는 페이지에 씁니다: %s",
		"Writes on a page whoever has its invite link comes in as a guest to see: %s"}
	outsideSaysUntitled = mcpWords{"제목 없음", "Untitled"}
)

// goingToPage is the tool of a going to those who read a page: whoever is on
// the web, or people and connections by name.
const goingToPage = "page"

// goesToReaders are those elsewhere who read a page, or one made under it, and
// databases on it, each of which may be open to them by itself.
func goesToReaders(app core.App, workspaceID, pageID string, databases ...string) ([]outsideGoing, error) {
	at := writtenAt{databases: databases}
	if pageID != "" {
		chain, err := loadPageAccessAncestorIDs(app, workspaceID, pageID)
		if err != nil && !isPermissionDenied(err) {
			return nil, err
		}
		// None is not one of the workspace's: the write's own checks answer for it.
		at.pages = chain
	}
	return goesToReadersAt(app, workspaceID, at)
}

// goesToReadersAt are those of anywhere in a workspace.
func goesToReadersAt(app core.App, workspaceID string, at writtenAt, kinds ...string) ([]outsideGoing, error) {
	readers, err := readsAt(app, workspaceID, at, kinds...)
	return goesTo(readers, at.pages), err
}

// goesTo tells of readers: of one place on the web, the nearest of the pages,
// of all the people and connections together, and of each link.
func goesTo(readers []outsideReader, pages []string) []outsideGoing {
	goings, names, who := []outsideGoing{}, []string{}, []string{}
	say := func(kind, tool string, words mcpWords, name string, places ...string) {
		ko, en := cmp0(name, outsideSaysUntitled[0]), cmp0(name, outsideSaysUntitled[1])
		goings = append(goings, outsideGoing{Kind: kind, Tool: tool, Places: places, Says: mcpWords{fmt.Sprintf(words[0], ko), fmt.Sprintf(words[1], en)}})
	}
	if web, found := nearestOnWeb(readers, pages); found {
		say(outsideWeb, goingToPage, outsideSaysPublished, saidWhole(web.Name), web.Place)
	}
	for _, reader := range readers {
		switch reader.Door {
		case doorPerson, doorConnection:
			if !slices.Contains(who, reader.Place) {
				names, who = append(names, nameApart(names, reader)), append(who, reader.Place)
			}
		case doorTaken:
			goings = append(goings, goesToTaken(reader.Place, reader.Name))
		case doorInvites:
			say(outsideTalk, "invite-link", outsideSaysInvites, saidWhole(reader.Name), reader.Place)
		}
	}
	if len(who) > 0 {
		said := []string{}
		for _, name := range slices.Sorted(slices.Values(names)) {
			said = append(said, saidWhole(name))
		}
		say(outsideTalk, goingToPage, outsideSaysReaders, strings.Join(said, ", "), who...)
	}
	return goings
}

// goesToTaken is a link that gives what is there now.
func goesToTaken(id, title string) outsideGoing {
	ko, en := cmp0(saidWhole(title), outsideSaysUntitled[0]), cmp0(saidWhole(title), outsideSaysUntitled[1])
	return outsideGoing{Kind: outsideWeb, Tool: "take-link", Places: []string{id}, Says: mcpWords{fmt.Sprintf(outsideSaysTaken[0], ko), fmt.Sprintf(outsideSaysTaken[1], en)}}
}

// nearestOnWeb is the first of some pages that is on the web, or what else is.
func nearestOnWeb(readers []outsideReader, pages []string) (web outsideReader, found bool) {
	nearest := len(pages) + 1
	for _, reader := range readers {
		if reader.Door != doorWeb {
			continue
		}
		at := slices.Index(pages, reader.Thing)
		if at < 0 {
			at = len(pages)
		}
		if at < nearest {
			web, found, nearest = reader, true, at
		}
	}
	return web, found
}

// nameApart is a reader's name, told apart from one of the names that is the
// same: anyone may go by another's.
func nameApart(names []string, reader outsideReader) string {
	if slices.Contains(names, reader.Name) && reader.Place != reader.Name {
		return reader.Name + " (" + reader.Place + ")"
	}
	return reader.Name
}

// goesToFileReaders are those elsewhere who read a page that shows a file, or
// that a step someone turned on gives it on (held_things_files.go).
func goesToFileReaders(app core.App, workspaceID, fileID string) ([]outsideGoing, error) {
	pages, goings := []string{}, []outsideGoing{}
	err := app.DB().NewQuery(`SELECT DISTINCT ` + productFileReferenceShownPageSQL("[[reference]]") + ` FROM {{leafen_file_references}} [[reference]]
		WHERE [[reference]].[[file_id]] = {:file}`).Bind(dbx.Params{"file": fileID}).Column(&pages)
	if err != nil {
		return nil, err
	}
	steps, err := openedStepsGiving(app, workspaceID, fileID)
	for _, step := range steps {
		if !slices.Contains(pages, step.PageID) {
			pages = append(pages, step.PageID)
		}
	}
	for _, page := range pages {
		if err != nil {
			break
		}
		var readers []outsideGoing
		readers, err = goesToReaders(app, workspaceID, page)
		goings = append(goings, readers...)
	}
	return goings, err
}

// roomWritesOutside says whether what an agent's connection writes in a page's
// room now would reach people elsewhere its person wasn't asked about.
func roomWritesOutside(app core.App, connectionID, workspaceID, pageID string) (bool, error) {
	if _, holds, err := outsideReadOf(app, connectionID); err != nil || !holds {
		return false, err
	}
	goings, err := goesToReaders(app, workspaceID, pageID)
	if err != nil || len(goings) == 0 {
		return false, err
	}
	if err = heldOutside(app, connectionID, nil, goings); errors.Is(err, errGoesOutside) {
		return true, nil
	}
	return false, err
}

// refuseSuggestingToReaders is an agent's suggestion on such a page.
func refuseSuggestingToReaders(app core.App, actorID string, surface suggestionSurface) error {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	authorization, err := authorizeSuggestionBody(app, actorID, surface)
	if err != nil {
		// The suggestion's own checks answer for it.
		return nil
	}
	return refuseWritingToReaders(app, authorization.Page.Workspace.WorkspaceID, surface.Room)
}

// refuseWritingToReaders is an agent's words on a page people elsewhere read.
func refuseWritingToReaders(app core.App, workspaceID, pageID string, databases ...string) error {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	goings, err := goesToReaders(app, workspaceID, pageID, databases...)
	if err != nil {
		return err
	}
	return goesOutside(app, goings...)
}

// refuseWritingInTeamspaces is an agent's words that go with a workspace's
// teamspaces, on no page of theirs yet: their names and its own, and what is
// made at the top of one.
func refuseWritingInTeamspaces(app core.App, workspaceID string) error {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	goings, err := goesToReadersAt(app, workspaceID, writtenAt{inTeamspace: true})
	if err != nil {
		return err
	}
	return goesOutside(app, goings...)
}
