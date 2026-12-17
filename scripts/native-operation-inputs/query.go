package main

import (
	"go/ast"
	"go/token"
	"slices"
	"sort"
)

// The query names a handler reads, with the values it compares them with
// and whether it refuses the request without one (2026-11-16: an agent
// couldn't find that a list took workspaceId, not workspaces, or which
// scope= a log read took; several reads it never found). They are read
// where the handler, or a function it hands the event, its request or the
// query to, calls Get or Has on the request's query, or takes a value from
// it by name.

// addQueries adds the query each route's handler reads to what it binds,
// for every handler a route names: functions and methods that take a
// request, closures registered for a route, and a wrapper's or a maker's
// route, which the operation list names for its route as a closure's
// (nativeOperationHandler) — a page's comments, by commentsOfRowPage, were
// answered as though their limit and cursor went unread.
func (code source) addQueries(inputs map[string]input, files []*ast.File) {
	add := func(name string, body *ast.BlockStmt, params *ast.FieldList) {
		code.setQuery(inputs, name, code.queries(body, params, map[string]bool{}, 0))
	}
	for name, function := range code.functions {
		if function.Recv == nil && readsRequest(function) {
			add(name, function.Body, function.Type.Params)
		}
	}
	for name, method := range code.methods {
		if readsRequest(method) {
			add(name, method.Body, method.Type.Params)
		}
	}
	code.eachRoute(files, func(method, path string, handler ast.Expr, scope *ast.FuncDecl) {
		switch handler := handler.(type) {
		case *ast.FuncLit:
			add(closureName(method, path), handler.Body, handler.Type.Params)
		case *ast.CallExpr:
			code.setQuery(inputs, closureName(method, path), code.wrappedQueries(handler, method, path, scope))
		}
	})
}

// setQuery gives a handler's entry the query it reads, when it reads one.
func (code source) setQuery(inputs map[string]input, name string, query []field) {
	if len(query) == 0 {
		return
	}
	found := inputs[name]
	if found.Records == nil {
		found.Records = map[string][]field{}
	}
	found.Query = query
	inputs[name] = found
}

// wrappedQueries is the query a wrapper's or a maker's route reads: what
// the maker's own body reads, and every handler it is given, each name
// once with the values any of them compares it with.
func (code source) wrappedQueries(call *ast.CallExpr, method, path string, scope *ast.FuncDecl) []field {
	read := map[string]field{}
	keep := func(query []field) {
		for _, each := range query {
			kept, seen := read[each.Name]
			if !seen {
				read[each.Name] = each
				continue
			}
			for _, value := range each.Values {
				if !slices.Contains(kept.Values, value) {
					kept.Values = append(kept.Values, value)
				}
			}
			sort.Strings(kept.Values)
			kept.Required = kept.Required && each.Required
			read[each.Name] = kept
		}
	}
	if maker, named := call.Fun.(*ast.Ident); named && code.functions[maker.Name] != nil && code.functions[maker.Name].Body != nil {
		function := code.functions[maker.Name]
		keep(code.queries(function.Body, function.Type.Params, map[string]bool{}, 0))
	}
	for _, argument := range call.Args {
		switch argument := argument.(type) {
		case *ast.FuncLit:
			keep(code.queries(argument.Body, argument.Type.Params, map[string]bool{}, 0))
		case *ast.CallExpr:
			keep(code.wrappedQueries(argument, method, path, scope))
		default:
			name, body := code.handler(argument, method, path, scope)
			if body == nil {
				continue
			}
			var params *ast.FieldList
			if function := code.functions[name]; function != nil {
				params = function.Type.Params
			} else if handler := code.methods[name]; handler != nil {
				params = handler.Type.Params
			}
			keep(code.queries(body, params, map[string]bool{}, 0))
		}
	}
	names := make([]string, 0, len(read))
	for name := range read {
		names = append(names, name)
	}
	sort.Strings(names)
	query := make([]field, 0, len(names))
	for _, name := range names {
		query = append(query, read[name])
	}
	return query
}

