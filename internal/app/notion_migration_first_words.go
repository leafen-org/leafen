package app

import (
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The guide's first words — the road, why this road, nothing moves before
// they approve, how long, when the agent needs the person — lead what the
// agent says about a move, ahead of whatever the sources answer has it do
// with the person (2026-11-16: two of three logged-in agents read the guide,
// then went straight to part 1's first step, which the answer with no
// connection handed them). Leafen words them (the import screen's catalog,
// importDialog handoff.firstWords) and they come where the agent is talking
// to the person anyway (2026-11-21, the real Claude Code 2.1.330 on the
// Windows test machine, five conversations begun by connecting it from the
// import screen's text: after the person's /reload-plugins and ‘continue’ it
// read the guide and sources and went straight to Notion's first step,
// whether the next asked for the points "if you haven't yet told the
// person", spelled them out unconditionally, or gave them as words to say —
// while a conversation the person began with the move had all five, and the
// connection report said every line the text asked for). So:
//   - the import screen's move text, at the end of the connection text, has
//     the agent say them in the answer that reports its connection, before
//     it asks for /reload-plugins (and in its first answer when it is
//     connected already);
//   - the start offered once connected (agentStartAsk, setup status's start,
//     the web's agentPrompt startInChat) tells them in its question, so the
//     person knows how a move goes before choosing it (the same day, a move
//     the person chose after connecting had them once in two walks with
//     sources alone, and part of them when they were for the answer after
//     the choice);
//   - a move's first sources answer for a connection in a workspace, once in
//     notionMigrationFirstWordsAgain, leads its next with them, for the first
//     message to the person about the move unless said already in the
//     conversation: the steps with them to connect Notion where there is no
//     connection yet, else the one question, which carries every point as it
//     stands then (notion_migration_confirm.go). Said "first, before the steps
//     below" with a connection there, nothing came to the person before the
//     question: the agents kept the words to their own thinking and went on
//     to start the scan (2026-12-01, isolated agent runs in Korean and
//     Japanese; notion_migration_person_lines.go).
// The guide's "Your first words" says the same order.

// notionMigrationFirstWordsNext leads a sources answer's next with the first
// words, in the language the person's Leafen shows, as the import screen's
// catalog words them (importDialog handoff.firstWords, generated into
// notion_import_steps.generated.go): Leafen words them, as it words what to
// tell after connecting (claudeCodeReloadTell), since the agent that skipped
// the points it was to compose said those words as they were. The look
// Notion's API doesn't give is matched only by an agent that can see Notion
// in a browser, so the words say both ways.
// They come as the answer's first_words, beside next, which names them:
// inside next, five agents told what was left to do went on to the steps
// below without them (2026-11-23).
func notionMigrationFirstWords(app core.App, ownerID string) string {
	return notionImportWords(personLanguageCode(app, ownerID, nil)).FirstWords
}

// notionMigrationFirstWordsIn is the language a person's first words are in
// (language is theirs, by personLanguageCode): theirs where the import
// screen's catalog has them in it, else English, which the generated words
// give a language without its own.
func notionMigrationFirstWordsIn(language string) string {
	words, found := notionImportPersonTexts[language]
	if found && (language == accountLanguageEn || words.FirstWords != notionImportPersonTexts[accountLanguageEn].FirstWords) {
		return language
	}
	return accountLanguageEn
}

// notionMigrationFirstWordsNextFor is what a sources answer's next says of
// its first_words, ahead of its own next, for a person who reads Leafen in
// language: the words to send where they are in it, else what they say to
// carry into it (notion_migration_person_lines.go). To an agent that read
// the guide's start lately (read), whose "Your first words" says when they
// go, it only names them (notion_migration_guide_read.go).
func notionMigrationFirstWordsNextFor(language string, read bool) string {
	in := notionMigrationFirstWordsIn(language)
	if read {
		words := "in the person's language"
		if !notionMigrationLineOwn(language, in) {
			words = "in English, Leafen's import screen having none in the person's language"
		}
		return "first_words is the guide's \"Your first words\" as Leafen words them, " + words + ". Then: "
	}
	if notionMigrationLineOwn(language, in) {
		return notionMigrationFirstWordsNext
	}
	return "first_words is how a move goes, as Leafen's import screen words it in English: the screen has no words of its own for it in the person's language. " +
		notionMigrationFirstWordsLeft + notionMigrationFieldToPerson(language, in, "first_words") + ", the road their move takes. Then: "
}

// notionMigrationFirstWordsNext is what a sources answer's next says of its
// first_words, ahead of its own next, where they are in the person's
// language.
const notionMigrationFirstWordsNext = "first_words is how a move goes, as Leafen's import screen words it in the person's language. " +
	notionMigrationFirstWordsLeft + "first_words to the person, the road their move takes. Then: "

// notionMigrationFirstWordsLeft is when the first words are left to do: in
// the first message to the person about the move.
const notionMigrationFirstWordsLeft = "Left to do in your first message to the person about the move — the steps below with them where there are any, " +
	"else the one question, which carries every point as it stands then — unless this conversation told them already (what was said while connecting to Leafen isn't it): "

// How long a connection's first words count as said: a move is read,
// planned and run within it, and one begun later hears them again. They are
// said to the person, whichever of their workspaces the agent asks in
// (2026-12-11: an agent asking the sources of each of two workspaces had
// them in both answers, and named them said again and again).
const notionMigrationFirstWordsAgain = 12 * time.Hour

// notionMigrationFirstWordsSaid holds when each connection was last asked
// for them.
var notionMigrationFirstWordsSaid sync.Map

// notionMigrationFirstWordsGiven reports whether a sources answer gave this
// connection the first words lately, without counting them asked: the one
// question it asks then names their points and leaves the words out
// (notion_migration_confirm.go).
func notionMigrationFirstWordsGiven(connectionID string) bool {
	if connectionID == "" {
		return false
	}
	said, found := notionMigrationFirstWordsSaid.Load(connectionID)
	return found && time.Since(said.(time.Time)) < notionMigrationFirstWordsAgain
}

// notionMigrationFirstWordsDue reports whether the sources answer for this
// connection asks for the first words, and counts them asked when it does.
func notionMigrationFirstWordsDue(connectionID string) bool {
	key := connectionID
	now := time.Now()
	if said, found := notionMigrationFirstWordsSaid.Load(key); found && now.Sub(said.(time.Time)) < notionMigrationFirstWordsAgain {
		return false
	}
	notionMigrationFirstWordsSaid.Store(key, now)
	return true
}
