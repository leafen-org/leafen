package app

// Each big stage of a move has a line for the person — the scan, the
// settings reading, the run's reading, making, comments and check — with the
// address where they watch it live, Leafen's import window, and its time left
// as it runs, in Leafen's words in Korean and English (for a person who reads
// another language the answer hands it over to carry into theirs,
// notion_migration_person_lines.go): told only of a field named link, agents
// sent the line without the address (2026-11-23). Who says it goes by when it
// comes (notion_migration_person_lines.go): the agent says the run's first
// line on the person's yes, ahead of its first call
// (notion_migration_confirm.go); every other stage starts while the agent's
// turn goes on, and Leafen tells the person of it itself — the import window
// shows it live, and the inbox and push say each stage of the run as the one
// before it ends (notion_migration_notices.go). An answer's stage_line is
// where the move is now, in the person's words for when they ask; while the
// run goes, its time left only with detail (mcp_notion_migration_status.go).

// notionMigrationStageLineWords is what each stage's line says has begun,
// in English and Korean.
var notionMigrationStageLineWords = map[string][2]string{
	notionMigrationStageScanning:  {"Leafen is reading your Notion’s structure now", "리펜이 지금 Notion의 구조를 읽고 있습니다"},
	notionMigrationStageFormats:   {"Leafen is reading how your Notion looks now", "리펜이 지금 Notion의 꾸밈을 읽고 있습니다"},
	notionMigrationStageReading:   {"The move has started: Leafen is reading Notion now", "옮기기를 시작했습니다. 지금 Notion을 읽고 있습니다"},
	notionMigrationStageCreating:  {"Notion is read: Leafen is making it now", "Notion을 다 읽었고, 지금 리펜에 만들고 있습니다"},
	notionMigrationStageComments:  {"The content is in: Leafen is moving the comments now", "내용은 다 들어왔고, 지금 댓글을 옮기고 있습니다"},
	notionMigrationStageVerifying: {"Leafen is checking the move against Notion now", "리펜이 지금 옮긴 것을 Notion과 대조하고 있습니다"},
}

// The stages a run's line is said for besides the run's own: the scan and
// the settings reading.
const (
	notionMigrationStageScanning = "scanning"
	notionMigrationStageFormats  = "formats"
)

// notionMigrationStageLine is a stage's line for a person who reads Leafen in
// language (personLanguageCode; Korean for Korean, English for any other —
// notionMigrationStageLinesLanguage), its live view's address left as
// notionMigrationLinkMark for the answer to name (notionMigrationNamesLink);
// "" for a stage without one.
func notionMigrationStageLine(language, stage string) string {
	return notionMigrationStageLineLeft(language, stage, 0, 0)
}

// notionMigrationStageLinesLanguage is the language a person's stage lines
// are in.
func notionMigrationStageLinesLanguage(language string) string {
	return textLanguageOfCode(language)
}

// notionMigrationStageLineLeft is a running stage's line with its time left
// (minutes; 0 for none), said by the share of its time gone (thousandths) as
// the import window and the notices say it (notionMigrationLeftWords): a
// running move is said as where it is and how long it still takes, so the
// address goes in that line (2026-11-23: agents sent the time left at each
// look, without the address).
func notionMigrationStageLineLeft(language, stage string, minutes, share int) string {
	return notionMigrationStageLineWith(language, stage, notionMigrationLeftWords(notionMigrationStageLinesLanguage(language), minutes, share))
}

// notionMigrationStageLineWith is a stage's line with its time left said
// as when says it ("" for none).
func notionMigrationStageLineWith(language, stage, when string) string {
	words, ok := notionMigrationStageLineWords[stage]
	if !ok {
		return ""
	}
	language = notionMigrationStageLinesLanguage(language)
	left := ""
	if when != "" {
		left = " · " + when
	}
	if language == accountLanguageKo {
		return words[1] + left + ". 진행 상황은 리펜 가져오기 창에서 실시간으로 보실 수 있습니다: " + notionMigrationLinkMark
	}
	return words[0] + left + ". You can watch it live in Leafen’s import window: " + notionMigrationLinkMark
}

// notionMigrationStageLineSaid is what an answer read while a stage goes
// says of its stage_line, for a person who reads Leafen in language: where the
// move is now, the line for when they ask, handed over as every line of
// Leafen's for the person is (notion_migration_person_lines.go). Nothing of it
// is left to do as the stage starts: Leafen tells them itself.
func notionMigrationStageLineSaid(language string) string {
	said := "in Leafen's words, in their language"
	if !notionMigrationLineOwn(language, notionMigrationStageLinesLanguage(language)) {
		said = "in Leafen's words in English, carried into their language"
	}
	return "stage_line is where the move is now with the address of their live view, " + said + ", for when they ask"
}

// notionMigrationStageLineHolds is why a stage's line carries the address of
// the live view.
const notionMigrationStageLineHolds = "each line to them on the move carries the address of their live view, so they open the view from the line they read, whatever was said before"

// notionMigrationStageLineIn is the stage_line of an answer about a
// migration: the line of the stage it is in now, as its status reads it
// (notionMigrationStatusStage), its address named, with the time left where
// the stage has one (minutes, 0 for none, of a run share thousandths gone) —
// "" before any stage of it starts,
// while its plan waits on the person, and once it is done or stopped. Every
// answer about a migration takes its line here and the settings reading its
// own as it starts it (notion_migration_formats_read.go), so no answer says a
// stage the move is not in (2026-11-24: the sources' answer, before any
// migration was started, already said Leafen was reading the structure).
func notionMigrationStageLineIn(language string, migration notionMigration, job *notionImportJob, link string, minutes, share int) string {
	return notionMigrationStageLineOf(language, notionMigrationStatusStage(migration, job), link, minutes, share)
}

// notionMigrationStageLineOf is an answer's stage_line, its address named,
// with the time left where the stage has one (minutes, 0 for none, of a run
// share thousandths gone).
func notionMigrationStageLineOf(language, stage, link string, minutes, share int) string {
	if link == "" {
		return ""
	}
	return notionMigrationNamesLink(notionMigrationStageLineLeft(language, stage, minutes, share), link)
}
