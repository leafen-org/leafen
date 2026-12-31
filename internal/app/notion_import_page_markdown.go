package app

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// A move reads a page's "v2" Markdown, one request, for what Notion's block
// API doesn't tell: whether a plain heading holds blocks
// (notion_import_heading_children.go), the data source mentions its lines
// hold (notion_import_data_source_mentions.go), its tables' looks
// (notion_import_table_looks.go) and the pages the connection isn't on
// (notion_import_not_given_search.go). One reading serves all,
// remembered for the next listings of that page in the same job or
// scan; a page whose Markdown Notion refuses is not remembered. One it keeps
// failing to give while it answers all else is read without it.

// notionImportPageReading is what one reading of a page's Markdown tells.
type notionImportPageReading struct {
	// Holds is whether the page may hold blocks under a plain heading:
	// Markdown cut short, or with blocks Notion left out of it, may.
	Holds bool
	// Mentions are its lines' data source mentions, nil when it names none.
	Mentions *notionImportMarkdownMentions
	// NotGiven are the blocks it names without words or kind, nil when it
	// names none (notion_import_not_given_search.go).
	NotGiven *notionImportNotGivenReading
	// Tables are its simple tables with their looks; TablesCut says there may
	// be more, or that they couldn't be read (notion_import_table_looks.go).
	Tables    []notionImportMarkdownTable
	TablesCut bool
}

// notionImportPageMarkdown reads a page's "v2" Markdown, or remembers its
// reading, and says whether it asked Notion; refused, it holds and names
// nothing.
func notionImportPageMarkdown(
	ctx context.Context, client notionProviderClient, scope, pageID string,
) (reading notionImportPageReading, read bool, err error) {
	key := scope + "\x00" + pageID
	if known, found := notionImportPageReadings.get(key); found {
		return known, false, nil
	}
	answer := struct {
		Markdown        string   `json:"markdown"`
		Truncated       bool     `json:"truncated"`
		UnknownBlockIDs []string `json:"unknown_block_ids"`
	}{}
	err = client.requestVersion(ctx, notionProviderMarkdownAPIVersion, http.MethodGet,
		"/v1/pages/"+url.PathEscape(pageID)+"/markdown?markdown_version=v2", nil, &answer)
	if notionProviderRefused(err) {
		return notionImportPageReading{Holds: true, TablesCut: true}, true, nil
	}
	if err != nil {
		if notionImportPageReadings.failing(key) && client.answersBut(ctx, err) {
			reading = notionImportPageReading{Holds: true, TablesCut: true}
			notionImportPageReadings.put(key, reading)
			return reading, true, nil
		}
		return notionImportPageReading{}, true, err
	}
	reading.Holds = answer.Truncated || len(answer.UnknownBlockIDs) > 0 ||
		notionMarkdownHeadingHoldsTag.MatchString(answer.Markdown)
	if strings.Contains(answer.Markdown, notionMarkdownDataSourceAddress) {
		reading.Mentions = readNotionImportMarkdownMentions(answer.Markdown)
	}
	reading.NotGiven = readNotionImportNotGiven(answer.Markdown, answer.UnknownBlockIDs)
	tables, readable := readNotionImportMarkdownTables(answer.Markdown)
	reading.Tables, reading.TablesCut = tables, answer.Truncated || !readable
	notionImportPageReadings.put(key, reading)
	return reading, true, nil
}

// notionImportPageReadings remembers the readings of the pages read last: a
// page's listings follow one another, its blocks' and sub-pages' soon after.
// It holds so many pages, and so many lines of those naming data sources or
// pages not given;
// past either the oldest go.
var notionImportPageReadings = &notionImportPageReadingMemo{readings: map[string]notionImportPageReading{}}

const (
	notionImportPageReadingMemoSize  = 512
	notionImportPageReadingMemoLines = 200000
	// notionImportPageReadingTries is how many turns ask for a page's Markdown
	// that Notion fails to give, each some seconds, before they go on without.
	notionImportPageReadingTries = 3
)

type notionImportPageReadingMemo struct {
	sync.Mutex
	order    []string
	readings map[string]notionImportPageReading
	lines    int
	// tries are the turns that asked for a page's Markdown and got none.
	tries map[string]int
}

// failing notes that a page's Markdown didn't come, and says whether it was
// asked for often enough: a page Notion can't write out held the scan and the
// run at it with no end, everything else answered (2026-12-30).
func (memo *notionImportPageReadingMemo) failing(key string) bool {
	memo.Lock()
	defer memo.Unlock()
	if memo.tries == nil || len(memo.tries) > notionImportPageReadingMemoSize {
		memo.tries = map[string]int{}
	}
	memo.tries[key]++
	return memo.tries[key] >= notionImportPageReadingTries
}

// answersBut is whether Notion answers this connection, but for what failed so
// that it may pass: then what failed is that alone, and not Notion being down.
func (client notionProviderClient) answersBut(ctx context.Context, err error) bool {
	limited := (*notionProviderRateLimitError)(nil)
	if ctx.Err() != nil || errors.As(err, &limited) || !notionProviderMayPass(err) {
		return false
	}
	me := notionProviderUser{}
	return client.request(ctx, http.MethodGet, "/v1/users/me", nil, &me) == nil
}

func (memo *notionImportPageReadingMemo) get(key string) (notionImportPageReading, bool) {
	memo.Lock()
	defer memo.Unlock()
	reading, known := memo.readings[key]
	return reading, known
}

func (memo *notionImportPageReadingMemo) put(key string, reading notionImportPageReading) {
	memo.Lock()
	defer memo.Unlock()
	if was, known := memo.readings[key]; known {
		memo.lines -= was.lineCount()
	} else {
		memo.order = append(memo.order, key)
	}
	memo.readings[key] = reading
	delete(memo.tries, key)
	memo.lines += reading.lineCount()
	for len(memo.order) > 1 && (len(memo.order) > notionImportPageReadingMemoSize || memo.lines > notionImportPageReadingMemoLines) {
		memo.lines -= memo.readings[memo.order[0]].lineCount()
		delete(memo.readings, memo.order[0])
		memo.order = memo.order[1:]
	}
}

func (reading notionImportPageReading) lineCount() int {
	lines := 0
	if reading.Mentions != nil {
		lines += len(reading.Mentions.Lines)
	}
	if reading.NotGiven != nil {
		lines += len(reading.NotGiven.Lines)
	}
	for _, table := range reading.Tables {
		lines += len(table.Rows)
	}
	return lines
}
