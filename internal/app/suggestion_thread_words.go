package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A suggested edit's thread read in words wherever it is told apart from a
// comment, by one rule: what it suggests as its card says it ("Add: “…”",
// "Delete: “…”", a replacement's old words then its new ones —
// SuggestionSummary.tsx), and once settled, how ("Accepted", "Rejected",
// "Withdrawn"). A suggestion keeps its words on its thread once it is
// settled: the page's 토론 list shows "추가: “ added”" and "삭제: “.”" marked
// "해결됨" after one is accepted and the other rejected, and the page's
// updates say "〈page〉에서 제안했습니다." over "추가: “ added”". Leafen's inbox row, a notice's email
// and an agent's leafen_inbox said such a notice "commented", and
// get-comments and an inbox thread gave a settled one as an empty comment
// (2026-11-29).

// suggestionThreadOf reads a thread root's body as a suggestion's.
func suggestionThreadOf(parentID string, body []byte) (suggestionThreadFacts, bool) {
	thread, found := pageSuggestionThread(storedComment{ParentID: parentID, BodyJSON: string(body)})
	return thread.Suggestion, found
}

// threadsOf reads which of these comments are suggestions' thread roots, by
// their IDs, as their reader reads them; a read that fails leaves them
// comments.
func (reader *suggestionReader) threadsOf(commentIDs []string) map[string]suggestionThreadFacts {
	found := map[string]suggestionThreadFacts{}
	ids := make([]any, 0, len(commentIDs))
	for _, id := range uniqueStrings(commentIDs) {
		if id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return found
	}
	rows := []struct {
		ID     string `db:"id"`
		Page   string `db:"page_id"`
		Target string `db:"target_id"`
		Block  string `db:"block_id"`
		Parent string `db:"parent_id"`
		Body   string `db:"body_json"`
	}{}
	// dropped read: a notice's words only; unread, a suggestion's notice reads as a comment's, as before
	if err := reader.app.DB().Select("id", "page_id", "target_id", "block_id", "parent_id", "body_json").From(commentsTable).
		Where(dbx.In("id", ids...)).All(&rows); err != nil {
		return found
	}
	for _, row := range rows {
		if facts, ok := reader.facts(commentRecord{
			ID: row.ID, PageID: firstNonempty(row.Target, row.Page), BlockID: row.Block, ParentID: row.Parent, Body: json.RawMessage(row.Body),
		}); ok {
			found[row.ID] = facts
		}
	}
	return found
}

// suggestionNoticeHeadline is a suggestion's notice's headline, its page's
// title already set apart.
func suggestionNoticeHeadline(language, actor, title string) string {
	if language == accountLanguageKo {
		return koreanNoticeSubject(actor) + " " + title + "에서 편집을 제안했습니다"
	}
	return actor + " suggested edits in " + title
}

// suggestionThreadLine says what a suggestion suggests and, once settled,
// how it was: a notice's line and an inbox thread's words.
func suggestionThreadLine(language string, facts suggestionThreadFacts) string {
	words := suggestionThreadWords(language, facts)
	if state := suggestionStateWords(language == accountLanguageKo, facts.State); state != "" {
		words += " (" + state + ")"
	}
	return words
}

// suggestionThreadWords says what a suggestion suggests, as its card does.
func suggestionThreadWords(language string, facts suggestionThreadFacts) string {
	ko := language == accountLanguageKo
	said := func(english, korean, text string) string {
		if ko {
			english = korean
		}
		return fmt.Sprintf(english, text)
	}
	parts := []string{}
	text := facts.Text
	switch {
	case facts.Kind == textSuggestionReplace && text == "":
		// A replacement whose new words are still to come (page_suggestion_cell_kept.go) reads as a deletion of its old ones.
		parts = append(parts, said("Delete: “%s”", "삭제: “%s”", facts.Replaced))
	case facts.Kind == textSuggestionReplace:
		parts = append(parts, said("Replace: “%s”", "바꾸기: “%s”", facts.Replaced), said("with: “%s”", "바꾼 내용:: “%s”", text))
	case facts.removal():
		lines := facts.Lines
		if len(lines) == 0 {
			lines = []string{text}
		}
		for index, line := range lines {
			if line != "" {
				parts = append(parts, said("Delete: “%s”", "삭제: “%s”", line))
			} else if index < len(facts.Types) && facts.Types[index] != "" {
				parts = append(parts, said("Delete: %s", "삭제: %s", suggestedAwayBlockName(ko, facts.Types[index])))
			}
		}
	case facts.Blocks > 0:
		lines := facts.Lines
		if len(lines) == 0 && text != "" {
			lines = []string{text}
		}
		if !facts.Picked && facts.Head == "" {
			parts = append(parts, map[bool]string{false: "Add: line break", true: "추가: 줄바꿈"}[ko])
		}
		for _, line := range append([]string{facts.Head}, lines...) {
			if line != "" {
				parts = append(parts, said("Add: “%s”", "추가: “%s”", line))
			}
		}
		if facts.Picked && len(parts) == 0 {
			parts = append(parts, map[bool]string{false: "Add: block", true: "추가: 블록"}[ko])
		}
	case facts.Kind == textSuggestionDelete:
		parts = append(parts, said("Delete: “%s”", "삭제: “%s”", text))
	case facts.Kind == textSuggestionFormat:
		parts = append(parts, suggestionFormatWords(ko, facts.Marks, text))
	default:
		parts = append(parts, said("Add: “%s”", "추가: “%s”", text))
	}
	return strings.Join(parts, " | ")
}

