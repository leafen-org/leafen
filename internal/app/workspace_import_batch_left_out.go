package app

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/countwords"
)

// A file is read and converted in the browser, which meets what of it Leafen
// has no place for, or what it names that isn't among the files chosen — a
// Word document's footnotes, a link to a document that wasn't chosen. It says
// so with the document it sends, by kind and by name, and the batch keeps it
// with the page the document becomes (import_left_out.go).

// workspaceImportBatchLeftOutWhat are the kinds a converter says, as an API
// answer's warning names one.
var workspaceImportBatchLeftOutWhat = map[string]string{
	workspaceImportLeftOutRefusedFiles:  "a file that couldn't be uploaded",
	workspaceImportLeftOutAbsentFiles:   "a picture or file that isn't among the files",
	workspaceImportLeftOutBrokenLinks:   "a link to something that isn't among the files",
	workspaceImportLeftOutFootnotes:     "a footnote",
	workspaceImportLeftOutFootnoteMarks: "a footnote mark",
	workspaceImportLeftOutComments:      "a comment",
	workspaceImportLeftOutHeaders:       "a page header or footer",
	workspaceImportLeftOutTextBoxes:     "a text box",
	workspaceImportLeftOutCharts:        "a chart or diagram",
	workspaceImportLeftOutMedia:         "a video, audio or embed",
	workspaceImportLeftOutDrawings:      "a drawing",
	workspaceImportLeftOutFormValues:    "a form field's value",
	workspaceImportLeftOutPdfParts:      "a part of a PDF",
	workspaceImportLeftOutOtherFiles:    "a file that became no page",
}

// validWorkspaceImportBatchLeftOut is whether a document's list names kinds
// there are, each once, with no more names than it counts.
func validWorkspaceImportBatchLeftOut(left []workspaceImportBatchLeftOut) bool {
	seen := map[string]bool{}
	for _, one := range left {
		if workspaceImportBatchLeftOutWhat[one.What] == "" || seen[one.What] || one.Count < max(1, len(one.Names)) ||
			one.Count > 1_000_000_000 || len(one.Names) > workspaceImportBatchLeftOutNames {
			return false
		}
		seen[one.What] = true
		for _, name := range one.Names {
			if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > workspaceImportBatchLeftOutNameRunes || strings.ContainsAny(name, "\r\n") {
				return false
			}
		}
	}
	return true
}

// workspaceImportBatchLeftOutText is what the log page says of each kind.
var workspaceImportBatchLeftOutText = map[string]map[string]string{
	accountLanguageKo: {
		workspaceImportLeftOutAbsentFiles:   "가져온 파일에 들어 있지 않은 그림·파일 %d개",
		workspaceImportLeftOutBrokenLinks:   "가져온 파일에 없는 곳으로 가는 링크 %d개: 글로 남겼습니다",
		workspaceImportLeftOutFootnotes:     "각주·미주 %d개: 옮기지 않았습니다",
		workspaceImportLeftOutFootnoteMarks: "각주 표시 %d개: 글로 남겼습니다",
		workspaceImportLeftOutComments:      "댓글 %d개: 옮기지 않았습니다",
		workspaceImportLeftOutHeaders:       "머리글·바닥글 %d개: 옮기지 않았습니다",
		workspaceImportLeftOutTextBoxes:     "글상자 %d개: 옮기지 않았습니다",
		workspaceImportLeftOutCharts:        "차트·도형 %d개: 옮기지 않았습니다",
		workspaceImportLeftOutMedia:         "영상·소리·임베드 %d개: 옮기지 않았습니다",
		workspaceImportLeftOutDrawings:      "그려 넣은 그림 %d개: 옮기지 않았습니다",
		workspaceImportLeftOutFormValues:    "입력란에 적힌 값 %d개: 옮기지 않았습니다",
		workspaceImportLeftOutPdfParts:      "읽지 못한 PDF 부분 %d곳",
		workspaceImportLeftOutOtherFiles:    "페이지로 만들지 않은 파일 %d개",
	},
	accountLanguageEn: {
		workspaceImportLeftOutAbsentFiles:   "Pictures and files that weren’t among the files: %d",
		workspaceImportLeftOutBrokenLinks:   "Links to something that wasn’t among the files, kept as words: %d",
		workspaceImportLeftOutFootnotes:     "Footnotes and endnotes that weren’t imported: %d",
		workspaceImportLeftOutFootnoteMarks: "Footnote marks, kept as words: %d",
		workspaceImportLeftOutComments:      "Comments that weren’t imported: %d",
		workspaceImportLeftOutHeaders:       "Headers and footers that weren’t imported: %d",
		workspaceImportLeftOutTextBoxes:     "Text boxes that weren’t imported: %d",
		workspaceImportLeftOutCharts:        "Charts and diagrams that weren’t imported: %d",
		workspaceImportLeftOutMedia:         "Videos, audio and embeds that weren’t imported: %d",
		workspaceImportLeftOutDrawings:      "Drawings that weren’t imported: %d",
		workspaceImportLeftOutFormValues:    "Values typed in form fields that weren’t imported: %d",
		workspaceImportLeftOutPdfParts:      "Parts of a PDF that couldn’t be read: %d",
		workspaceImportLeftOutOtherFiles:    "Files that didn’t become pages: %d",
	},
}

// workspaceImportBatchLeftOutList is the log page's part of what couldn't come
// in as it was: a line for each kind, with its pages and names folded under
// it as a move's report has them. The files that couldn't be uploaded have
// their own list, with what to do about each (workspaceImportMissingFilesList).
func workspaceImportBatchLeftOutList(language string, left workspaceImportLeftOuts, titles map[string]string) string {
	text := workspaceImportBatchLeftOutText[language]
	if text == nil {
		text, language = workspaceImportBatchLeftOutText[accountLanguageEn], accountLanguageEn
	}
	groups := []notionMigrationReportGroup{}
	for _, kind := range left.Kinds {
		if text[kind.What] == "" {
			continue
		}
		group := notionMigrationReportGroup{Key: kind.What, Say: countwords.Sprintf(text[kind.What], kind.Count), Count: kind.Count, Total: kind.Count}
		for _, place := range left.Places {
			if place.What == kind.What {
				group.Items = append(group.Items, workspaceImportBatchLeftOutPlace(place, titles[place.PageID]))
			}
		}
		group.Items = slices.DeleteFunc(group.Items, func(item string) bool { return item == "" })
		if len(group.Items) == 0 {
			group.One = group.Say
		}
		groups = append(groups, group)
	}
	if len(groups) == 0 {
		return ""
	}
	var body strings.Builder
	writeNotionMigrationReportGroups(func(format string, args ...any) { body.WriteString(fmt.Sprintf(format, args...) + "\n") }, language, 0, groups)
	return body.String()
}

// workspaceImportBatchLeftOutPlace is one of them: the page it is on and its
// own name.
func workspaceImportBatchLeftOutPlace(place workspaceImportLeftOut, title string) string {
	said := ""
	if place.PageID != "" {
		said = fmt.Sprintf("<mention-page url=\"%s\">%s</mention-page>", place.PageID, notionMarkdownEscaped.Replace(title))
	}
	if place.Name == "" {
		return said
	}
	return strings.TrimPrefix(said+" — "+workspaceImportBatchLogEscape(place.Name), " — ")
}