// queries reads the query names a body reads, following the functions it
// hands the request or the query to.
func (code source) queries(body *ast.BlockStmt, params *ast.FieldList, seen map[string]bool, depth int) []field {
	// Variables that hold the query, and variables that hold one of its values.
	holders := map[string]bool{}
	if params != nil {
		for _, group := range params.List {
			if selector, isSelector := group.Type.(*ast.SelectorExpr); isSelector && selector.Sel.Name == "Values" {
				for _, name := range group.Names {
					holders[name.Name] = true
				}
			}
		}
	}
	read := map[string]*field{}
	order := []string{}
	named := map[string]string{}
	note := func(name string) *field {
		if read[name] == nil {
			read[name] = &field{Name: name, Type: "string"}
			order = append(order, name)
		}
		return read[name]
	}
	// nameOf is the query name an expression reads: query.Get("x"),
	// X.Query().Get("x"), query["x"], or a variable given one, or a record's
	// field given one (scope := T{Kind: query.Get("kind")}; scope.Kind).
	nameOf := func(expression ast.Expr) string {
		switch expression := expression.(type) {
		case *ast.Ident:
			return named[expression.Name]
		case *ast.SelectorExpr:
			if owner, isIdent := expression.X.(*ast.Ident); isIdent {
				return named[owner.Name+"."+expression.Sel.Name]
			}
		case *ast.CallExpr:
			selector, isSelector := expression.Fun.(*ast.SelectorExpr)
			if !isSelector || (selector.Sel.Name != "Get" && selector.Sel.Name != "Has") || len(expression.Args) != 1 || !code.queryHolder(selector.X, holders) {
				return ""
			}
			name, constant := code.constant(expression.Args[0])
			if !constant {
				return ""
			}
			return name
		case *ast.IndexExpr:
			if code.queryHolder(expression.X, holders) {
				if name, constant := code.constant(expression.Index); constant {
					return name
				}
			}
		}
		return ""
	}
	ast.Inspect(body, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.AssignStmt:
			for index, left := range node.Lhs {
				ident, isIdent := left.(*ast.Ident)
				if !isIdent || index >= len(node.Rhs) && len(node.Rhs) != 1 {
					continue
				}
				right := node.Rhs[min(index, len(node.Rhs)-1)]
				if call, isCall := right.(*ast.CallExpr); isCall {
					if selector, isSelector := call.Fun.(*ast.SelectorExpr); isSelector && selector.Sel.Name == "Query" && len(call.Args) == 0 {
						holders[ident.Name] = true
						continue
					}
				}
				if name := nameOf(stripped(right)); name != "" {
					named[ident.Name] = name
				}
				if literal, isLiteral := right.(*ast.CompositeLit); isLiteral {
					for _, element := range literal.Elts {
						pair, isPair := element.(*ast.KeyValueExpr)
						if !isPair {
							continue
						}
						if key, isKey := pair.Key.(*ast.Ident); isKey {
							if name := nameOf(stripped(pair.Value)); name != "" {
								named[ident.Name+"."+key.Name] = name
							}
						}
					}
				}
			}
		case *ast.CallExpr:
			if name := nameOf(node); name != "" {
				note(name)
			}
		case *ast.IndexExpr:
			if name := nameOf(node); name != "" {
				note(name)
			}
		case *ast.BinaryExpr:
			if node.Op == token.EQL || node.Op == token.NEQ {
				for _, pair := range [][2]ast.Expr{{node.X, node.Y}, {node.Y, node.X}} {
					if name := nameOf(stripped(pair[0])); name != "" {
						if value, constant := code.constant(pair[1]); constant && !slices.Contains(note(name).Values, value) {
							note(name).Values = append(note(name).Values, value)
						}
					}
				}
			}
		case *ast.SwitchStmt:
			if name := nameOf(stripped(node.Tag)); node.Tag != nil && name != "" {
				for _, statement := range node.Body.List {
					if clause, isClause := statement.(*ast.CaseClause); isClause {
						for _, value := range clause.List {
							if text, constant := code.constant(value); constant && !slices.Contains(note(name).Values, text) {
								note(name).Values = append(note(name).Values, text)
							}
						}
					}
				}
			}
		}
		return true
	})
	// What it refuses the request without, by its own steps: a check that
	// it is empty, or that it is one written out (required_checks.go), and
	// a switch on it whose default refuses.
	for _, statement := range ownSteps(body) {
		if check, isIf := statement.(*ast.IfStmt); isIf && refuses(check.Body) && !errorless(check.Body) {
			for _, term := range joined(check.Cond, token.LOR) {
				binary, isBinary := term.(*ast.BinaryExpr)
				if !isBinary {
					continue
				}
				// A list of values the query repeats is refused empty as len(x) == 0.
				if binary.Op == token.EQL && (literal(binary.Y, `""`) || literal(binary.Y, "0") && lenCall(binary.X)) ||
					binary.Op == token.NEQ && !empty(binary.Y) && code.constantText(binary.Y) {
					if name := nameOf(stripped(binary.X)); name != "" {
						note(name).Required = true
						// It takes only that one (shapes.go's closed).
						note(name).Closed = note(name).Closed || binary.Op == token.NEQ
					}
				}
			}
		}
		if choice, isSwitch := statement.(*ast.SwitchStmt); isSwitch && choice.Tag != nil && switchRefusesOthers(choice, code) {
			if name := nameOf(stripped(choice.Tag)); name != "" {
				note(name).Required, note(name).Closed = true, true
			}
		}
	}
	// The functions it hands the request or the query to.
	if depth < 2 {
		ast.Inspect(body, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall {
				return true
			}
			name := ""
			switch fun := call.Fun.(type) {
			case *ast.SelectorExpr:
				name = fun.Sel.Name
			case *ast.Ident:
				name = fun.Name
			}
			function := code.functions[name]
			if function == nil || function.Body == nil || seen[name] || function.Type.Params == nil {
				return true
			}
			hands := mentionsEvent(call)
			for _, argument := range call.Args {
				switch argument := argument.(type) {
				case *ast.Ident:
					hands = hands || holders[argument.Name]
				case *ast.SelectorExpr:
					// The event's request alone, to a reader of *http.Request
					// (a member list's was told to read its cursor and nothing else).
					hands = hands || argument.Sel.Name == "Request"
				}
			}
			if !hands {
				return true
			}
			seen[name] = true
			for _, found := range code.queries(function.Body, function.Type.Params, seen, depth+1) {
				own := note(found.Name)
				own.Required, own.Closed = own.Required || found.Required, own.Closed || found.Closed
				for _, value := range found.Values {
					if !slices.Contains(own.Values, value) {
						own.Values = append(own.Values, value)
					}
				}
			}
			return true
		})
	}
	sort.Strings(order)
	fields := make([]field, 0, len(order))
	for _, name := range order {
		sort.Strings(read[name].Values)
		fields = append(fields, *read[name])
	}
	return fields
}

