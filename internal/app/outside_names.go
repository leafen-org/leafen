package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// People elsewhere are shown more than the pages they read: who wrote there,
// by name and photo, the name and icon of the workspace they are guests of,
// and the pictures of its emoji. So one an agent gives after it read what came
// from outside is words to them, and its person is asked first where anyone
// elsewhere sees it.

var (
	outsideSaysProfile   = mcpWords{"밖의 사람도 보는 이름이나 사진을 바꿉니다. 보이는 곳: %s", "Changes a name or a photo that people outside see too, in: %s"}
	outsideSaysWorkspace = mcpWords{"밖의 사람도 보는 워크스페이스의 이름, 아이콘, 주소를 바꿉니다: %s", "Changes the name, the icon or the address of a workspace that people outside see too: %s"}
	outsideSaysEmoji     = mcpWords{"웹에 게시한 페이지에도 나오는 이모지의 그림을 바꿉니다: ‘%s’ — 워크스페이스 ‘%s’", "Changes the picture of an emoji that pages on the web show too: “%s”, of the workspace “%s”"}
)

// workspaceSeenOutsideSQL is whether anyone elsewhere is shown the workspace
// [[seen]]: a guest, someone or something one of its pages is shared with that
// isn't a member of it, or whoever opens a page of it on the web.
var workspaceSeenOutsideSQL = `(
	EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[guest]] WHERE [[guest]].[[workspace_id]] = [[seen]].[[id]] AND [[guest]].[[role]] = {:guest})
	OR EXISTS (` + doorsSQL(doorScope{workspace: "[[seen]].[[id]]"}, doorWeb, doorPerson, doorConnection, doorInvites) + `))`

