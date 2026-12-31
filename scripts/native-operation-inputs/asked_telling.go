package main

import (
	"go/ast"
	"slices"
)

// tell finds the functions whose way through matters: those handed the
// request that call an asking or refusing call, or one that does.
func (follow *follower) tell(declared []*ast.FuncDecl) {
	functions, methods := map[string]bool{"userKeyAsksWhereItActs": true, "askBeforeOpening": true}, map[string]bool{}
	for _, name := range slices.Concat(askingCalls, refusingCalls) {
		functions[name] = name != "panic"
	}
	type calls struct{ functions, methods []string }
	made := map[*ast.FuncDecl]calls{}
	for _, function := range declared {
		if !follow.hearsRequest(function) {
			continue
		}
		said := calls{}
		ast.Inspect(function.Body, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.SelectorExpr:
				if follow.exported(node) != nil {
					said.functions = append(said.functions, node.Sel.Name)
				} else {
					said.methods = append(said.methods, node.Sel.Name)
				}
				ast.Inspect(node.X, func(inside ast.Node) bool {
					if ident, isIdent := inside.(*ast.Ident); isIdent {
						said.functions = append(said.functions, ident.Name)
					}
					return true
				})
				return true
			case *ast.Ident:
				said.functions = append(said.functions, node.Name)
			}
			return true
		})
		made[function] = said
	}
	for grew := true; grew; {
		grew = false
		for function, said := range made {
			if follow.telling[function] || !slices.ContainsFunc(said.functions, func(name string) bool { return functions[name] }) &&
				!slices.ContainsFunc(said.methods, func(name string) bool { return methods[name] }) {
				continue
			}
			follow.telling[function], grew = true, true
			if function.Recv == nil {
				functions[function.Name.Name] = true
			} else {
				methods[function.Name.Name] = true
			}
		}
	}
}

// hearsRequest tells a function handed the request: itself, or in a record
// it takes or is a method of.
func (follow *follower) hearsRequest(function *ast.FuncDecl) bool {
	return slices.ContainsFunc(slices.Concat(function.Type.Params.List, receivers(function)), func(field *ast.Field) bool {
		record := follow.code.structs[typeIdent(field.Type)]
		return isRequest(field.Type) || record != nil && slices.ContainsFunc(record.Fields.List, func(field *ast.Field) bool { return isRequest(field.Type) })
	})
}

func receivers(function *ast.FuncDecl) []*ast.Field {
	if function.Recv == nil {
		return nil
	}
	return function.Recv.List
}

func isRequest(kind ast.Expr) bool {
	pointer, isPointer := kind.(*ast.StarExpr)
	if !isPointer {
		return false
	}
	selector, isSelector := pointer.X.(*ast.SelectorExpr)
	return isSelector && selector.Sel.Name == "RequestEvent"
}

// matters tells a function whose way through asks or refuses.
func (follow *follower) matters(value wayValue) bool {
	if value.literal != nil {
		return slices.ContainsFunc(value.literal.Elts, func(element ast.Expr) bool {
			pair, isPair := element.(*ast.KeyValueExpr)
			if !isPair {
				return false
			}
			switch held := pair.Value.(type) {
			case *ast.FuncLit:
				return follow.matters(wayValue{closure: held})
			case *ast.Ident:
				return follow.telling[follow.held(held, value.among).declared]
			}
			return false
		})
	}
	if value.declared != nil {
		return follow.telling[value.declared]
	}
	if value.closure == nil {
		return false
	}
	telling := false
	ast.Inspect(value.closure.Body, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall || telling {
			return !telling
		}
		name := follow.called(call)
		telling = slices.Contains(askingCalls, name) || slices.Contains(refusingCalls, name) || name == "askBeforeOpening" ||
			follow.telling[follow.functions[name]] ||
			slices.ContainsFunc(follow.methods[name], func(method *ast.FuncDecl) bool { return follow.telling[method] })
		return !telling
	})
	return telling
}
