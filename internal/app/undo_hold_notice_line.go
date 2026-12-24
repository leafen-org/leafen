package app

import (
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The line under a held way back's notice (tellUndoHeld), in its
// administrator's language: what is held — the database whose parts are
// still where a block move took them, or a page moved to another workspace
// with part of it still there —, why it went back, that its pages can be read
// but not changed meanwhile so its data isn't left split, and what each choice on the
// server's data page does. Told only that "reversing the move has been stuck
// for over a day", an administrator had to open the page to learn what the
// notice was about, and nothing said why the pages took no changes.

var (
	undoHeldBlockMoveWords = mcpWords{
		"“%s”에서 “%s”(으)로 옮긴 블록을 되돌리는 중입니다.",
		"Blocks moved from “%s” to “%s” are being moved back.",
	}
	undoHeldDatabasesWords = mcpWords{
		"데이터베이스 %s의 일부가 아직 “%s”에 있습니다.",
		"Parts of the database %s are still on “%s”.",
	}
	undoHeldWorkspaceMoveWords = mcpWords{
		"“%s”을(를) “%s” 워크스페이스로 옮긴 것을 되돌리는 중이며, 일부가 아직 그 워크스페이스에 있습니다.",
		"“%s”, moved to the workspace “%s”, is being moved back, and part of it is still there.",
	}
	undoHeldWhyConflict = mcpWords{
		"옮기는 중에 페이지가 바뀌어 되돌리기 시작했는데, 되돌리기가 하루 넘게 계속 실패합니다.",
		"The page changed during the move, so it began going back, and going back has kept failing for over a day.",
	}
	undoHeldWhyAccess = mcpWords{
		"옮기는 사람이 옮길 곳에 더는 페이지를 추가할 수 없어 되돌리기 시작했는데, 되돌리기가 하루 넘게 계속 실패합니다.",
		"The person moving it could no longer add pages where it was going, so it began going back, and going back has kept failing for over a day.",
	}
	undoHeldWhyFailed = mcpWords{
		"옮기기가 실패해 되돌리기 시작했는데, 되돌리기가 하루 넘게 계속 실패합니다.",
		"The move failed, so it began going back, and going back has kept failing for over a day.",
	}
	undoHeldMeanwhileWords = mcpWords{
		"사라진 내용은 없습니다. 데이터가 두 곳에 갈라진 채 남지 않도록 서버가 관련 페이지를 읽기만 할 수 있게 두고 5분마다 다시 시도합니다.",
		"Nothing is lost. So its data isn’t left split between two places, the server leaves its pages to be read but not edited, and tries again every 5 minutes.",
	}
	undoHeldChoicesWords = mcpWords{
		"서버 관리 → 백업의 ‘되돌리다 멈춘 이동’에서 선택할 수 있습니다: 업데이트로 해결될 때까지 ‘계속 기다리기’, 또는 무엇이 어디에 남는지 확인한 뒤 ‘갈라진 채 놓기’로 지금 상태 그대로 바로 편집할 수 있게 하기.",
		"In Server admin → Backups → Moves stuck going back, choose: “Keep waiting” until an update fixes it, or “Let go split” to make its pages editable at once as they stand, after seeing what stays where.",
	}
)

// undoHeldNoticeLine is that line for one in language; a part it can't read
// is left out, and the rest is said.
func undoHeldNoticeLine(app core.App, jobID, kind, language string) string {
	words := []string{}
	// dropped read: names only; unread, the line says why and what to do without them
	if split, err := undoHoldSplitOf(app, jobID, kind); err == nil {
		if kind == undoHoldWorkspaceMove {
			// Its sides are the two workspaces; the page is the one it moved.
			// dropped read: a name only; unread, the page is said as “…”
			pageID, _ := undoHoldPageOf(app, jobID, kind)
			words = append(words, fmt.Sprintf(undoHeldWorkspaceMoveWords.in(language),
				undoHeldName(undoHoldPage(app, pageID).Title), undoHeldName(split.Away.Title)))
		} else {
			words = append(words, fmt.Sprintf(undoHeldBlockMoveWords.in(language), undoHeldName(split.Back.Title), undoHeldName(split.Away.Title)))
			if names := undoHeldDatabaseNames(split.AwayParts); names != "" {
				words = append(words, fmt.Sprintf(undoHeldDatabasesWords.in(language), names, undoHeldName(split.Away.Title)))
			}
		}
	}
	reason := undoHoldReason(app, jobID, kind)
	why := undoHeldWhyFailed
	switch {
	case strings.HasSuffix(reason, "_CONFLICT"):
		why = undoHeldWhyConflict
	case strings.HasSuffix(reason, "_ACCESS_LOST"):
		why = undoHeldWhyAccess
	}
	words = append(words, why.in(language), undoHeldMeanwhileWords.in(language), undoHeldChoicesWords.in(language))
	return strings.Join(words, " ")
}

// undoHeldDatabaseNames names the databases whose parts are away, each once,
// in quotes.
func undoHeldDatabaseNames(parts []undoHoldPart) string {
	names := []string{}
	for _, part := range parts {
		if name := strings.TrimSpace(part.Name); name != "" && !slices.Contains(names, "“"+name+"”") {
			names = append(names, "“"+name+"”")
		}
	}
	return strings.Join(names, ", ")
}

// undoHeldName is a page's or a workspace's name in the line, an unnamed one "…".
func undoHeldName(name string) string {
	return firstNonempty(strings.TrimSpace(name), "…")
}