// goesToWhoeverSees are the people elsewhere who are shown a person's name and
// photo: in a workspace of theirs that people outside see, or that they are a
// guest of themselves, and in a service.
func goesToWhoeverSees(ctx context.Context, app core.App, person string) ([]outsideGoing, error) {
	workspaces := []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[seen]].[[id]], [[seen]].[[name]] FROM {{leafen_workspaces}} [[seen]]
		LEFT JOIN {{leafen_workspace_memberships}} [[mine]] ON [[mine]].[[workspace_id]] = [[seen]].[[id]] AND [[mine]].[[user_id]] = {:person}
		WHERE ([[mine]].[[user_id]] IS NOT NULL OR [[seen]].[[workspace_owner]] = {:person}) AND ([[mine]].[[role]] = {:guest} OR ` + workspaceSeenOutsideSQL + `)
		ORDER BY [[seen]].[[id]]`).Bind(dbx.Params{"person": person, "guest": workspaceRoleGuest, "now": time.Now().UnixMilli()}).All(&workspaces); err != nil {
		return nil, err
	}
	places, names := []string{}, []string{}
	for _, workspace := range workspaces {
		places, names = append(places, workspace.ID), append(names, firstNonempty(saidWhole(workspace.Name), workspace.ID))
	}
	for _, service := range servicesOn() {
		if service.SeenOutside == nil {
			continue
		}
		seen, err := answerInTime(ctx, func(ctx context.Context) (bool, error) { return service.SeenOutside(ctx, person) })
		if err != nil {
			return nil, err
		} else if seen {
			places, names = append(places, "service:"+service.Name), append(names, firstNonempty(service.Title, service.Name))
		}
	}
	if len(places) == 0 {
		return nil, nil
	}
	told := strings.Join(names, ", ")
	if len(places) > placesAskedMost || len(told) > placesSaidMost {
		return nil, errTooManyPlaces
	}
	return []outsideGoing{{Kind: outsideTalk, Tool: "profile", Places: places,
		Says: mcpWords{fmt.Sprintf(outsideSaysProfile[0], told), fmt.Sprintf(outsideSaysProfile[1], told)}}}, nil
}

// heldBeforeNaming stops an agent's new name or photo of a person that people
// elsewhere are shown, or an automation sends there. true once answered.
func heldBeforeNaming(event *core.RequestEvent, person string) (bool, error) {
	if holds, err := readsOutsideHeld(event.App); err != nil {
		return true, refuseUserKeyUnchecked(event, err)
	} else if !holds {
		return false, nil
	}
	goings, err := goesToWhoeverSees(event.Request.Context(), event.App, person)
	if err != nil {
		return true, refusePlacesNamed(event, err)
	}
	workspaces, err := peopleWorkspacesOf(event.App, person)
	if err != nil {
		return true, refusePlacesNamed(event, err)
	}
	sends, err := peopleSetOff(event.App, func(database peopleDatabase) string { return database.NamePropertyID }, workspaces...)
	if err != nil {
		return true, refusePlacesNamed(event, err)
	}
	return heldBeforeOutside(event, append(goings, sends...)...)
}

// refuseNamingWorkspace is an agent's new name, icon or address of a workspace
// that people elsewhere are shown. name is the one it has.
func refuseNamingWorkspace(app core.App, workspaceID, name string) error {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	seen := false
	if err := app.DB().NewQuery(`SELECT ` + workspaceSeenOutsideSQL + ` FROM {{leafen_workspaces}} [[seen]] WHERE [[seen]].[[id]] = {:id}`).
		Bind(dbx.Params{"id": workspaceID, "guest": workspaceRoleGuest, "now": time.Now().UnixMilli()}).Row(&seen); err != nil {
		return err
	} else if !seen {
		// A link that gives the workspace gives its name.
		return refuseWritingInTeamspaces(app, workspaceID)
	}
	name = firstNonempty(saidWhole(name), workspaceID)
	return goesOutside(app, outsideGoing{Kind: outsideTalk, Tool: "workspace", Places: []string{workspaceID},
		Says: mcpWords{fmt.Sprintf(outsideSaysWorkspace[0], name), fmt.Sprintf(outsideSaysWorkspace[1], name)}})
}

// refuseNewEmojiPicture is an agent's new picture of an emoji in a workspace
// with a page on the web, whose visitors are shown it, or a link that gives any
// of it as it is now, which its emoji go with. A guest is shown none.
func refuseNewEmojiPicture(app core.App, workspace *core.Record, emoji storedCustomEmoji) error {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	shown := []outsideReader{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[door]], CASE [[door]] WHEN '` + doorTaken + `' THEN [[place]] ELSE '' END AS [[place]],
			CASE [[door]] WHEN '` + doorTaken + `' THEN [[name]] ELSE '' END AS [[name]]
		FROM (` + doorsSQL(doorScope{workspace: "{:workspace}"}, doorWeb, doorTaken) + `) ORDER BY [[door]], [[place]]`).
		Bind(dbx.Params{"workspace": workspace.Id}).All(&shown); err != nil {
		return err
	}
	goings, name, among := []outsideGoing{}, firstNonempty(saidWhole(emoji.Name), emoji.ID), firstNonempty(saidWhole(workspace.GetString("name")), workspace.Id)
	for _, by := range shown {
		if by.Door == doorTaken {
			goings = append(goings, goesToTaken(by.Place, by.Name))
			continue
		}
		goings = append(goings, outsideGoing{Kind: outsideTalk, Tool: "emoji", Places: []string{emoji.ID},
			Says: mcpWords{fmt.Sprintf(outsideSaysEmoji[0], name, among), fmt.Sprintf(outsideSaysEmoji[1], name, among)}})
	}
	return goesOutside(app, goings...)
}

// peopleSetOff is where the automations of the workspaces' People databases
// send, set off by a person's row there changing in what property finds: the
// sync writes it a moment later, when there is no one left to ask.
func peopleSetOff(app core.App, property func(peopleDatabase) string, workspaceIDs ...string) ([]outsideGoing, error) {
	goings := []outsideGoing{}
	for _, workspaceID := range workspaceIDs {
		database, found, err := loadPeopleDatabase(app, workspaceID)
		if err != nil {
			return nil, err
		} else if !found {
			continue
		}
		sends, err := valueSetsOffOutside(app, database.DataSourceID, property(database))
		if err != nil {
			return nil, err
		}
		goings = append(goings, sends...)
	}
	return goings, nil
}

// refuseAboutSettingOff is an agent's new words about someone.
func refuseAboutSettingOff(app core.App, workspaceID string) error {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	goings, err := peopleSetOff(app, func(database peopleDatabase) string { return database.AboutPropertyID }, workspaceID)
	if err != nil {
		return err
	}
	return goesOutside(app, goings...)
}
