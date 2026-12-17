package app

import (
	"context"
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
// standing with such a column (databaseSQLColumnBeside) is asked for as
// written; so is one standing with no column known here — a name the query
// gives, json_each's value — that some row's text holds as written.

// databaseSQLPageAddressPattern is a page's address in a text of a query, a
// whole one or a path alone: the server's address, or none, and the ID, or
// what is written of it, after either form's prefix.
var databaseSQLPageAddressPattern = regexp.MustCompile(`(https?://[A-Za-z0-9.\-:\[\]]+)?(?:/p/|/pages/)([A-Za-z0-9_-]*)`)

// databaseSQLPageAddress is an address a query names a page by, the one its
// columns hold for that page, and whether the query reads it as written.
type databaseSQLPageAddress struct {
	written, held string
	kept          bool
}

// databaseSQLPageAddressReader reads the page addresses of one query.
type databaseSQLPageAddressReader struct {
	app        core.App
	authority  mcpAuthority
	own        func() map[string]bool
	job        storedDatabaseSQLQueryJob
	authorized databaseSQLAuthorizedPlan
	found      []databaseSQLPageAddress
}

// executeDatabaseSQLQueryByPageAddresses runs a query, its rows taken, with
// the pages it names by the addresses its columns hold.
func executeDatabaseSQLQueryByPageAddresses(
	ctx context.Context, app core.App, authority mcpAuthority, job storedDatabaseSQLQueryJob,
	authorized databaseSQLAuthorizedPlan, sources []storedDatabaseSQLQuerySource,
) (storedDatabaseSQLQueryJob, error) {
	authorized, _, err := readDatabaseSQLPageAddresses(app, authority, job, authorized)
	if err != nil {
		return job, err
	}
	return executeDatabaseSQLQuery(ctx, app, job, authorized, sources)
}

// readDatabaseSQLPageAddresses is a query whose texts name pages by the
// addresses its columns hold, its rows taken (job), and the addresses it
// names otherwise.
func readDatabaseSQLPageAddresses(
	app core.App, authority mcpAuthority, job storedDatabaseSQLQueryJob, authorized databaseSQLAuthorizedPlan,
) (databaseSQLAuthorizedPlan, []databaseSQLPageAddress, error) {
	reader := databaseSQLPageAddressReader{app: app, authority: authority, job: job, authorized: authorized}
	reader.own = sync.OnceValue(func() map[string]bool {
		own := serverOwnAddresses(app)
		if origin, err := mcpServerURL(authority.Resource, ""); err == nil {
			own[addressKey(origin)] = true
		}
		return own
	})
	plan := &authorized.Plan
	plan.Tokens, plan.Params = slices.Clone(plan.Tokens), slices.Clone(plan.Params)
	ordinal := 0
	for index, token := range plan.Tokens {
		switch token.Kind {
		case databaseSQLTokenString:
			read, err := reader.text(index, token.Text)
			if err != nil {
				return authorized, nil, err
			}
			plan.Tokens[index].Text = read
		case databaseSQLTokenParameter:
			if ordinal < len(plan.Params) {
				if text, ok := plan.Params[ordinal].(string); ok {
					read, err := reader.text(index, text)
					if err != nil {
						return authorized, nil, err
					}
					plan.Params[ordinal] = read
				}
			}
			ordinal++
		}
	}
	return authorized, reader.found, nil
}

// text is a text of the query, the token at index or its value, with the
// page addresses in it as the columns hold them.
func (reader *databaseSQLPageAddressReader) text(index int, text string) (string, error) {
	if !strings.Contains(text, pagePathPrefix) && !strings.Contains(text, PagesEntrancePath+"/") {
		return text, nil
	}
	read, from := strings.Builder{}, 0
	for _, at := range databaseSQLPageAddressPattern.FindAllStringSubmatchIndex(text, -1) {
		address := databaseSQLPageAddress{written: text[at[0]:at[1]]}
		origin := ""
		if at[2] >= 0 {
			origin = text[at[2]:at[3]]
		} else if at[0] > 0 && !strings.ContainsRune(` %*"'[(,`, rune(text[at[0]-1])) {
			continue // a path of another address
		}
		if address.held = reader.held(origin, strings.TrimPrefix(address.written, origin), text[at[4]:at[5]]); address.held == address.written {
			continue
		}
		if pages, column := databaseSQLColumnBeside(reader.authorized, index); column && !pages {
			continue
		} else if !column {
			var err error
			if address.kept, err = databaseSQLRowHolds(reader.app, reader.job.ID, address.written); err != nil {
				return text, err
			}
		}
		if !slices.Contains(reader.found, address) {
			reader.found = append(reader.found, address)
		}
		if !address.kept {
			read.WriteString(text[from:at[0]] + address.held)
			from = at[1]
		}
	}
	return read.String() + text[from:], nil
}

// held is the address the columns hold for the page an address names: by
// the server's address it is at, or none, its path and the ID in it — the
// page's (mcpLocalID), the beginning of one in a LIKE pattern, or none, as
// it is; the address as written for one that is no page's here.
func (reader *databaseSQLPageAddressReader) held(origin, path, id string) string {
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

// databaseSQLRowHolds is whether a text of one of the query's rows holds an
// address as written; the columns of pages' addresses hold none so.
func databaseSQLRowHolds(app core.App, jobID, address string) (bool, error) {
	holds := false
	err := app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_database_sql_query_rows}}
			WHERE [[job_id]] = {:jobId} AND instr([[row_json]], {:address}) > 0)
	`).Bind(dbx.Params{"jobId": jobID, "address": address}).Row(&holds)
	return holds, err
}

// databaseSQLPageAddressStops are the words a part of a query's condition
// doesn't go past.
var databaseSQLPageAddressStops = map[string]bool{
	"AND": true, "OR": true, "WHERE": true, "ON": true, "HAVING": true, "SELECT": true, "FROM": true, "JOIN": true, "BY": true,
	"CASE": true, "WHEN": true, "THEN": true, "ELSE": true, "END": true, "UNION": true, "INTERSECT": true, "EXCEPT": true, "LIMIT": true,
}

// databaseSQLColumnBeside is whether the column the value at index is asked
// of — the nearest named before it in its part of the condition, else after
// it — holds pages' addresses, a source's url or a relation's (url = ?,
// "Client" LIKE '%…%', url IN (…), instr("Client", ?)), and whether there is
// one. A name the query gives with AS is its own, of no column known here.
func databaseSQLColumnBeside(authorized databaseSQLAuthorizedPlan, index int) (pages, column bool) {
	tokens := authorized.Plan.Tokens
	named := databaseSQLNamedWithAs(tokens)
	for _, step := range []int{-1, 1} {
		for at := index + step; at >= 0 && at < len(tokens); at += step {
			token := tokens[at]
			if token.Kind == databaseSQLTokenWord && databaseSQLPageAddressStops[token.Text] ||
				token.Kind == databaseSQLTokenComma && (step > 0 || !databaseSQLInList(tokens, at)) {
				break
			}
			if pages, column := databaseSQLPageColumn(token, authorized.Sources, named); column {
				return pages, true
			}
		}
	}
	return false, false
}

// databaseSQLInList is whether a comma parts the values of a list or a
// function in parentheses, not a SELECT's columns.
func databaseSQLInList(tokens []databaseSQLToken, comma int) bool {
	depth := 0
	for at := comma - 1; at >= 0; at-- {
		switch token := tokens[at]; {
		case token.Kind == databaseSQLTokenRightParen:
			depth++
		case token.Kind == databaseSQLTokenLeftParen && depth == 0:
			return true
		case token.Kind == databaseSQLTokenLeftParen:
			depth--
		case token.Kind == databaseSQLTokenWord && depth == 0 && databaseSQLPageAddressStops[token.Text]:
			return false
		}
	}
	return false
}

// databaseSQLPageColumn is whether each column of the query's sources a name
// names holds pages' addresses, and whether it names one.
func databaseSQLPageColumn(token databaseSQLToken, sources []databaseSQLAuthorizedSource, named map[string]bool) (pages, column bool) {
	if token.Kind != databaseSQLTokenWord && token.Kind != databaseSQLTokenQuotedIdentifier {
		return false, false
	}
	folded := databaseSQLTableName(token)
	if named[folded] {
		return false, false
	}
	pages = true
	for _, source := range sources {
		for _, each := range source.Columns {
			if databaseSQLFoldName(each.Name) != folded && (each.Written == "" || databaseSQLFoldName(each.Written) != folded) {
				continue
			}
			column = true
			pages = pages && (each.Synthetic && each.Name == databaseSQLSyntheticURLColumn || each.PropertyType == graphValueTypeRelation)
		}
	}
	return pages && column, column
}

// withDatabaseSQLPageAddressWarnings is a query's answer with its
// comparisons' warnings (withDatabaseSQLComparisonWarnings) and, finished,
// which pages it named by another address than its columns hold.
func withDatabaseSQLPageAddressWarnings(
	app core.App, authority mcpAuthority, job storedDatabaseSQLQueryJob, authorized databaseSQLAuthorizedPlan,
	output notionMCPQueryDataSourcesOutput,
) notionMCPQueryDataSourcesOutput {
	output = withDatabaseSQLComparisonWarnings(output, authorized)
	if job.State != databaseSQLQueryStateReady {
		return output
	}
	_, found, err := readDatabaseSQLPageAddresses(app, authority, job, authorized)
	if err != nil {
		return output // dropped read: the query's rows stand; only the words about its addresses are left out
	}
	for _, address := range found {
		read := "the query's " + address.written + " was read as that"
		if address.kept {
			read = "the query's " + address.written + " was read as written, which a row's text holds"
		}
		output.Warnings = append(output.Warnings, fmt.Sprintf("the url column and relation columns hold a page's address as %s; %s", address.held, read))
	}
	return output
}
