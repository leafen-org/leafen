package app

import (
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
)

// What of a Leafen file's own a move into a workspace with pages leaves behind
// (notion_bundle_left_places.go), as the report's lines say it.

// notionBundleSettingsMostNames is how many names a report's line gives.
const notionBundleSettingsMostNames = 5

// leave names what has no page here: what wasn't taken, what is in the trash.
func (mover *notionBundleMover) leave(what, name string) {
	mover.left[what] = append(mover.left[what], strings.TrimSpace(name))
}

// notionBundleTabName is the name of a tab left out, which the reason it was
// left out for begins with, quoted.
func notionBundleTabName(why string) string {
	if quoted, _, found := strings.Cut(why, "\": "); found && strings.HasPrefix(quoted, "\"") {
		return strings.TrimPrefix(quoted, "\"")
	}
	return ""
}

// notionBundleLeftWords say, by the import's language, what of the bundle's
// settings stayed behind and why, the names of where after it.
var notionBundleLeftWords = map[string]map[string][2]string{
	workspaceImportLocaleEnglish: {
		notionBundleLeftTop:          {"Pages and databases at the top", "this move wasn’t set to take them"},
		notionBundleLeftSprints:      {"Sprints", "their Sprints database didn’t move with these task databases, or one of them joined another"},
		notionBundleLeftLayoutJoined: {"Database page layouts", "these databases joined another one, whose pages keep its layout"},
		notionBundleLeftLayoutUnread: {"Database page layouts", "Leafen couldn’t read these, so the pages have the original layout"},
		notionBundleLeftLayoutTab:    {"Tabs of database page layouts", "the database each tab shows didn’t move with them"},
		notionBundleLeftTrash:        {"In the file’s Trash", "a file brings its Trash only into an empty workspace"},
		notionBundleLeftAutomations:  {"Database automations", "a file brings them only into an empty workspace; make the ones you need again here"},
		notionBundleLeftHTML:         {"HTML embeds", "they came as files, so nothing in the import runs on its own; turn one into an embed to show it in its page"},
	},
	workspaceImportLocaleKorean: {
		notionBundleLeftTop:          {"맨 위의 페이지와 데이터베이스", "이번에 옮길 항목으로 선택되지 않았습니다"},
		notionBundleLeftSprints:      {"스프린트", "작업 데이터베이스와 스프린트 데이터베이스가 함께 옮겨지지 않았거나 다른 데이터베이스에 합쳐졌습니다"},
		notionBundleLeftLayoutJoined: {"데이터베이스 페이지 레이아웃", "다른 데이터베이스에 합쳐져 그 데이터베이스의 레이아웃을 따릅니다"},
		notionBundleLeftLayoutUnread: {"데이터베이스 페이지 레이아웃", "읽을 수 없어 페이지가 원래 레이아웃으로 보입니다"},
		notionBundleLeftLayoutTab:    {"데이터베이스 페이지 레이아웃의 탭", "탭이 보여 주는 데이터베이스가 함께 옮겨지지 않았습니다"},
		notionBundleLeftTrash:        {"파일의 휴지통에 있는 것", "휴지통은 빈 워크스페이스로 가져올 때만 함께 들어옵니다"},
		notionBundleLeftAutomations:  {"데이터베이스 자동화", "빈 워크스페이스로 가져올 때만 함께 들어오니, 필요한 것은 여기에서 다시 만드세요"},
		notionBundleLeftHTML:         {"HTML 임베드", "가져온 HTML이 자동으로 실행되지 않도록 파일로 두었습니다. 페이지에서 바로 보려면 블록 메뉴의 전환에서 임베드를 선택하세요"},
	},
}

// tellLeft puts what stayed behind among what the bundle's tool couldn't
// carry, for the report, in place of what an earlier run of the bundle said.
func (mover *notionBundleMover) tellLeft() error {
	app, connectionID := mover.names.app, mover.names.ids.connectionID
	var stored string
	if err := app.DB().NewQuery(`SELECT [[losses]] FROM {{leafen_bundle_import_sources}} WHERE [[connection_id]] = {:id}`).
		Bind(dbx.Params{"id": connectionID}).Row(&stored); err != nil {
		return err
	}
	losses := []workspaceBundleLoss{}
	_ = json.Unmarshal([]byte(stored), &losses)
	losses = slices.DeleteFunc(losses, func(loss workspaceBundleLoss) bool {
		for _, words := range notionBundleLeftWords {
			for _, said := range words {
				if loss.What == said[0] && strings.HasPrefix(loss.Why, said[1]) {
					return true
				}
			}
		}
		return false
	})
	words := notionBundleLeftWords[workspaceImportLocaleOf(app, mover.authorization.PrincipalID, "")]
	for _, what := range notionBundleLeftOrder {
		loss := workspaceBundleLoss{}
		if at := mover.leftAt[what]; at != nil {
			loss = *at
		}
		loss.What, loss.Why = words[what][0], words[what][1]
		if names := mover.left[what]; len(names) > 0 {
			loss.Count, loss.Why = len(names), loss.Why+notionBundleLeftNames(names)
		}
		if loss.Count > 0 {
			losses = append(losses, loss)
		}
	}
	encoded, err := json.Marshal(losses)
	if err != nil || string(encoded) == stored {
		return err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_bundle_import_sources}} SET [[losses]] = {:losses} WHERE [[connection_id]] = {:id}`).
		Bind(dbx.Params{"losses": string(encoded), "id": connectionID}).Execute()
	return err
}

// notionBundleLeftNames are the names after a line's reason, the first of many.
func notionBundleLeftNames(names []string) string {
	named := []string{}
	for _, name := range names {
		if name != "" && len(named) < notionBundleSettingsMostNames {
			named = append(named, name)
		}
	}
	if len(named) == 0 {
		return ""
	}
	said := ": " + strings.Join(named, ", ")
	if len(named) < len(names) {
		said += " …"
	}
	return said
}
