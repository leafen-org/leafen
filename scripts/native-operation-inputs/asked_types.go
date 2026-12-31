package main

import (
	"go/ast"
	"go/token"
	"slices"
)

// typeOf is the name of an expression's type as far as it is written: a
// parameter's, a record's field's, what a function here answers, or what a
// variable was first given. "" where it isn't told, or is an interface,
// whose methods may be any type's.
func (follow *follower) typeOf(expression ast.Expr, depth int) string {
	if depth > 6 {
		return ""
	}
	switch expression := expression.(type) {
	case *ast.ParenExpr:
		return follow.typeOf(expression.X, depth+1)
	case *ast.StarExpr:
		return follow.typeOf(expression.X, depth+1)
	case *ast.UnaryExpr:
		if expression.Op == token.AND {
			return follow.typeOf(expression.X, depth+1)
		}
	case *ast.CompositeLit:
		return follow.typeNamed(expression.Type)
	case *ast.SelectorExpr:
		if isImported(expression) {
			return ""
		}
		if record := follow.code.structs[follow.typeOf(expression.X, depth+1)]; record != nil {
			for _, field := range record.Fields.List {
				if slices.ContainsFunc(field.Names, func(name *ast.Ident) bool { return name.Name == expression.Sel.Name }) {
					return follow.typeNamed(field.Type)
				}
			}
		}
	case *ast.CallExpr:
		return follow.answered(expression, 0)
	case *ast.Ident:
		if expression.Obj == nil {
			return ""
		}
		switch declared := expression.Obj.Decl.(type) {
		case *ast.Field:
			return follow.typeNamed(declared.Type)
		case *ast.ValueSpec:
			if declared.Type != nil {
				return follow.typeNamed(declared.Type)
			}
			for index, name := range declared.Names {
				if name.Obj == expression.Obj && index < len(declared.Values) {
					return follow.typeOf(declared.Values[index], depth+1)
				}
			}
		case *ast.AssignStmt:
			for index, left := range declared.Lhs {
				if name, named := left.(*ast.Ident); !named || name.Obj != expression.Obj {
					continue
				}
				if len(declared.Rhs) == len(declared.Lhs) {
					return follow.typeOf(declared.Rhs[index], depth+1)
				}
				if call, isCall := declared.Rhs[0].(*ast.CallExpr); isCall {
					return follow.answered(call, index)
				}
				if asserted, isAsserted := declared.Rhs[0].(*ast.TypeAssertExpr); isAsserted && index == 0 {
					return follow.typeNamed(asserted.Type)
				}
			}
		}
	case *ast.TypeAssertExpr:
		return follow.typeNamed(expression.Type)
	}
	return ""
}

// typeNamed is a written type's name, another package's with its package,
// which no method read here has.
func (follow *follower) typeNamed(written ast.Expr) string {
	if pointer, isPointer := written.(*ast.StarExpr); isPointer {
		written = pointer.X
	}
	if selector, isSelector := written.(*ast.SelectorExpr); isSelector {
		if pack, named := selector.X.(*ast.Ident); named {
			return pack.Name + "." + selector.Sel.Name
		}
	}
	name := typeIdent(written)
	if name == "" || follow.code.structs[name] == nil && !follow.holdsMethods(name) {
		return ""
	}
	return name
}

// holdsMethods tells a type whose methods are written here, not an interface.
func (follow *follower) holdsMethods(name string) bool {
	return follow.owners[name]
}

// answered is the type of the value a call of a function here answers at a place.
func (follow *follower) answered(call *ast.CallExpr, index int) string {
	name, named := call.Fun.(*ast.Ident)
	if !named || name.Obj != nil && name.Obj.Kind == ast.Var {
		return ""
	}
	function := follow.functions[name.Name]
	if function == nil || function.Type.Results == nil {
		return ""
	}
	at := 0
	for _, field := range function.Type.Results.List {
		at += max(1, len(field.Names))
		if index < at {
			return follow.typeNamed(field.Type)
		}
	}
	return ""
}

// isImported tells a name of another package: http.MethodGet.
func isImported(selector *ast.SelectorExpr) bool {
	pack, named := selector.X.(*ast.Ident)
	return named && pack.Obj == nil
}

// refuse finds the functions that answer an error whatever they are given:
// one made there, or what another such one answers.
func (follow *follower) refuse(declared []*ast.FuncDecl) {
	made := func(expression ast.Expr) bool { return false }
	made = func(expression ast.Expr) bool {
		switch expression := expression.(type) {
		case *ast.CompositeLit:
			return true
		case *ast.UnaryExpr:
			return expression.Op == token.AND && made(expression.X)
		case *ast.CallExpr:
			switch function := expression.Fun.(type) {
			case *ast.Ident:
				return follow.refusals[follow.functions[function.Name]]
			case *ast.SelectorExpr:
				return isPackage(function, "errors") && function.Sel.Name == "New" || isPackage(function, "fmt") && function.Sel.Name == "Errorf" ||
					isPackage(function, "errors") && function.Sel.Name == "Join" && slices.ContainsFunc(expression.Args, made)
			}
		}
		return false
	}
	for grew := true; grew; {
		grew = false
		for _, function := range declared {
			results := function.Type.Results
			if follow.refusals[function] || follow.telling[function] || results == nil || len(results.List) != 1 || typeIdent(results.List[0].Type) != "error" {
				continue
			}
			always := true
			ast.Inspect(function.Body, func(node ast.Node) bool {
				switch node := node.(type) {
				case *ast.FuncLit:
					return false
				case *ast.ReturnStmt:
					always = always && len(node.Results) == 1 && made(node.Results[0])
				}
				return always
			})
			if always {
				follow.refusals[function], grew = true, true
			}
		}
	}
}
