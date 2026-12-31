package main

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// wayAnswer is one way past an expression: what is known then, and what the
// expression gave.
type wayAnswer struct {
	facts  wayFacts
	values []wayValue
}

func (answer wayAnswer) value() wayValue {
	if len(answer.values) == 1 {
		return answer.values[0]
	}
	return wayValue{}
}

func one(facts wayFacts, value wayValue) []wayAnswer {
	return []wayAnswer{{facts, []wayValue{value}}}
}

// effects follows expressions for the calls in them alone.
func (follow *follower) effects(frame *wayFrame, ways []wayFacts, expressions ...ast.Expr) []wayFacts {
	for _, expression := range expressions {
		if expression == nil {
			continue
		}
		after := []wayFacts{}
		for _, facts := range ways {
			for _, answer := range follow.value(frame, expression, facts) {
				after = append(after, answer.facts)
			}
		}
		ways = distinct(after)
	}
	return ways
}

// values follows several expressions in their order, or the one call that
// answers several values.
func (follow *follower) values(frame *wayFrame, expressions []ast.Expr, facts wayFacts) []wayAnswer {
	if len(expressions) == 1 {
		return follow.value(frame, expressions[0], facts)
	}
	answers := []wayAnswer{{facts: facts}}
	for _, expression := range expressions {
		next := []wayAnswer{}
		for _, so := range answers {
			for _, answer := range follow.value(frame, expression, so.facts) {
				next = append(next, wayAnswer{answer.facts, append(slices.Clone(so.values), answer.value())})
			}
		}
		answers = next
	}
	return answers
}

// value follows an expression: each way past it, with what it gave.
func (follow *follower) value(frame *wayFrame, expression ast.Expr, facts wayFacts) []wayAnswer {
	switch expression := expression.(type) {
	case *ast.ParenExpr:
		return follow.value(frame, expression.X, facts)
	case *ast.Ident:
		return one(facts, follow.held(expression, facts))
	case *ast.BasicLit:
		if text, written := follow.code.constant(expression); written {
			return one(facts, wayValue{kind: valueText, text: text})
		}
		if expression.Value == `""` {
			return one(facts, wayValue{kind: valueText})
		}
		return one(facts, wayValue{})
	case *ast.FuncLit:
		return one(facts, wayValue{kind: valueFunction, closure: expression, among: facts})
	case *ast.CompositeLit:
		answers := []wayAnswer{}
		for _, left := range follow.effects(frame, []wayFacts{facts}, expression.Elts...) {
			answers = append(answers, wayAnswer{left, []wayValue{{kind: valueSet, literal: expression, among: left}}})
		}
		return answers
	case *ast.CallExpr:
		return follow.call(frame, expression, facts)
	case *ast.UnaryExpr:
		if expression.Op == token.NOT {
			return follow.decided(frame, expression, facts)
		}
		answers := follow.value(frame, expression.X, facts)
		if variable, isVariable := expression.X.(*ast.Ident); isVariable {
			// Whoever has its address may give it another value.
			answers = one(facts.with(variable.Obj, wayValue{}), wayValue{})
		}
		for index, answer := range answers {
			address := wayValue{}
			if expression.Op == token.AND {
				address = wayValue{kind: valueSet, literal: answer.value().literal, among: answer.value().among}
			}
			answers[index].values = []wayValue{address}
		}
		return answers
	case *ast.BinaryExpr:
		switch expression.Op {
		case token.LAND, token.LOR, token.EQL, token.NEQ:
			return follow.decided(frame, expression, facts)
		}
		return follow.unknown(frame, facts, expression.X, expression.Y)
	case *ast.SelectorExpr:
		if function := follow.exported(expression); function != nil {
			return one(facts, wayValue{kind: valueFunction, declared: function})
		}
		answers := []wayAnswer{}
		for _, record := range follow.value(frame, expression.X, facts) {
			answers = append(answers, follow.field(frame, record.value(), expression.Sel.Name, record.facts)...)
		}
		return answers
	case *ast.KeyValueExpr:
		return follow.unknown(frame, facts, expression.Value)
	case *ast.IndexExpr:
		return follow.unknown(frame, facts, expression.X, expression.Index)
	case *ast.SliceExpr:
		return follow.unknown(frame, facts, expression.X, expression.Low, expression.High)
	case *ast.StarExpr:
		answers := follow.value(frame, expression.X, facts)
		for index, answer := range answers {
			if answer.value().literal == nil {
				answers[index].values = []wayValue{{}}
			}
		}
		return answers
	case *ast.TypeAssertExpr:
		return follow.unknown(frame, facts, expression.X)
	}
	return one(facts, wayValue{})
}

// field is a record's field, where the record was written out here with it.
func (follow *follower) field(frame *wayFrame, record wayValue, name string, facts wayFacts) []wayAnswer {
	if record.literal != nil {
		for _, element := range record.literal.Elts {
			pair, isPair := element.(*ast.KeyValueExpr)
			if !isPair {
				continue
			}
			if key, named := pair.Key.(*ast.Ident); !named || key.Name != name {
				continue
			}
			switch value := pair.Value.(type) {
			case *ast.FuncLit:
				return one(facts, wayValue{kind: valueFunction, closure: value, among: record.among})
			case *ast.Ident:
				return one(facts, follow.held(value, record.among))
			}
		}
	}
	return one(facts, wayValue{})
}

