package main

import (
	"go/ast"
	"go/token"
	"slices"
)

// The ways through a function that end without its person asked: every
// branch is followed with what is known of its variables (asked_values.go),
// a way stopping where it asks (askBeforeActing), finds nothing to ask
// (askingNoOne) or refuses the request, and the ways left at a return are
// its unasked ends. A handler of a route that asks where it acts has none:
// one left out in a branch let the call through, its person not asked, with
// a line in the server's log and nothing else.

// wayEnd is a return reached unasked, with what it gives back.
type wayEnd struct {
	facts  wayFacts
	values []wayValue
	at     token.Pos
}

// wayFrame is a function being followed.
type wayFrame struct {
	results *ast.FieldList
	ends    []wayEnd
	// breaks and continues are the ways that left a loop or a switch, by label.
	breaks, continues map[string][]wayFacts
	// throughs are the ways a case falls through to the next.
	throughs []wayFacts
	// from and to are where the function is written.
	from, to token.Pos
	depth    int
}

func (frame *wayFrame) named() []*ast.Object {
	variables := []*ast.Object{}
	if frame.results != nil {
		for _, field := range frame.results.List {
			for _, name := range field.Names {
				variables = append(variables, name.Obj)
			}
		}
	}
	return variables
}

func (follow *follower) block(frame *wayFrame, list []ast.Stmt, ways []wayFacts) []wayFacts {
	for _, statement := range list {
		if len(ways) == 0 {
			return nil
		}
		ways = distinct(follow.past(frame, follow.statement(frame, statement, "", ways), statement.End()))
		if len(ways) > follow.widest {
			// Too many to tell apart: what they know is let go.
			ways = []wayFacts{{}}
		}
	}
	return ways
}

func (follow *follower) statement(frame *wayFrame, statement ast.Stmt, label string, ways []wayFacts) []wayFacts {
	switch statement := statement.(type) {
	case nil, *ast.EmptyStmt, *ast.DeferStmt, *ast.GoStmt:
		return ways
	case *ast.BlockStmt:
		return follow.block(frame, statement.List, ways)
	case *ast.LabeledStmt:
		return follow.statement(frame, statement.Stmt, statement.Label.Name, ways)
	case *ast.ExprStmt:
		return follow.effects(frame, ways, statement.X)
	case *ast.SendStmt:
		return follow.effects(frame, ways, statement.Chan, statement.Value)
	case *ast.IncDecStmt:
		return ways
	case *ast.DeclStmt:
		return follow.declaration(frame, statement, ways)
	case *ast.AssignStmt:
		return follow.assignment(frame, statement, ways)
	case *ast.ReturnStmt:
		follow.returning(frame, statement, ways)
		return nil
	case *ast.BranchStmt:
		name := ""
		if statement.Label != nil {
			name = statement.Label.Name
		}
		switch statement.Tok {
		case token.BREAK:
			frame.breaks[name] = append(frame.breaks[name], ways...)
		case token.CONTINUE:
			frame.continues[name] = append(frame.continues[name], ways...)
		case token.FALLTHROUGH:
			frame.throughs = append(frame.throughs, ways...)
		}
		return nil
	case *ast.IfStmt:
		ways = follow.statement(frame, statement.Init, "", ways)
		held, not := follow.conditions(frame, statement.Cond, ways)
		left := follow.block(frame, statement.Body.List, distinct(held))
		if statement.Else != nil {
			return append(left, follow.statement(frame, statement.Else, "", distinct(not))...)
		}
		return append(left, not...)
	case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
		// A break or a continue in it is its own, not the one's around it.
		breaks, continues := frame.breaks[""], frame.continues[""]
		delete(frame.breaks, "")
		if _, loops := statement.(*ast.ForStmt); loops {
			delete(frame.continues, "")
		} else if _, loops = statement.(*ast.RangeStmt); loops {
			delete(frame.continues, "")
		} else {
			continues = nil
		}
		ways = follow.leavable(frame, statement, label, ways)
		frame.breaks[""] = breaks
		frame.continues[""] = append(continues, frame.continues[""]...)
		return ways
	}
	return ways
}

