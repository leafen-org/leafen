package app

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A row's url and a relation's values are pages' addresses as fetch gives
// them (mcpPageURL): /pages/ and the ID, at the address the connection
// reached. A query kept from before — an agent's notes, a saved query, a
// program's — may name the same page by another address of it: /p/ID as the
// server gave it before, the ID with its dashes or after the page's title as
// the public API's url has it, at another of the server's addresses
// (serverOwnAddresses). A page's address in a text of the query, or in a text
// given in params, is read as the one the columns hold, so the query finds
// the rows it names instead of none, and its answer's warnings say so.
//
// A text or URL property holds an address as a person wrote it, and one
// standing with such a column (databaseSQLColumnsBeside) is asked for as
// written; so is one standing with no column known here — a name the query
// gives, json_each's value — that some row's text holds as written.
//
// Which rows' texts hold is read once for all the addresses of a query, when
// its rows are all taken and before it runs, outside the transaction it runs
// in (queryMCPDataSourceSQL): that one holds the database's one writer, and a
// query may name thousands of addresses over sixteen megabytes of rows. What
// the answer says of them is kept with the query's job, and said with the
// first window of its results alone, whichever call that window comes with.

// databaseSQLPageAddressPattern is a page's address in a text of a query, a
// whole one or a path alone: the server's address, or none, and the ID, or
// what is written of it, after either form's prefix.
var databaseSQLPageAddressPattern = regexp.MustCompile(`(https?://[A-Za-z0-9.\-:\[\]]+)?(?:/p/|/pages/)([A-Za-z0-9_-]*)`)

// databaseSQLPageAddressWarningsMost is how many of a query's addresses its
// answer says one by one, the rest by how many they are: a query may name
// thousands, and the answer is an agent's to read.
const databaseSQLPageAddressWarningsMost = 5

// databaseSQLPageAddress is an address a query names a page by, the one its
// columns hold for that page, and whether the query reads it as written.
type databaseSQLPageAddress struct {
	written, held string
	kept          bool
}

// databaseSQLPageAddressReading is the query of one job with the pages it
// names by the addresses its columns hold, and what its answer says of them.
type databaseSQLPageAddressReading struct {
	jobID    string
	plan     databaseSQLQueryPlan
	warnings []string
}

// databaseSQLNamesPages is whether a text of a query, or one given in
// params, may hold a page's address.
func databaseSQLNamesPages(plan databaseSQLQueryPlan) bool {
	return slices.ContainsFunc(plan.Tokens, func(token databaseSQLToken) bool {
		return token.Kind == databaseSQLTokenString && databaseSQLTextNamesPages(token.Text)
	}) || slices.ContainsFunc(plan.Params, func(param any) bool {
		text, ok := param.(string)
		return ok && databaseSQLTextNamesPages(text)
	})
}

func databaseSQLTextNamesPages(text string) bool {
	return strings.Contains(text, pagePathPrefix) || strings.Contains(text, PagesEntrancePath+"/")
}

// databaseSQLPageAddressReader reads the page addresses of one query.
type databaseSQLPageAddressReader struct {
	app       core.App
	authority mcpAuthority
	own       func() map[string]bool
	// held is each address's, by how it is written, worked out once.
	held map[string]string
	// sought are the addresses to look for in the rows' texts as written, and
	// whether one holds each.
	sought map[string]bool
	// shapes are how long each of those is before its path and from there on.
	shapes map[databaseSQLPageAddressShape]bool
}

type databaseSQLPageAddressShape struct{ before, path int }

// databaseSQLPageAddressText is a text of the query: the token at token, or
// the value it takes of params, param its place there, and the addresses in
// it another than its columns hold.
type databaseSQLPageAddressText struct {
	token, param int
	text         string
	mentions     []databaseSQLPageAddressMention
}

// databaseSQLPageAddressMention is where an address stands in its text, and
// whether no column known here stands with it.
type databaseSQLPageAddressMention struct {
	from, to int
	address  databaseSQLPageAddress
	alone    bool
}

