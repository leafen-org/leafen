package guard_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
)

// Everything the messenger does beside a request goes through guard: a
// goroutine or a timer of its own would end the whole server on a panic.
func TestWorkIsGuarded(t *testing.T) {
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() && entry.Name() == "guard" {
			if err == nil {
				err = filepath.SkipDir
			}
			return err
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		places := token.NewFileSet()
		file, err := parser.ParseFile(places, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch one := node.(type) {
			case *ast.GoStmt:
				t.Errorf("%s: a goroutine outside guard", places.Position(one.Pos()))
			case *ast.CallExpr:
				called, ok := one.Fun.(*ast.SelectorExpr)
				if from, plain := ast.Unparen(one.Fun).(*ast.SelectorExpr); !ok || !plain || called.Sel.Name != "AfterFunc" || len(one.Args) != 2 {
					return true
				} else if pack, plain := from.X.(*ast.Ident); !plain || pack.Name != "time" {
					return true
				}
				// A context's cancel does nothing of its own.
				if name, plain := one.Args[1].(*ast.Ident); !plain || name.Name != "cancel" {
					t.Errorf("%s: a timer outside guard", places.Position(one.Pos()))
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A timer's work that panics ends alone.
func TestAfterPanics(t *testing.T) {
	ran := make(chan bool, 1)
	guard.After(time.Millisecond, "synthetic", func() {
		defer func() { ran <- true }()
		panic("synthetic")
	})
	<-ran
	time.Sleep(20 * time.Millisecond)
}
