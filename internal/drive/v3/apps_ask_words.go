package v3

import (
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/meant"
)

// organizationWords are what an administrator is asked of their agent's
// changes to the organization, which the agent puts to them in their
// conversation. What an installed app asks its person on a screen of
// Leafen's has its words in every language the screens speak (internal/meant).
var organizationWords = map[string]map[string]string{
	delivery.Korean: {
		"sharesImport": "가져온 파일을 전처럼 공유", "sharesMigration": "이전한 파일을 전처럼 공유", "org.changes": "조직 관리 설정 변경", "org.movesUser": "사용자를 다른 조직 단위로 이동",
		"org.deletesUnit": "조직 단위 삭제", "org.renames": "조직 이름 변경", "org.sets": "드라이브 설정 변경", "org.resets": "드라이브 설정을 상위 단위의 값으로 되돌리기",
		"org.ordersGroups": "그룹 우선순위 변경", "org.setsDomains": "허용된 도메인 변경", "org.savesDirectory": "맞춤 디렉토리 저장", "org.deletesDirectory": "맞춤 디렉토리 삭제",
		"org.savesAudience": "공유 대상 그룹 저장", "org.deletesAudience": "공유 대상 그룹 삭제", "org.transfers": "한 사람의 파일 소유권을 모두 이전",
		"org.movesDrive": "공유 드라이브를 다른 조직 단위로 이동", "org.savesEditor": "외부 편집기 설정 저장", "org.setsTemplate": "기본 템플릿 지정", "org.syncsTemplate": "기본 템플릿 동기화",
		"org.deletesLabel": "라벨 삭제", "org.labelUsers": "라벨 사용 권한 변경", "org.savesRule": "데이터 보호 규칙 저장", "org.deletesRule": "데이터 보호 규칙 삭제",
		"org.savesDetector": "감지기 저장", "org.deletesDetector": "감지기 삭제", "org.turnsTrust": "신뢰 규칙 사용 여부 변경", "org.savesTrust": "신뢰 규칙 저장",
		"org.deletesTrust": "신뢰 규칙 삭제", "org.savesRetention": "보관 규칙 저장", "org.deletesRetention": "보관 규칙 삭제", "org.turnsMatter": "법적 사안 상태 변경",
		"org.deletesMatter": "법적 사안 삭제", "org.savesHold": "보존 조치 저장", "org.deletesHold": "보존 조치 삭제", "org.exports": "법적 사안의 파일 내보내기",
		"org.deletesExport": "내보낸 파일 삭제",
	},
	delivery.English: {
		"sharesImport": "Share imported files as they were", "sharesMigration": "Share migrated files as they were",
		"org.changes": "Change the organization’s settings", "org.movesUser": "Move a person to another org unit", "org.deletesUnit": "Delete an org unit",
		"org.renames": "Rename the organization", "org.sets": "Change a Drive setting", "org.resets": "Reset a Drive setting to the unit above",
		"org.ordersGroups": "Change the order of groups", "org.setsDomains": "Change the allowlisted domains",
		"org.savesDirectory": "Save a custom directory", "org.deletesDirectory": "Delete a custom directory", "org.savesAudience": "Save a target audience",
		"org.deletesAudience": "Delete a target audience", "org.transfers": "Transfer the ownership of all of a person’s files",
		"org.movesDrive": "Move a shared drive to another org unit", "org.savesEditor": "Save an outside editor’s settings",
		"org.setsTemplate": "Make a default template", "org.syncsTemplate": "Sync a default template", "org.deletesLabel": "Delete a label",
		"org.labelUsers": "Change who may use a label", "org.savesRule": "Save a data protection rule", "org.deletesRule": "Delete a data protection rule",
		"org.savesDetector": "Save a detector", "org.deletesDetector": "Delete a detector", "org.turnsTrust": "Turn the trust rules on or off",
		"org.savesTrust": "Save a trust rule", "org.deletesTrust": "Delete a trust rule", "org.savesRetention": "Save a retention rule",
		"org.deletesRetention": "Delete a retention rule", "org.turnsMatter": "Change a legal matter’s state", "org.deletesMatter": "Delete a legal matter",
		"org.savesHold": "Save a hold", "org.deletesHold": "Delete a hold", "org.exports": "Export a legal matter’s files",
		"org.deletesExport": "Delete an export",
	},
}

// organization is what such a change does, in the question's language.
func (asking *asking) organization(word string) meant.Line {
	return meant.Plain(organizationWords[asking.language][word])
}