// readDatabaseSQLPageAddresses reads a query's page addresses, its rows all
// taken (jobID), in as long as a query may run.
func readDatabaseSQLPageAddresses(
	ctx context.Context, app core.App, authority mcpAuthority, jobID string, authorized databaseSQLAuthorizedPlan,
) (databaseSQLPageAddressReading, error) {
	reading := databaseSQLPageAddressReading{jobID: jobID, plan: authorized.Plan}
	limited, cancel := context.WithTimeout(ctx, databaseSQLExecutionTimeout)
	defer cancel()
	reader := databaseSQLPageAddressReader{
		app: app, authority: authority, held: map[string]string{}, sought: map[string]bool{}, shapes: map[databaseSQLPageAddressShape]bool{},
	}
	reader.own = sync.OnceValue(func() map[string]bool {
		own := serverOwnAddresses(app)
		if origin, err := mcpServerURL(authority.Resource, ""); err == nil {
			own[addressKey(origin)] = true
		}
		return own
	})
	texts := reader.texts(limited, authorized)
	err := limited.Err()
	if err == nil {
		err = reader.readRows(limited, jobID)
	}
	if ctx.Err() != nil {
		return reading, ctx.Err()
	}
	if limited.Err() != nil {
		return reading, errDatabaseSQLQueryResourceLimit
	}
	if err != nil {
		return reading, err
	}
	reading.plan.Tokens, reading.plan.Params = slices.Clone(reading.plan.Tokens), slices.Clone(reading.plan.Params)
	said := map[databaseSQLPageAddress]bool{}
	for _, text := range texts {
		read, from := strings.Builder{}, 0
		for _, mention := range text.mentions {
			address := mention.address
			address.kept = mention.alone && reader.sought[address.written]
			if !said[address] {
				if said[address] = true; len(said) <= databaseSQLPageAddressWarningsMost {
					reading.warnings = append(reading.warnings, databaseSQLPageAddressWarning(address))
				}
			}
			if !address.kept {
				read.WriteString(text.text[from:mention.from] + address.held)
				from = mention.to
			}
		}
		read.WriteString(text.text[from:])
		if text.param < 0 {
			reading.plan.Tokens[text.token].Text = read.String()
		} else {
			reading.plan.Params[text.param] = read.String()
		}
	}
	if more := len(said) - databaseSQLPageAddressWarningsMost; more > 0 {
		reading.warnings = append(reading.warnings, fmt.Sprintf(
			"%d more of the query's addresses name pages by another address than the url column and relation columns hold, and were read the same way", more))
	}
	return reading, nil
}

// texts are the query's texts holding addresses other than its columns',
// those to look for in its rows noted (sought), or as many as ctx lasts for.
func (reader *databaseSQLPageAddressReader) texts(ctx context.Context, authorized databaseSQLAuthorizedPlan) []databaseSQLPageAddressText {
	texts, ordinal := []databaseSQLPageAddressText{}, 0
	beside := databaseSQLColumnsBeside(authorized)
	for index, token := range authorized.Plan.Tokens {
		text := databaseSQLPageAddressText{token: index, param: -1, text: token.Text}
		switch token.Kind {
		case databaseSQLTokenString:
		case databaseSQLTokenParameter:
			text.param, text.text = ordinal, ""
			if ordinal < len(authorized.Plan.Params) {
				text.text, _ = authorized.Plan.Params[ordinal].(string)
			}
			ordinal++
		default:
			continue
		}
		if !databaseSQLTextNamesPages(text.text) || beside[index].known && !beside[index].pages {
			continue
		}
		text.mentions = reader.mentions(ctx, text.text, !beside[index].known)
		if ctx.Err() != nil {
			return texts
		}
		if len(text.mentions) > 0 {
			texts = append(texts, text)
		}
	}
	return texts
}

// mentions are the addresses in a text other than the columns hold.
func (reader *databaseSQLPageAddressReader) mentions(ctx context.Context, text string, alone bool) []databaseSQLPageAddressMention {
	mentions := []databaseSQLPageAddressMention{}
	for _, at := range databaseSQLPageAddressPattern.FindAllStringSubmatchIndex(text, -1) {
		if ctx.Err() != nil {
			return mentions
		}
		written, path, origin := text[at[0]:at[1]], at[0], ""
		if at[2] >= 0 {
			origin, path = text[at[2]:at[3]], at[3]
		} else if at[0] > 0 && !strings.ContainsRune(` %*"'[(,`, rune(text[at[0]-1])) {
			continue // a path of another address
		}
		held, known := reader.held[written]
		if !known {
			held = reader.columnsHold(origin, text[path:at[1]], text[at[4]:at[5]])
			reader.held[written] = held
		}
		if held == written {
			continue
		}
		if alone {
			reader.sought[written] = false
			reader.shapes[databaseSQLPageAddressShape{before: len(origin), path: at[1] - path}] = true
		}
		mentions = append(mentions, databaseSQLPageAddressMention{
			from: at[0], to: at[1], address: databaseSQLPageAddress{written: written, held: held}, alone: alone,
		})
	}
	return mentions
}

