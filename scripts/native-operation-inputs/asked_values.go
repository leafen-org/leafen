package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// What a handler's variables are known to hold on one way through it
// (asked_paths.go): enough to tell which branch the way takes after a call —
// a bool that is true or false, an error or a pointer that is nil or isn't, a
// text written out, a function — and nothing of the rest.

type valueKind int

const (
	valueUnknown valueKind = iota
	valueTrue
	valueFalse
	valueNil
	// valueSet is one that isn't nil: an error made here.
	valueSet
	valueText
	valueFunction
)

type wayValue struct {
	kind valueKind
	text string
	// A function, or a closure with what it was made among.
	declared *ast.FuncDecl
	closure  *ast.FuncLit
	// A record written out here, whose fields may hold functions.
	literal *ast.CompositeLit
	among   wayFacts
}

func (value wayValue) key() string {
	switch value.kind {
	case valueText:
		return strconv.Quote(value.text)
	case valueFunction:
		if value.closure != nil {
			return fmt.Sprintf("func@%d", value.closure.Pos())
		}
		return fmt.Sprintf("func@%d", value.declared.Pos())
	case valueSet:
		if value.literal != nil {
			return fmt.Sprintf("record@%d", value.literal.Pos())
		}
	}
	return strconv.Itoa(int(value.kind))
}

// wayFacts are what one way knows, by the variable's object, which tells an
// err from the err of the block around it. They are copied to be changed.
type wayFacts map[*ast.Object]wayValue

func (facts wayFacts) with(variable *ast.Object, value wayValue) wayFacts {
	if variable == nil || facts[variable].key() == value.key() && value.among == nil {
		return facts
	}
	changed := maps.Clone(facts)
	if changed == nil {
		changed = wayFacts{}
	}
	if value.kind == valueUnknown {
		delete(changed, variable)
	} else {
		changed[variable] = value
	}
	return changed
}

func (facts wayFacts) without(variables map[*ast.Object]bool) wayFacts {
	changed := facts
	for variable := range variables {
		changed = changed.with(variable, wayValue{})
	}
	return changed
}

// outside leaves out what was known of a function's own variables once it
// has returned.
func (facts wayFacts) outside(from, to token.Pos) wayFacts {
	changed := facts
	for variable := range facts {
		if at := variable.Pos(); at >= from && at < to {
			changed = changed.with(variable, wayValue{})
		}
	}
	return changed
}

func (facts wayFacts) key() string {
	parts := make([]string, 0, len(facts))
	for variable, value := range facts {
		parts = append(parts, strconv.Itoa(int(variable.Pos()))+"="+value.key())
	}
	slices.Sort(parts)
	return strings.Join(parts, ",")
}

// distinct are the ways that differ in what they know, in order.
func distinct(ways []wayFacts) []wayFacts {
	if len(ways) < 2 {
		return ways
	}
	seen, kept := map[string]bool{}, ways[:0:0]
	for _, facts := range ways {
		if key := facts.key(); !seen[key] {
			seen[key] = true
			kept = append(kept, facts)
		}
	}
	return kept
}

func valuesKey(values []wayValue) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, value.key())
	}
	return strings.Join(parts, ",")
}

// given are the variables a statement or a closure gives values to that it
// didn't declare itself.
func given(node ast.Node) map[*ast.Object]bool {
	variables := map[*ast.Object]bool{}
	ast.Inspect(node, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.AssignStmt:
			for _, left := range node.Lhs {
				if ident, isIdent := left.(*ast.Ident); isIdent && ident.Obj != nil {
					variables[ident.Obj] = true
				}
			}
		case *ast.RangeStmt:
			for _, left := range []ast.Expr{node.Key, node.Value} {
				if ident, isIdent := left.(*ast.Ident); isIdent && ident.Obj != nil {
					variables[ident.Obj] = true
				}
			}
		case *ast.UnaryExpr:
			// Handed on to be filled (&input).
			if ident, isIdent := node.X.(*ast.Ident); isIdent && node.Op == token.AND && ident.Obj != nil {
				variables[ident.Obj] = true
			}
		}
		return true
	})
	return variables
}

// letGoHanded lets go of what is known of the variables a function handed
// on may give another value, one it calls among them.
func letGoHanded(facts wayFacts, handed []wayValue) wayFacts {
	seen := map[*ast.FuncLit]bool{}
	var let func(value wayValue)
	let = func(value wayValue) {
		if value.closure == nil || seen[value.closure] {
			return
		}
		seen[value.closure] = true
		changes := given(value.closure)
		ast.Inspect(value.closure.Body, func(node ast.Node) bool {
			if ident, isIdent := node.(*ast.Ident); isIdent && ident.Obj != nil {
				let(facts[ident.Obj])
			}
			return true
		})
		facts = facts.without(changes)
	}
	for _, value := range handed {
		let(value)
	}
	return facts
}
