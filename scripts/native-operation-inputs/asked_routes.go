package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"slices"
	"strings"
)

// The routes marked as asking the key's person where their handler acts
// (askedWhereItActs in internal/app/user_key_*_routes.go, and opensToMore,
// which asks an installed app's person alone) are held to it here: each one's handler is followed through every branch, and one that
// can end without having asked (askBeforeActing), found nothing to ask
// (askingNoOne) or refused is a fault, named with where it ends. The server
// itself can tell only once the change is made (noteUserKeyActedUnasked):
// sharing one table with everyone went through for months with that line in
// the log, the branch for a table alone never asking. The other way about, a
// handler that asks on a route whose rule doesn't say so asks no one, with
// no line in the log either, and is a fault unless askedKept says why. A
// route marked as asking where it opens a page (askedWhereItOpens) is held
// to a handler that can ask it (askBeforeOpening): most of its calls open
// nothing and end unasked.

// askedRule is a rule's method and path, and where it is written.
type askedRule struct {
	methods, path string
	opening       bool
	at            token.Pos
}

// askedKept are the routes whose rule doesn't say they ask though their
// handler can, each with why: a handler shared with one that does.
var askedKept = map[string]string{
	"POST /access-requests/{}/decline":        "gives no one anything; the handler is approving's too, which asks",
	"PUT /account/emails/primary":             "both addresses stay the account's; the handler is taking one away's too, which asks",
	"PATCH /admin/sso/managed-users/{}":       "a name or an address is given back the same way (user_key_sso_routes.go)",
	"POST /admin/sso/managed-users/{}/emails": "an address added is taken away again; the handler is taking one away's too, which asks",
	"PUT /admin/sso/managed-users/{}/emails":  "the address it was stays theirs; the handler is taking one away's too, which asks",
}

// askedMarks are the marks of a rule that asks (internal/app/user_key_acting_ask.go).
var askedMarks = []string{"askedWhereItActs", "askedWhereItOpens", "opensToMore"}

var askedPathValue = regexp.MustCompile(`\{[^/}]*\}`)

// checkAsked fails where a handler can act without the asking its rule says,
// and where one asks on a route whose rule doesn't say so, which asks no one.
func (code source) checkAsked(files []*ast.File, fileSet *token.FileSet) error {
	rules, problems := code.askedRules(files, fileSet)
	follow := newFollower(code, fileSet, files)
	routes := map[string][]ast.Expr{}
	code.eachRoute(files, func(method, path string, handler ast.Expr, _ *ast.FuncDecl) {
		route := method + " " + askedPathValue.ReplaceAllString(path, "{}")
		routes[route] = append(routes[route], handler)
	})
	marked := map[string]bool{}
	for _, rule := range rules {
		at, registered := fileSet.Position(rule.at), false
		for _, method := range strings.Fields(rule.methods) {
			route := method + " " + askedPathValue.ReplaceAllString(rule.path, "{}")
			marked[route] = true
			registered = registered || len(routes[route]) > 0
			for _, handler := range routes[route] {
				unasked := follow.handled(handler)
				if rule.opening {
					if !follow.opens {
						problems = append(problems, fmt.Sprintf("%s: %s %s is marked as asking its person where it opens a page, and its handler never asks (askBeforeOpening)",
							at, method, rule.path))
					}
					continue
				}
				for _, end := range unasked {
					problems = append(problems, fmt.Sprintf("%s: %s %s is marked as asking its person where it acts (%s), and its handler can end here without having asked: "+
						"call askBeforeActing before the change, or askingNoOne where there is nothing to ask", fileSet.Position(end), method, rule.path, at))
				}
			}
		}
		if !registered {
			problems = append(problems, fmt.Sprintf("%s: %s %s is marked as asking its person, and no route is registered for it here: its handler can't be checked",
				at, rule.methods, rule.path))
		}
	}
	for route, handlers := range routes {
		for _, handler := range handlers {
			if marked[route] || strings.HasPrefix(route, "GET ") {
				continue
			}
			if follow.handled(handler); follow.asks != (askedKept[route] != "") {
				if follow.asks {
					problems = append(problems, fmt.Sprintf("%s: %s asks its person (askBeforeActing), and its rule in internal/app/user_key_*_routes.go doesn't say so, "+
						"so it asks no one: mark it askedWhereItActs, or say why it goes unasked in askedKept", fileSet.Position(handler.Pos()), route))
				} else {
					problems = append(problems, route+" no longer asks its person: take it out of askedKept (scripts/native-operation-inputs/asked_routes.go)")
				}
			}
		}
	}
	if len(problems) == 0 {
		return nil
	}
	slices.Sort(problems)
	return errors.New(strings.Join(slices.Compact(problems), "\n"))
}

