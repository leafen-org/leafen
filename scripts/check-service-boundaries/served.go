package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// servesByItself are the packages that still answer their stored files'
// bytes with rules of their own; each comes off as it takes
// internal/servedfiles up, and no package joins.
var servesByItself = map[string]bool{}

// answeredByItself names the packages beside the documents that keep stored
// files and answer with http.ServeContent themselves.
func answeredByItself(packages map[string]*source, names []string) ([]string, error) {
	problems := []string{}
	for _, name := range names {
		if name == documents || packages[name].program || !packages[name].imports[storedFilesPackage] {
			continue
		}
		places, err := contentServed(packages[name])
		if err != nil {
			return nil, err
		}
		switch {
		case len(places) == 0 && servesByItself[name]:
			problems = append(problems, fmt.Sprintf("%s answers no bytes by itself any more: take it off servesByItself in "+
				"scripts/check-service-boundaries", short(name)))
		case len(places) > 0 && !servesByItself[name]:
			problems = append(problems, fmt.Sprintf("%s answers with http.ServeContent (%s): a stored file's bytes go out "+
				"through internal/servedfiles, which names their type and policy", short(name), strings.Join(places, ", ")))
		}
	}
	return problems, nil
}

// contentServed are the places a package answers with http.ServeContent.
func contentServed(current *source) ([]string, error) {
	places := []string{}
	fileSet := token.NewFileSet()
	for _, path := range current.files {
		file, err := parser.ParseFile(fileSet, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if selected, ok := node.(*ast.SelectorExpr); ok && selected.Sel.Name == "ServeContent" {
				if from, ok := selected.X.(*ast.Ident); ok && from.Name == "http" {
					places = append(places, fileSet.Position(selected.Pos()).String())
				}
			}
			return true
		})
	}
	return places, nil
}