// queryHolder tells an expression that is the request's query: a variable
// that holds it, or X.Query().
func (code source) queryHolder(expression ast.Expr, holders map[string]bool) bool {
	switch expression := expression.(type) {
	case *ast.Ident:
		return holders[expression.Name]
	case *ast.CallExpr:
		selector, isSelector := expression.Fun.(*ast.SelectorExpr)
		return isSelector && selector.Sel.Name == "Query" && len(expression.Args) == 0
	}
	return false
}

// stripped is an expression without a call that takes it alone around it
// (strings.TrimSpace(query.Get("x"))).
func stripped(expression ast.Expr) ast.Expr {
	for {
		call, isCall := expression.(*ast.CallExpr)
		if !isCall || len(call.Args) != 1 {
			return expression
		}
		if selector, isSelector := call.Fun.(*ast.SelectorExpr); isSelector && (selector.Sel.Name == "Get" || selector.Sel.Name == "Has") {
			return expression
		}
		expression = call.Args[0]
	}
}

// errorless tells a branch that ends with an answer and no error (return 0,
// false, nil), which a reader of one query value gives where none was sent.
func errorless(block *ast.BlockStmt) bool {
	last, returns := block.List[len(block.List)-1].(*ast.ReturnStmt)
	return returns && len(last.Results) > 1 && identOf(last.Results[len(last.Results)-1]) == "nil"
}

// lenCall is whether an expression is len(…).
func lenCall(expression ast.Expr) bool {
	call, isCall := expression.(*ast.CallExpr)
	if !isCall {
		return false
	}
	ident, isIdent := call.Fun.(*ast.Ident)
	return isIdent && ident.Name == "len"
}
