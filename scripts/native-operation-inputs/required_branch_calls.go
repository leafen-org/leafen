package main

import (
	"go/ast"
	"maps"
	"slices"
)

// A function a case of a switch hands the body to — switch input.Action {
// case "update": updateSettings(input) } — does the work of that case
// alone, so the checks it makes hold for that case, not for every request
// (2026-12-08: a sprint's settings and viewId, read by the steps of its
// enable, update and manageView cases, were named missing on its complete
// and disable refusals). It is still read for the values it compares a
// field with; what it would need marks nothing.

// caseCalls are the calls a body makes inside its switches' cases.
func caseCalls(body *ast.BlockStmt) map[*ast.CallExpr]bool {
	found := map[*ast.CallExpr]bool{}
	ast.Inspect(body, func(node ast.Node) bool {
		clause, isClause := node.(*ast.CaseClause)
		if !isClause {
			return true
		}
		for _, statement := range clause.Body {
			ast.Inspect(statement, func(inner ast.Node) bool {
				if call, isCall := inner.(*ast.CallExpr); isCall {
					found[call] = true
				}
				return true
			})
		}
		return false
	})
	return found
}

// requiredInCase reads a function a case hands the body to as required
// does, keeping only what it finds of the fields' values: none of them
// becomes required by it, nor optional by a default it gives. seen is its
// own, so a step that hands the body to the same function reads it whole.
func (code source) requiredInCase(body *ast.BlockStmt, parameter string, fields []field, seen map[string]bool, depth int, validator bool) {
	read := make([]field, len(fields))
	for index, entry := range fields {
		entry.Values = slices.Clone(entry.Values)
		read[index] = entry
	}
	code.required(body, parameter, read, seen, depth, validator, validator)
	for index := range fields {
		fields[index].Values = read[index].Values
	}
}

// mapWith is a copy of seen with name in it.
func mapWith(seen map[string]bool, name string) map[string]bool {
	copied := maps.Clone(seen)
	copied[name] = true
	return copied
}
