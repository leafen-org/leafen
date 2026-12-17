// Command check-open-rows fails when the database is read again while a
// query's rows are still open. Open rows hold their read connection, and a
// read meanwhile asks for another: a few such requests at once hold every
// connection the shared pool has, each waits on the others, and no read of
// the server is answered (a workspace's analytics kept its two lists open
// while it checked the access of the pages they named).
//
// Read the rows, close them, then read on; or read it all in one snapshot
// (read_snapshot.go), whose reads share the one connection it holds. Rows a
// reader keeps open in its snapshot say so with a comment that starts "one
// connection:", on the line that opens them or the one above.
//
// A query's Rows() is followed from where it opens to the statement beside
// it that closes it, or to the end of its block. Until then the app is
// handed to no call, its DB isn't asked for, and the rows themselves go
// nowhere the check can't follow: into a value, another call, an answer. A
// function given as a parameter isn't seen into.
//
//	go run ./scripts/check-open-rows
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

var sources = []string{"internal/app", "organization"}

// reasonMarker opens the comment that says why rows stay open.
const reasonMarker = "one connection:"

type check struct {
	files    *token.FileSet
	marked   map[int]bool
	problems []string
}

func main() {
	opened, problems := 0, []string{}
	for _, source := range sources {
		paths, err := filepath.Glob(filepath.Join(source, "*.go"))
		if err != nil || len(paths) == 0 {
			fail("no Go source in %s", source)
		}
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			files := token.NewFileSet()
			file, err := parser.ParseFile(files, path, nil, parser.ParseComments)
			if err != nil {
				fail("%v", err)
			}
			found := &check{files: files, marked: map[int]bool{}}
			for _, group := range file.Comments {
				for _, comment := range group.List {
					if text := strings.TrimSpace(strings.TrimPrefix(comment.Text, "//")); strings.HasPrefix(text, reasonMarker) {
						line := files.Position(comment.Pos()).Line
						found.marked[line], found.marked[line+1] = true, true
					}
				}
			}
			ast.Inspect(file, func(node ast.Node) bool {
				switch list := node.(type) {
				case *ast.BlockStmt:
					opened += found.statements(list.List)
				case *ast.CaseClause:
					opened += found.statements(list.Body)
				case *ast.CommClause:
					opened += found.statements(list.Body)
				}
				return true
			})
			problems = append(problems, found.problems...)
		}
	}
	if opened == 0 {
		fail("no query's Rows() was found: the check no longer sees how they are opened")
	}
	if len(problems) > 0 {
		fail("The database is read while a query's rows are open, which holds one read connection and waits for another — close them first, or read it all in one snapshot and say so in a %q comment on the line (scripts/check-open-rows):\n%s", reasonMarker, strings.Join(problems, "\n"))
	}
	fmt.Println("No read waits behind open rows.")
}

// statements follows each query's rows opened by a statement of one block
// and tells how many there are.
func (found *check) statements(list []ast.Stmt) int {
	opened := 0
	for index, statement := range list {
		assigned, ok := statement.(*ast.AssignStmt)
		if !ok || len(assigned.Rhs) != 1 || !opensRows(assigned.Rhs[0]) {
			continue
		}
		opened++
		last := assigned.Rhs[0].(*ast.CallExpr).Rparen
		if found.marked[found.files.Position(last).Line] {
			continue
		}
		rows, ok := assigned.Lhs[0].(*ast.Ident)
		if !ok {
			found.problem(assigned, "its rows are kept where the check can't follow them")
			continue
		}
		for _, after := range list[index+1:] {
			found.open(after, rows.Name)
			if closes(after, rows.Name) {
				break
			}
		}
	}
	return opened
}

// opensRows is whether an expression ends a query with Rows().
func opensRows(expression ast.Expr) bool {
	call, ok := expression.(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return false
	}
	method, ok := call.Fun.(*ast.SelectorExpr)
	return ok && method.Sel.Name == "Rows"
}

// closes is whether a statement closes the rows whatever it goes on to do:
// not a loop, which closes them only as it leaves early, nor a defer.
func closes(statement ast.Stmt, rows string) bool {
	switch statement.(type) {
	case *ast.ForStmt, *ast.RangeStmt, *ast.DeferStmt:
		return false
	}
	closed := false
	ast.Inspect(statement, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		method, ok := call.Fun.(*ast.SelectorExpr)
		closed = closed || ok && method.Sel.Name == "Close" && isNamed(method.X, rows)
		return true
	})
	return closed
}

// open checks a statement run while the rows are open.
func (found *check) open(statement ast.Stmt, rows string) {
	receivers := map[ast.Node]bool{}
	ast.Inspect(statement, func(node ast.Node) bool {
		switch part := node.(type) {
		case *ast.SelectorExpr:
			if isNamed(part.X, rows) {
				receivers[part.X] = true
			}
		case *ast.CallExpr:
			if method, ok := part.Fun.(*ast.SelectorExpr); ok && method.Sel.Name == "DB" && len(part.Args) == 0 {
				found.problem(part, "the database is read before "+rows+" closes")
				return true
			}
			for _, argument := range part.Args {
				if isApp(argument) {
					found.problem(part, "the app is handed on before "+rows+" closes")
					break
				}
			}
		case *ast.Ident:
			if part.Name == rows && !receivers[part] {
				found.problem(part, rows+" goes where the check can't follow it")
			}
		}
		return true
	})
}

func isNamed(expression ast.Expr, name string) bool {
	identifier, ok := expression.(*ast.Ident)
	return ok && identifier.Name == name
}

// isApp is whether an expression is an app, by the names it goes by: app,
// txApp, readApp, or a field of those names.
func isApp(expression ast.Expr) bool {
	if field, ok := expression.(*ast.SelectorExpr); ok {
		expression = field.Sel
	}
	identifier, ok := expression.(*ast.Ident)
	return ok && (identifier.Name == "app" || strings.HasSuffix(identifier.Name, "App"))
}

func (found *check) problem(node ast.Node, why string) {
	position := found.files.Position(node.Pos())
	found.problems = append(found.problems, fmt.Sprintf("  %s:%d: %s", position.Filename, position.Line, why))
}

func fail(format string, values ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", values...)
	os.Exit(1)
}