// columnsHold is the address the columns hold for the page an address names:
// by the server's address it is at, or none, its path and the ID in it — the
// page's (mcpLocalID), the beginning of one in a LIKE pattern, or none, as
// it is; the address as written for one that is no page's here.
func (reader *databaseSQLPageAddressReader) columnsHold(origin, path, id string) string {
	if origin != "" && !reader.own()[addressKey(origin)] || id == "" && origin == "" || id != "" && !pagesPageAddress(path) {
		return origin + path
	}
	const none = "x"
	named := cmpOr(id, none)
	if local := mcpLocalID(reader.app, named); id != "" && !strings.Contains(local, "://") {
		named = local
	}
	held := mcpPageURL(reader.authority, named)
	if id == "" {
		held = strings.TrimSuffix(held, none)
	}
	if _, at, whole := strings.Cut(held, "://"); origin == "" && whole {
		held = at[strings.IndexByte(at, '/'):]
	}
	return held
}

// readRows finds which of the addresses some row of the query holds in a
// text as written, reading its rows once for them all; the columns of pages'
// addresses hold none so. An address is looked for wherever a page's path
// begins in a row, as long as one of them is.
func (reader *databaseSQLPageAddressReader) readRows(ctx context.Context, jobID string) error {
	left := len(reader.sought)
	if left == 0 {
		return nil
	}
	rows, err := reader.app.ConcurrentDB().NewQuery(`
		SELECT [[row_json]] FROM {{leafen_database_sql_query_rows}} WHERE [[job_id]] = {:jobId}
	`).Bind(dbx.Params{"jobId": jobID}).WithContext(ctx).Rows()
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for left > 0 && rows.Next() {
		row := ""
		if err := rows.Scan(&row); err != nil {
			return err
		}
		for at := 0; left > 0 && ctx.Err() == nil; at++ {
			next := strings.Index(row[at:], "/p")
			if next < 0 {
				break
			}
			at += next
			if !strings.HasPrefix(row[at:], pagePathPrefix) && !strings.HasPrefix(row[at:], PagesEntrancePath+"/") {
				continue
			}
			for shape := range reader.shapes {
				if shape.before > at || shape.path > len(row)-at {
					continue
				}
				written := row[at-shape.before : at+shape.path]
				if found, asked := reader.sought[written]; asked && !found {
					reader.sought[written] = true
					left--
				}
			}
		}
	}
	return rows.Err()
}

// databaseSQLPageAddressStops are the words a part of a query's condition
// doesn't go past.
var databaseSQLPageAddressStops = map[string]bool{
	"AND": true, "OR": true, "WHERE": true, "ON": true, "HAVING": true, "SELECT": true, "FROM": true, "JOIN": true, "BY": true,
	"CASE": true, "WHEN": true, "THEN": true, "ELSE": true, "END": true, "UNION": true, "INTERSECT": true, "EXCEPT": true, "LIMIT": true,
}

// databaseSQLColumn is whether there is a column of the query's sources, and
// whether each it may be holds pages' addresses: a source's url or a
// relation's.
type databaseSQLColumn struct{ known, pages bool }

// databaseSQLColumnsBeside is, for each token of a query, the column a value
// there is asked of — the nearest named before it in its part of the
// condition, else after it (url = ?, "Client" LIKE '%…%', url IN (…),
// instr("Client", ?)). A name the query gives with AS is its own, of no
// column known here.
func databaseSQLColumnsBeside(authorized databaseSQLAuthorizedPlan) []databaseSQLColumn {
	tokens := authorized.Plan.Tokens
	columns, named := databaseSQLColumnsByName(authorized.Sources), databaseSQLNamedWithAs(tokens)
	listed := databaseSQLListCommas(tokens)
	// past is the column nearest beyond a token, given the one nearest
	// beyond the next: none past what ends the part.
	past := func(at int, beyond databaseSQLColumn, listed bool) databaseSQLColumn {
		token := tokens[at]
		switch {
		case token.Kind == databaseSQLTokenWord && databaseSQLPageAddressStops[token.Text], token.Kind == databaseSQLTokenComma && !listed:
			return databaseSQLColumn{}
		case token.Kind != databaseSQLTokenWord && token.Kind != databaseSQLTokenQuotedIdentifier:
			return beyond
		}
		if name := databaseSQLTableName(token); columns[name].known && !named[name] {
			return columns[name]
		}
		return beyond
	}
	beside := make([]databaseSQLColumn, len(tokens))
	for at := 1; at < len(tokens); at++ {
		beside[at] = past(at-1, beside[at-1], listed[at-1])
	}
	after := databaseSQLColumn{}
	for at := len(tokens) - 2; at >= 0; at-- {
		after = past(at+1, after, false)
		if !beside[at].known {
			beside[at] = after
		}
	}
	return beside
}