// leavable follows a statement a break leaves.
func (follow *follower) leavable(frame *wayFrame, statement ast.Stmt, label string, ways []wayFacts) []wayFacts {
	switch statement := statement.(type) {
	case *ast.ForStmt:
		ways = follow.statement(frame, statement.Init, "", ways)
		ways = distinct(letGo(ways, given(statement.Body)))
		held, not := ways, []wayFacts(nil)
		if statement.Cond != nil {
			held, not = follow.conditions(frame, statement.Cond, ways)
		}
		if countsFromNothing(statement) {
			not = nil
		}
		around := follow.looped(frame, statement.Body, label, distinct(held))
		if statement.Cond != nil {
			not = append(not, around...)
		}
		return append(letGo(not, given(statement.Body)), takeWays(frame.breaks, label)...)
	case *ast.RangeStmt:
		ways = follow.effects(frame, ways, statement.X)
		ways = distinct(letGo(ways, given(statement)))
		around := follow.looped(frame, statement.Body, label, ways)
		ways = append(append([]wayFacts{}, ways...), letGo(around, given(statement))...)
		return append(ways, takeWays(frame.breaks, label)...)
	case *ast.SwitchStmt:
		return follow.switched(frame, statement, label, ways)
	case *ast.TypeSwitchStmt:
		ways = follow.statement(frame, statement.Init, "", ways)
		ways = follow.statement(frame, statement.Assign, "", ways)
		return follow.clauses(frame, statement.Body, label, ways)
	case *ast.SelectStmt:
		return follow.clauses(frame, statement.Body, label, ways)
	}
	return ways
}

// countsFromNothing tells a loop that goes around at least once: for i := 0; i < 3.
func countsFromNothing(loop *ast.ForStmt) bool {
	first, begins := loop.Init.(*ast.AssignStmt)
	until, compares := loop.Cond.(*ast.BinaryExpr)
	if !begins || !compares || until.Op != token.LSS || len(first.Rhs) != 1 {
		return false
	}
	from, written := first.Rhs[0].(*ast.BasicLit)
	most, counted := until.Y.(*ast.BasicLit)
	return written && counted && from.Value == "0" && most.Kind == token.INT && most.Value != "0"
}

// looped goes through a loop's body once: the ways that come around.
func (follow *follower) looped(frame *wayFrame, body *ast.BlockStmt, label string, ways []wayFacts) []wayFacts {
	return append(follow.block(frame, body.List, ways), takeWays(frame.continues, label)...)
}

// clauses goes through each clause of a type switch or a select, and past
// them where none is the default.
func (follow *follower) clauses(frame *wayFrame, body *ast.BlockStmt, label string, ways []wayFacts) []wayFacts {
	left, whole := []wayFacts{}, false
	for _, statement := range body.List {
		switch clause := statement.(type) {
		case *ast.CaseClause:
			whole = whole || clause.List == nil
			left = append(left, follow.block(frame, clause.Body, ways)...)
		case *ast.CommClause:
			whole = true
			left = append(left, follow.block(frame, clause.Body, follow.statement(frame, clause.Comm, "", ways))...)
		}
	}
	if !whole {
		left = append(left, ways...)
	}
	return append(left, takeWays(frame.breaks, label)...)
}

// switched goes through a switch's cases in their order, each taken by the
// ways the ones before it left.
func (follow *follower) switched(frame *wayFrame, statement *ast.SwitchStmt, label string, ways []wayFacts) []wayFacts {
	ways = follow.statement(frame, statement.Init, "", ways)
	left, taken := []wayFacts{}, map[*ast.CaseClause][]wayFacts{}
	var fallback *ast.CaseClause
	for _, each := range statement.Body.List {
		clause := each.(*ast.CaseClause)
		if clause.List == nil {
			fallback = clause
		}
		for _, choice := range clause.List {
			condition := choice
			if statement.Tag != nil {
				condition = &ast.BinaryExpr{X: statement.Tag, OpPos: choice.Pos(), Op: token.EQL, Y: choice}
			}
			held, not := follow.conditions(frame, condition, ways)
			taken[clause] = append(taken[clause], held...)
			ways = distinct(not)
		}
	}
	if fallback != nil {
		taken[fallback] = ways
	} else {
		left = append(left, ways...)
	}
	through := []wayFacts(nil)
	for _, each := range statement.Body.List {
		clause := each.(*ast.CaseClause)
		left = append(left, follow.block(frame, clause.Body, distinct(append(taken[clause], through...)))...)
		through, frame.throughs = frame.throughs, nil
	}
	return append(left, takeWays(frame.breaks, label)...)
}

