package app

import (
	"fmt"
	"sync"
	"time"
)

// Which parts of the guide a connection read: the step answer that would say
// again what a part it read lately says — the sources answer with no
// connection, section 1's way to connect Notion (part start); the one
// question's, its "Ask once" (part plan); a done run's, the report's order
// of section 6 (part run) — names it in brief, with the fields this answer
// has, and in full to a connection that didn't read it (2026-12-11: agents
// read section 1's connecting steps in the guide and again, nearly word for
// word, in the sources answer a minute later, and the one question's and the
// report's paragraphs after their parts, and named the same instructions said
// again and again). Lately is within the time a connection's first words
// count as said (notionMigrationFirstWordsAgain); a conversation that hasn't
// the part, as a new one of the same connection may not, reads it again from
// the part the brief names.

// notionMigrationGuideReadAt holds when each connection last read each part,
// keyed by connection and part.
var notionMigrationGuideReadAt sync.Map

// noteNotionMigrationGuideRead counts a part of the guide read by a
// connection; the whole guide counts every part.
func noteNotionMigrationGuideRead(connectionID, part string) {
	if connectionID == "" {
		return
	}
	now := time.Now()
	if part != notionMigrationGuidePartAll {
		notionMigrationGuideReadAt.Store(connectionID+"\x00"+part, now)
		return
	}
	for _, each := range notionMigrationGuideParts {
		notionMigrationGuideReadAt.Store(connectionID+"\x00"+each.name, now)
	}
}

// notionMigrationGuideReadBy says whether a connection read a part of the
// guide lately.
func notionMigrationGuideReadBy(connectionID, part string) bool {
	read, found := notionMigrationGuideReadAt.Load(connectionID + "\x00" + part)
	return found && time.Since(read.(time.Time)) < notionMigrationFirstWordsAgain
}

// notionMigrationGuideReadAgain is where a brief answer's paragraph is in
// full, for a conversation that hasn't the part.
func notionMigrationGuideReadAgain(part string) string {
	return fmt.Sprintf("(leafen_notion_migration_guide {\"part\": %q} again if this conversation hasn't it)", part)
}