// suggestedAwayBlockName names a block with no words of its own by its kind,
// as the card does (SuggestionSummary.tsx, by the block's name in "/"), or as
// a block.
func suggestedAwayBlockName(ko bool, blockType string) string {
	names := map[string][2]string{
		graphBlockTypeTable: {"Table", "표"}, graphBlockTypeDivider: {"Divider", "구분선"},
		graphBlockTypeEquation: {"Block equation", "블록 수학 공식"}, graphBlockTypeTableOfContents: {"Table of contents", "목차"},
		graphBlockTypeBreadcrumb: {"Breadcrumb", "이동 경로"}, graphBlockTypeSyncedBlock: {"Synced block", "동기화 블록"},
		graphBlockTypeButton: {"Button", "버튼"}, graphBlockTypeTab: {"Tabs", "탭"},
		graphBlockTypeImage: {"Image", "이미지"}, graphBlockTypeVideo: {"Video", "동영상"}, graphBlockTypeAudio: {"Audio", "오디오"},
		graphBlockTypeBookmark: {"Web bookmark", "웹 북마크"}, graphBlockTypeLinkPreview: {"Web bookmark", "웹 북마크"}, graphBlockTypeEmbed: {"Embed", "임베드"},
		graphBlockTypePDF: {"PDF", "PDF"}, graphBlockTypeFile: {"File", "파일"},
		graphBlockTypeChildPage: {"Page", "페이지"}, graphBlockTypeLinkToPage: {"Link to page", "페이지 링크"},
		graphBlockTypeInlineDatabase: {"Database", "데이터베이스"}, graphBlockTypeChildDatabase: {"Database", "데이터베이스"},
	}
	name, named := names[blockType]
	if !named {
		name = [2]string{"block", "블록"}
	}
	if ko {
		return name[1]
	}
	return name[0]
}

// suggestionFormatWords names a formatting suggestion by its one mark, as
// its card does, or as formatting.
func suggestionFormatWords(ko bool, marks map[string]any, text string) string {
	names := map[string][2]string{
		"bold": {"Bold", "굵게"}, "italic": {"Italic", "기울임꼴"}, "underline": {"Underline", "밑줄"},
		"strikethrough": {"Strikethrough", "취소선"}, "code": {"Code", "코드"},
	}
	name := [2]string{"Format", "서식"}
	if len(marks) == 1 {
		for mark, value := range marks {
			if known, ok := names[mark]; ok && value == true {
				name = known
			}
		}
	}
	if ko {
		return name[1] + ": “" + text + "”"
	}
	return name[0] + ": “" + text + "”"
}

// suggestionStateWords says how a settled suggestion was settled, "" for
// one still open.
func suggestionStateWords(ko bool, state string) string {
	words := map[string][2]string{
		suggestionStateAccepted: {"Accepted", "수락됨"}, suggestionStateRejected: {"Rejected", "거부됨"},
		suggestionStateWithdrawn: {"Withdrawn", "철회됨"},
	}
	said, known := words[state]
	switch {
	case !known:
		return ""
	case ko:
		return said[1]
	}
	return said[0]
}

// suggestionThreadJSON is a suggestion's facts as the app's inbox reads
// them (suggestionFacts in suggestionModel.ts).
func suggestionThreadJSON(facts suggestionThreadFacts) json.RawMessage {
	encoded, err := json.Marshal(facts)
	if err != nil {
		return nil
	}
	return encoded
}

// notificationItemsSuggested marks the notices sent as words — an email, a
// push, a Slack message, a desktop notice, an agent's leafen_inbox — whose
// comment begins a suggested edit's thread, for their headline to say so.
func notificationItemsSuggested(reader *suggestionReader, items []storedNotificationEmailItem) {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.CommentID)
	}
	found := reader.threadsOf(ids)
	for index := range items {
		if facts, suggested := found[items[index].CommentID]; suggested {
			items[index].Suggestion = &facts
		}
	}
}

// notificationItemSuggested is one notice so marked, for whom it is sent to.
func notificationItemSuggested(app core.App, readerID string, item storedNotificationEmailItem) storedNotificationEmailItem {
	items := []storedNotificationEmailItem{item}
	notificationItemsSuggested(newSuggestionReader(app, readerCloser(app, readerID), true), items)
	return items[0]
}

// markSuggestionNotices gives the app's inbox the suggestion of each notice
// whose comment begins one, which its row says as a suggestion's
// (InboxRow.tsx).
func markSuggestionNotices(app core.App, readerID string, items []notificationInboxRecord) {
	reader := newSuggestionReader(app, readerCloser(app, readerID), true)
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.CommentID)
	}
	found := reader.threadsOf(ids)
	for index := range items {
		if facts, suggested := found[items[index].CommentID]; suggested {
			items[index].Suggestion = suggestionThreadJSON(facts)
		}
	}
}