// handled is where a handler can end unasked and unrefused; asks and opens
// say after it what it can ask.
func (follow *follower) handled(handler ast.Expr) []token.Pos {
	frame := &wayFrame{breaks: map[string][]wayFacts{}, continues: map[string][]wayFacts{}}
	follow.asks, follow.opens, follow.steps = false, false, mostCalls
	unasked := []token.Pos{}
	for _, made := range follow.value(frame, handler, wayFacts{}) {
		value := made.value()
		if value.kind != valueFunction {
			if selector, isMethod := handler.(*ast.SelectorExpr); isMethod {
				kind := follow.typeOf(selector.X, 0)
				for _, method := range follow.methods[selector.Sel.Name] {
					if kind != "" && typeIdent(method.Recv.List[0].Type) != kind {
						continue
					}
					unasked = append(unasked, follow.unaskedEnds(wayValue{kind: valueFunction, declared: method}, made.facts)...)
				}
				continue
			}
			unasked = append(unasked, handler.Pos())
			continue
		}
		unasked = append(unasked, follow.unaskedEnds(value, made.facts)...)
	}
	slices.Sort(unasked)
	return slices.Compact(unasked)
}

// unaskedEnds follows a handler, and is its ends that give back no error.
func (follow *follower) unaskedEnds(value wayValue, facts wayFacts) []token.Pos {
	frame := &wayFrame{breaks: map[string][]wayFacts{}, continues: map[string][]wayFacts{}}
	follow.into(frame, value, facts, nil)
	ends := []token.Pos{}
	for _, end := range frame.ends {
		if len(end.values) != 1 || end.values[0].kind != valueSet {
			ends = append(ends, end.at)
		}
	}
	return ends
}

// askedRules reads the marked rules: userKeyRoute(…).askedWhereItActs(), and
// a rule userKeyEach makes for each route it lists.
func (code source) askedRules(files []*ast.File, fileSet *token.FileSet) ([]askedRule, []string) {
	rules, problems := []askedRule{}, []string{}
	read := map[token.Pos]bool{}
	marked := func(node ast.Node, taken func(route *ast.CallExpr, opening bool, at token.Pos)) {
		ast.Inspect(node, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall {
				return true
			}
			selector, isSelector := call.Fun.(*ast.SelectorExpr)
			if !isSelector || !slices.Contains(askedMarks, selector.Sel.Name) {
				return true
			}
			if route := ruleRoute(call); route != nil && !read[selector.Sel.Pos()] {
				read[selector.Sel.Pos()] = true
				taken(route, selector.Sel.Name == "askedWhereItOpens", selector.Sel.Pos())
			}
			return true
		})
	}
	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall || len(call.Args) == 0 {
				return true
			}
			if name, named := call.Fun.(*ast.Ident); !named || name.Name != "userKeyEach" {
				return true
			}
			marked(call.Args[0], func(_ *ast.CallExpr, opening bool, at token.Pos) {
				for _, argument := range call.Args[1:] {
					route, known := code.routePath(argument)
					methods, path, cut := strings.Cut(route, " /")
					if !known || !cut {
						problems = append(problems, fmt.Sprintf("%s: this route marked as asking its person can't be read", fileSet.Position(argument.Pos())))
						continue
					}
					rules = append(rules, askedRule{methods, "/" + path, opening, argument.Pos()})
				}
			})
			return true
		})
		marked(file, func(route *ast.CallExpr, opening bool, at token.Pos) {
			if len(route.Args) > 1 {
				methods, methodsKnown := code.routePath(route.Args[0])
				path, pathKnown := code.routePath(route.Args[1])
				if methodsKnown && pathKnown {
					rules = append(rules, askedRule{methods, path, opening, at})
					return
				}
			}
			problems = append(problems, fmt.Sprintf("%s: this route marked as asking its person can't be read", fileSet.Position(at)))
		})
	}
	return rules, problems
}

// ruleRoute is the userKeyRoute call a chain of a rule's words begins with.
func ruleRoute(call *ast.CallExpr) *ast.CallExpr {
	for call != nil {
		switch function := call.Fun.(type) {
		case *ast.Ident:
			if function.Name == "userKeyRoute" {
				return call
			}
			return nil
		case *ast.SelectorExpr:
			call, _ = function.X.(*ast.CallExpr)
		default:
			return nil
		}
	}
	return nil
}