// unknown follows the expressions inside one whose value isn't told.
func (follow *follower) unknown(frame *wayFrame, facts wayFacts, inside ...ast.Expr) []wayAnswer {
	answers := []wayAnswer{}
	for _, left := range follow.effects(frame, []wayFacts{facts}, inside...) {
		answers = append(answers, wayAnswer{facts: left, values: []wayValue{{}}})
	}
	return answers
}

// held is what a name is known to hold.
func (follow *follower) held(ident *ast.Ident, facts wayFacts) wayValue {
	switch ident.Name {
	case "true":
		return wayValue{kind: valueTrue}
	case "false":
		return wayValue{kind: valueFalse}
	case "nil":
		return wayValue{kind: valueNil}
	}
	if ident.Obj != nil {
		if value, known := facts[ident.Obj]; known {
			return value
		}
		if ident.Obj.Kind == ast.Var && !follow.shared[ident.Obj] || ident.Obj.Kind == ast.Typ {
			return wayValue{}
		}
	}
	if text, constant := follow.code.consts[ident.Name]; constant {
		return wayValue{kind: valueText, text: text}
	}
	if function := follow.functions[ident.Name]; function != nil {
		return wayValue{kind: valueFunction, declared: function}
	}
	// The errors a package names: errPageMissing.
	if strings.HasPrefix(ident.Name, "err") || strings.HasPrefix(ident.Name, "Err") {
		return wayValue{kind: valueSet}
	}
	return wayValue{}
}

// decided follows a yes or no as a value.
func (follow *follower) decided(frame *wayFrame, expression ast.Expr, facts wayFacts) []wayAnswer {
	held, not := follow.condition(frame, expression, facts)
	answers := make([]wayAnswer, 0, len(held)+len(not))
	for _, left := range held {
		answers = append(answers, wayAnswer{left, []wayValue{{kind: valueTrue}}})
	}
	for _, left := range not {
		answers = append(answers, wayAnswer{left, []wayValue{{kind: valueFalse}}})
	}
	return answers
}

func (follow *follower) conditions(frame *wayFrame, expression ast.Expr, ways []wayFacts) (held, not []wayFacts) {
	for _, facts := range ways {
		yes, no := follow.condition(frame, expression, facts)
		held, not = append(held, yes...), append(not, no...)
	}
	return held, not
}

// condition is the ways on which an expression holds and those on which it
// doesn't, each knowing what that tells of the variable it asks about.
func (follow *follower) condition(frame *wayFrame, expression ast.Expr, facts wayFacts) (held, not []wayFacts) {
	switch expression := expression.(type) {
	case *ast.ParenExpr:
		return follow.condition(frame, expression.X, facts)
	case *ast.UnaryExpr:
		if expression.Op == token.NOT {
			not, held = follow.condition(frame, expression.X, facts)
			return held, not
		}
	case *ast.BinaryExpr:
		switch expression.Op {
		case token.LAND:
			held, not = follow.condition(frame, expression.X, facts)
			held, also := follow.conditions(frame, expression.Y, held)
			return held, append(not, also...)
		case token.LOR:
			held, not = follow.condition(frame, expression.X, facts)
			also, not := follow.conditions(frame, expression.Y, not)
			return append(held, also...), not
		case token.EQL, token.NEQ:
			held, not = follow.same(frame, expression.X, expression.Y, facts)
			if expression.Op == token.NEQ {
				return not, held
			}
			return held, not
		}
	}
	for _, answer := range follow.value(frame, expression, facts) {
		switch answer.value().kind {
		case valueTrue:
			held = append(held, answer.facts)
		case valueFalse:
			not = append(not, answer.facts)
		default:
			held = append(held, learned(answer.facts, expression, wayValue{kind: valueTrue}))
			not = append(not, learned(answer.facts, expression, wayValue{kind: valueFalse}))
		}
	}
	return held, not
}

// learned keeps what a branch tells of the variable it asked about.
func learned(facts wayFacts, expression ast.Expr, value wayValue) wayFacts {
	if ident, isIdent := expression.(*ast.Ident); isIdent {
		return facts.with(ident.Obj, value)
	}
	return facts
}

// same is the ways on which two values are the same, and those on which
// they aren't.
func (follow *follower) same(frame *wayFrame, left, right ast.Expr, facts wayFacts) (held, not []wayFacts) {
	for _, answer := range follow.values(frame, []ast.Expr{left, right}, facts) {
		first, second := answer.values[0], answer.values[1]
		if first.kind == valueNil || first.kind == valueText && second.kind == valueUnknown {
			first, second, left, right = second, first, right, left
		}
		switch {
		case first.kind == valueUnknown && second.kind == valueNil:
			held = append(held, learned(answer.facts, left, wayValue{kind: valueNil}))
			not = append(not, learned(answer.facts, left, wayValue{kind: valueSet}))
		case first.kind == valueUnknown && second.kind != valueUnknown && second.kind != valueSet:
			held = append(held, learned(answer.facts, left, second))
			not = append(not, answer.facts)
		case second.kind == valueNil:
			if first.kind == valueNil {
				held = append(held, answer.facts)
			} else {
				not = append(not, answer.facts)
			}
		case first.kind == valueText && second.kind == valueText:
			if first.text == second.text {
				held = append(held, answer.facts)
			} else {
				not = append(not, answer.facts)
			}
		default:
			held, not = append(held, answer.facts), append(not, answer.facts)
		}
	}
	return held, not
}