// takeWays takes the ways that left for this loop or switch: unlabeled, or by its label.
func takeWays(from map[string][]wayFacts, label string) []wayFacts {
	ways := from[""]
	delete(from, "")
	if label != "" {
		ways = append(ways, from[label]...)
		delete(from, label)
	}
	return ways
}

// past lets go of what is known of variables not named again after a place.
func (follow *follower) past(frame *wayFrame, ways []wayFacts, at token.Pos) []wayFacts {
	left := make([]wayFacts, 0, len(ways))
	for _, facts := range ways {
		for variable := range facts {
			own := variable.Pos() >= frame.from && variable.Pos() < frame.to && !slices.Contains(frame.named(), variable)
			if last, named := follow.last[variable]; own && named && last < at {
				facts = facts.with(variable, wayValue{})
			}
		}
		left = append(left, facts)
	}
	return left
}

func letGo(ways []wayFacts, variables map[*ast.Object]bool) []wayFacts {
	left := make([]wayFacts, 0, len(ways))
	for _, facts := range ways {
		left = append(left, facts.without(variables))
	}
	return left
}

func (follow *follower) declaration(frame *wayFrame, statement *ast.DeclStmt, ways []wayFacts) []wayFacts {
	general, isGeneral := statement.Decl.(*ast.GenDecl)
	if !isGeneral || general.Tok != token.VAR {
		return ways
	}
	for _, spec := range general.Specs {
		values := spec.(*ast.ValueSpec)
		left := make([]ast.Expr, 0, len(values.Names))
		for _, name := range values.Names {
			left = append(left, name)
		}
		if len(values.Values) > 0 {
			ways = follow.give(frame, left, values.Values, ways)
			continue
		}
		first := wayValue{}
		switch kind := values.Type.(type) {
		case *ast.Ident:
			first.kind = map[string]valueKind{"error": valueNil, "bool": valueFalse, "string": valueText}[kind.Name]
		case *ast.StarExpr, *ast.FuncType, *ast.MapType:
			first.kind = valueNil
		}
		for index, facts := range ways {
			for _, name := range values.Names {
				facts = facts.with(name.Obj, first)
			}
			ways[index] = facts
		}
	}
	return ways
}

func (follow *follower) assignment(frame *wayFrame, statement *ast.AssignStmt, ways []wayFacts) []wayFacts {
	if statement.Tok != token.ASSIGN && statement.Tok != token.DEFINE {
		return letGo(follow.effects(frame, ways, statement.Rhs...), given(statement))
	}
	return follow.give(frame, statement.Lhs, statement.Rhs, ways)
}

// give gives variables what the expressions, or the one call, answer.
func (follow *follower) give(frame *wayFrame, left, right []ast.Expr, ways []wayFacts) []wayFacts {
	after := []wayFacts{}
	for _, facts := range ways {
		for _, answer := range follow.values(frame, right, facts) {
			known := answer.facts
			for index, variable := range left {
				ident, isIdent := variable.(*ast.Ident)
				if !isIdent || ident.Name == "_" {
					continue
				}
				value := wayValue{}
				if index < len(answer.values) {
					value = answer.values[index]
				}
				known = known.with(ident.Obj, value)
			}
			after = append(after, known)
		}
	}
	return after
}

func (follow *follower) returning(frame *wayFrame, statement *ast.ReturnStmt, ways []wayFacts) {
	for _, facts := range ways {
		if len(statement.Results) == 0 {
			values := []wayValue{}
			for _, variable := range frame.named() {
				values = append(values, facts[variable])
			}
			frame.ends = append(frame.ends, wayEnd{facts, values, statement.Pos()})
			continue
		}
		for _, answer := range follow.values(frame, statement.Results, facts) {
			frame.ends = append(frame.ends, wayEnd{answer.facts, answer.values, statement.Pos()})
		}
	}
}
