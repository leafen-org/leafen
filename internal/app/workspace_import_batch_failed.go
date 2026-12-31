package app

import (
	"fmt"
	"sort"
	"strings"
)

// A batch's log page says how many of its documents didn't come in and why,
// so a batch that ended with some of them failed never reads as all in
// (2026-12-06: a ZIP whose remaining 506 documents all failed as in the
// trash left a page saying only "✅ 페이지 100개를 가져왔습니다."). Each one's
// why is the words it failed with, or, for one refused with a code alone,
// what that code means for an import, as the import screen says it
// (workspaceImportBatchItemNote).

var workspaceImportBatchFailedText = map[string]map[string]string{
	accountLanguageKo: {
		"failed":                         "가져오지 못한 문서 %d개:",
		errorCodePageInTrash:             "가져올 곳의 페이지가 휴지통에 있어 가져오지 않았습니다.",
		errorCodePageNotFound:            "가져올 곳의 페이지가 영구 삭제되어 가져오지 않았습니다.",
		errorCodeWorkspaceImportFileGone: "서버에 올린 파일이 남아 있지 않아 가져오지 못했습니다. 서버를 옮기거나 백업에서 되돌린 뒤에는 이런 일이 있을 수 있습니다. 다시 가져오세요.",
		"other":                          "가져오는 중 문제가 생겨 가져오지 않았습니다(%s).",
	},
	accountLanguageEn: {
		"failed":                         "Documents that didn’t come in: %d.",
		errorCodePageInTrash:             "The page this goes into is in Trash, so it wasn’t imported.",
		errorCodePageNotFound:            "The page this goes into was deleted for good, so it wasn’t imported.",
		errorCodeWorkspaceImportFileGone: "The file sent to the server isn’t there any more, so it wasn’t imported. This can happen after the server moved or was restored from a backup. Import it again.",
		"other":                          "Something stopped it from being imported (%s).",
	},
}

func workspaceImportBatchFailedWords(language string) map[string]string {
	if words, ok := workspaceImportBatchFailedText[language]; ok {
		return words
	}
	return workspaceImportBatchFailedText[accountLanguageEn]
}

// workspaceImportBatchItemReason is why a document didn't come in, in the
// log's language; "" for one that failed with nothing said.
func workspaceImportBatchItemReason(language string, item workspaceImportBatchLogItem) string {
	if message := strings.TrimSpace(item.Message); message != "" {
		return message
	}
	words := workspaceImportBatchFailedWords(language)
	switch {
	case item.ErrorCode == "":
		return ""
	case words[item.ErrorCode] != "":
		return words[item.ErrorCode]
	}
	return fmt.Sprintf(words["other"], item.ErrorCode)
}

// workspaceImportBatchFailedList is the log's lines saying how many of the
// batch's documents failed, then each reason with how many it held, the one
// most give first (as the import screen names it, then in the order first
// met), a tab in, as a box holds them; "" when none failed.
func workspaceImportBatchFailedList(language string, items []workspaceImportBatchLogItem) string {
	failed, reasons, counts := 0, []string{}, map[string]int{}
	for _, item := range items {
		if item.Kind == workspaceImportBatchItemKindFolder || item.State != workspaceImportBatchItemFailed {
			continue
		}
		failed++
		reason := workspaceImportBatchItemReason(language, item)
		if reason == "" {
			continue
		}
		if counts[reason] == 0 {
			reasons = append(reasons, reason)
		}
		counts[reason]++
	}
	if failed == 0 {
		return ""
	}
	sort.SliceStable(reasons, func(i, j int) bool { return counts[reasons[i]] > counts[reasons[j]] })
	var lines strings.Builder
	lines.WriteString("\t" + fmt.Sprintf(workspaceImportBatchFailedWords(language)["failed"], failed) + "\n")
	for _, reason := range reasons {
		lines.WriteString(fmt.Sprintf("\t- %s (%d)\n", workspaceImportBatchLogEscape(reason), counts[reason]))
	}
	return lines.String()
}
