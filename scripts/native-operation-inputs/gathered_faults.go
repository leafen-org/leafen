package main

import (
	"go/ast"
	"slices"
)

// A check that says every field at fault at once keeps each fault for one
// refusal instead of refusing on the first: it hands the fault to a closure
// that keeps it (problem(err), add(publicMutationFieldRefused(…)), an Admin
// API body's body.RefuseField(…)), or
// appends it to the list the refusal is made of (problems = append(problems,
// apiErrorField{…})). Such a branch turns the request away as one returning
// the fault does (2026-12-03: a site's publish said its theme's fault so,
// and the operation list stopped saying which themes it takes).

// gathersFault tells a step keeping a fault for a refusal said at once, or
// noting a plan checker's problem (c.problem(…)).
func gathersFault(statement ast.Stmt) bool {
	switch statement := statement.(type) {
	case *ast.ExprStmt:
		call, isCall := statement.X.(*ast.CallExpr)
		return isCall && (calledName(call) == "problem" || adminBodyRefusal(call) ||
			slices.ContainsFunc(call.Args, madeFault))
	case *ast.AssignStmt:
		if len(statement.Lhs) != 1 || len(statement.Rhs) != 1 {
			return false
		}
		call, isCall := statement.Rhs[0].(*ast.CallExpr)
		list, isIdent := statement.Lhs[0].(*ast.Ident)
		if !isCall || !isIdent || calledName(call) != "append" || len(call.Args) < 2 {
			return false
		}
		kept, isKept := call.Args[0].(*ast.Ident)
		return isKept && kept.Name == list.Name && slices.ContainsFunc(call.Args[1:], madeFault)
	}
	return false
}

// adminBodyRefusal tells an Admin API body keeping a fault for the one
// refusal its request answers (body.Refuse(…), body.RefuseField(…)).
func adminBodyRefusal(call *ast.CallExpr) bool {
	name := calledName(call)
	return name == "Refuse" || name == "RefuseField"
}

// madeFault tells a refusal made where it is written (formInvalid(…),
// publicMutationFieldRefused(…)), or a field at fault written out
// (apiErrorField{Name: …}).
func madeFault(expression ast.Expr) bool {
	switch made := unstarred(expression).(type) {
	case *ast.CallExpr:
		return calledName(made) != "append" && refusal(made)
	case *ast.CompositeLit:
		return typeIdent(made.Type) == "apiErrorField"
	}
	return false
}