// databaseSQLListCommas is, for each token, whether it is a comma parting
// the values of a list or a function in parentheses, not a SELECT's columns.
func databaseSQLListCommas(tokens []databaseSQLToken) []bool {
	listed := make([]bool, len(tokens))
	// For each parenthesis open, whether it is a list's still.
	lists := []bool{}
	for at, token := range tokens {
		switch {
		case token.Kind == databaseSQLTokenLeftParen:
			lists = append(lists, true)
		case token.Kind == databaseSQLTokenRightParen && len(lists) > 0:
			lists = lists[:len(lists)-1]
		case token.Kind == databaseSQLTokenWord && databaseSQLPageAddressStops[token.Text] && len(lists) > 0:
			lists[len(lists)-1] = false
		case token.Kind == databaseSQLTokenComma && len(lists) > 0:
			listed[at] = lists[len(lists)-1]
		}
	}
	return listed
}

// databaseSQLColumnsByName are the columns of a query's sources by name.
func databaseSQLColumnsByName(sources []databaseSQLAuthorizedSource) map[string]databaseSQLColumn {
	columns := map[string]databaseSQLColumn{}
	for _, source := range sources {
		for _, each := range source.Columns {
			pages := each.Synthetic && each.Name == databaseSQLSyntheticURLColumn || each.PropertyType == graphValueTypeRelation
			for _, name := range []string{each.Name, each.Written} {
				if name == "" {
					continue
				}
				folded := databaseSQLFoldName(name)
				columns[folded] = databaseSQLColumn{known: true, pages: pages && (columns[folded].pages || !columns[folded].known)}
			}
		}
	}
	return columns
}

// databaseSQLPageAddressWarning says which page a query named by another
// address than its columns hold.
func databaseSQLPageAddressWarning(address databaseSQLPageAddress) string {
	read := "the query's " + address.written + " was read as that"
	if address.kept {
		read = "the query's " + address.written + " was read as written, which a row's text holds"
	}
	return fmt.Sprintf("the url column and relation columns hold a page's address as %s; %s", address.held, read)
}

// databaseSQLStoredRequest is a query as its job keeps it.
type databaseSQLStoredRequest struct {
	Query          string   `json:"query"`
	Params         []any    `json:"params"`
	DataSourceURLs []string `json:"dataSourceUrls"`
	// What the answer says of the addresses in it, once it ran
	// (keepDatabaseSQLQueryWarnings).
	Warnings []string `json:"warnings,omitempty"`
}

// keepDatabaseSQLQueryWarnings keeps with a query's job what its answer says
// of the addresses in it.
func keepDatabaseSQLQueryWarnings(app core.App, job storedDatabaseSQLQueryJob, warnings []string) (storedDatabaseSQLQueryJob, error) {
	if len(warnings) == 0 {
		return job, nil
	}
	request := map[string]json.RawMessage{}
	if err := json.Unmarshal([]byte(job.RequestJSON), &request); err != nil {
		return job, err
	}
	said, err := json.Marshal(warnings)
	if err != nil {
		return job, err
	}
	request["warnings"] = said
	encoded, err := json.Marshal(request)
	if err != nil {
		return job, err
	}
	job.RequestJSON = string(encoded)
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_database_sql_query_jobs}} SET [[request_json]] = {:request} WHERE [[id]] = {:jobId}
	`).Bind(dbx.Params{"request": job.RequestJSON, "jobId": job.ID}).Execute()
	return job, err
}

// withDatabaseSQLPageAddressWarnings is a query's answer with its
// comparisons' warnings (withDatabaseSQLComparisonWarnings) and, finished,
// which pages it named by another address than its columns hold. from is the
// result its window starts at: a window after the first says none of it
// again.
func withDatabaseSQLPageAddressWarnings(
	job storedDatabaseSQLQueryJob, authorized databaseSQLAuthorizedPlan, output notionMCPQueryDataSourcesOutput, from int,
) notionMCPQueryDataSourcesOutput {
	if from > 0 {
		return output
	}
	output = withDatabaseSQLComparisonWarnings(output, authorized)
	if job.State != databaseSQLQueryStateReady {
		return output
	}
	request := databaseSQLStoredRequest{}
	// dropped read: the query's rows stand; only the words about its addresses are left out
	if err := json.Unmarshal([]byte(job.RequestJSON), &request); err != nil {
		return output
	}
	output.Warnings = append(output.Warnings, request.Warnings...)
	return output
}
