package main

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// follower follows handlers and the functions they call (asked_paths.go).
type follower struct {
	code    source
	fileSet *token.FileSet
	// functions and methods of the core and the organization module, the
	// methods by their own name alone.
	functions map[string]*ast.FuncDecl
	methods   map[string][]*ast.FuncDecl
	// owners are the types those methods are of.
	owners map[string]bool
	// shared are the variables of a package, not a function's.
	shared map[*ast.Object]bool
	// telling are the functions whose way through matters: they ask, refuse
	// or take a function that may.
	telling map[*ast.FuncDecl]bool
	// refusals are the functions that always answer an error.
	refusals map[*ast.FuncDecl]bool
	// known are the ends of a function given these values, once followed.
	known map[string]knownEnds
	going map[string]bool
	// asks says a way met asks its person (askBeforeActing), opens that one
	// asks what it opens (askBeforeOpening).
	asks, opens bool
	widest      int
	// steps are how many calls it may still go into for one handler.
	steps int
	// last is where each variable is named last: past it, what a way knew of
	// it tells nothing, and ways that differed in it alone are one.
	last map[*ast.Object]token.Pos
}

type knownEnds struct {
	ends        [][]wayValue
	asks, opens bool
}

// The calls a way ends at: the person asked, or nothing found to ask them,
// and the request refused.
var (
	askingCalls   = []string{"askBeforeActing", "askingNoOne"}
	refusingCalls = []string{"apiError", "apiErrorAndFlush", "apiErrorFrom", "apiErrorWithCause", "writeAPIError", "writeAPIErrorWithReference",
		"refuseInOwnForm", "oauthProtocolError", "oauthProtocolErrorFrom", "oauthServerError", "panic"}
)

// answeredErrors tell a handler the request has its answer: its person asked,
// or it refused.
var answeredErrors = []string{"errUserKeyAsked", "errAnswered"}

// answerWriters are the event's own answers, which refuse by a status of 400 or more.
var answerWriters = []string{"JSON", "NoContent", "String", "HTML", "Blob", "Error"}

// How deep it goes into calls, and how many for one handler: past them a
// call is one it knows nothing of, so that its way ends unasked.
const (
	deepestCall = 24
	mostCalls   = 4000
)

func newFollower(code source, fileSet *token.FileSet, files []*ast.File) *follower {
	follow := &follower{
		code: code, fileSet: fileSet, widest: 512,
		functions: map[string]*ast.FuncDecl{}, methods: map[string][]*ast.FuncDecl{}, owners: map[string]bool{},
		shared: map[*ast.Object]bool{}, last: map[*ast.Object]token.Pos{},
		telling: map[*ast.FuncDecl]bool{}, refusals: map[*ast.FuncDecl]bool{},
		known: map[string]knownEnds{}, going: map[string]bool{},
	}
	declared := []*ast.FuncDecl{}
	for _, file := range files {
		if file.Scope != nil {
			for _, object := range file.Scope.Objects {
				follow.shared[object] = true
			}
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if ident, isIdent := node.(*ast.Ident); isIdent && ident.Obj != nil {
				follow.last[ident.Obj] = max(follow.last[ident.Obj], ident.Pos())
			}
			return true
		})
		for _, declaration := range file.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction || function.Body == nil {
				continue
			}
			declared = append(declared, function)
			if function.Recv == nil {
				follow.functions[function.Name.Name] = function
			} else {
				follow.methods[function.Name.Name] = append(follow.methods[function.Name.Name], function)
				follow.owners[typeIdent(function.Recv.List[0].Type)] = true
			}
		}
	}
	follow.tell(declared)
	follow.refuse(declared)
	return follow
}

func answersFunction(function *ast.FuncDecl) bool {
	return function.Type.Results != nil &&
		slices.ContainsFunc(function.Type.Results.List, func(field *ast.Field) bool { _, is := field.Type.(*ast.FuncType); return is })
}

// exported is a function the core writes for the module, which reads it as
// leafen.Name; the core's own names it reads are put back already (module.go).
func (follow *follower) exported(selector *ast.SelectorExpr) *ast.FuncDecl {
	if isPackage(selector, moduleImport) {
		return follow.functions[selector.Sel.Name]
	}
	return nil
}

// called is the name of what a call calls, as the core names it.
func (follow *follower) called(call *ast.CallExpr) string {
	switch function := call.Fun.(type) {
	case *ast.Ident:
		return function.Name
	case *ast.SelectorExpr:
		return function.Sel.Name
	}
	return ""
}

// call follows a call: into the function called where its way through
// matters, and into the closures handed to one that isn't read here.
func (follow *follower) call(frame *wayFrame, call *ast.CallExpr, facts wayFacts) []wayAnswer {
	name := follow.called(call)
	answers := []wayAnswer{}
	for _, handed := range follow.values(frame, append([]ast.Expr{&ast.BadExpr{}}, call.Args...), facts) {
		answers = append(answers, follow.callWith(frame, call, name, handed.facts, handed.values[1:])...)
	}
	return answers
}

func (follow *follower) callWith(frame *wayFrame, call *ast.CallExpr, name string, facts wayFacts, handed []wayValue) []wayAnswer {
	selector, _ := call.Fun.(*ast.SelectorExpr)
	switch {
	case slices.Contains(askingCalls, name):
		follow.asks = follow.asks || name == "askBeforeActing"
		return nil
	case name == "askBeforeOpening":
		// True, it asked its person and the request has its answer: the way that goes on is the other.
		follow.opens = true
		return []wayAnswer{{facts, []wayValue{{kind: valueFalse}, {kind: valueNil}}}}
	case slices.Contains(refusingCalls, name):
		return nil
	case selector != nil && slices.Contains(answerWriters, name) && len(call.Args) > 0 && refusingStatus(call.Args[0]):
		return nil
	case name == "userKeyAsksWhereItActs":
		return one(facts, wayValue{kind: valueTrue})
	case name == "userKeyOf" && len(call.Args) == 1:
		// The call is a key's: it asks its person.
		return []wayAnswer{{facts, []wayValue{{}, {kind: valueTrue}}}}
	case name == "rehearseBeforeAsking":
		return one(letGoHanded(facts, handed), wayValue{})
	case selector != nil && isPackage(selector, "errors") && name == "New", selector != nil && isPackage(selector, "fmt") && name == "Errorf":
		return one(facts, wayValue{kind: valueSet})
	case selector != nil && isPackage(selector, "errors") && name == "Join" && slices.ContainsFunc(handed, func(value wayValue) bool { return value.kind == valueSet }):
		return one(facts, wayValue{kind: valueSet})
	case name == "storageFailure" && len(call.Args) == 1:
		return follow.errorIs(call, facts, handed)
	case selector != nil && isPackage(selector, "errors") && (name == "Is" || name == "As" || name == "AsType"):
		return follow.errorIs(call, facts, handed)
	}
	// A function held in a variable, or one of the packages read here.
	function := wayValue{}
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		function = follow.held(fun, facts)
	case *ast.FuncLit:
		function = wayValue{kind: valueFunction, closure: fun, among: facts}
	case *ast.SelectorExpr:
		if own := follow.exported(fun); own != nil {
			function = wayValue{kind: valueFunction, declared: own}
			break
		}
		// A field that holds a function, or a method.
		answers := []wayAnswer{}
		for _, record := range follow.value(frame, fun, facts) {
			if record.value().kind == valueFunction {
				answers = append(answers, follow.into(frame, record.value(), record.facts, handed)...)
			} else {
				answers = append(answers, follow.method(frame, fun, record.facts, handed)...)
			}
		}
		return answers
	case *ast.CallExpr:
		// A maker's function, called at once.
		answers := []wayAnswer{}
		for _, made := range follow.value(frame, fun, facts) {
			if made.value().kind != valueFunction {
				answers = append(answers, follow.unread(frame, "", made.facts, handed)...)
				continue
			}
			answers = append(answers, follow.into(frame, made.value(), made.facts, handed)...)
		}
		return answers
	}
	if function.kind == valueFunction {
		return follow.into(frame, function, facts, handed)
	}
	return follow.unread(frame, name, facts, handed)
}

func isPackage(selector *ast.SelectorExpr, name string) bool {
	pack, named := selector.X.(*ast.Ident)
	return named && pack.Name == name && pack.Obj == nil
}

// refusingStatus tells net/http's name of a status that refuses.
func refusingStatus(expression ast.Expr) bool {
	selector, isSelector := expression.(*ast.SelectorExpr)
	return isSelector && isPackage(selector, "http") && slices.ContainsFunc(refusingStatuses, func(status string) bool { return selector.Sel.Name == status })
}

var refusingStatuses = strings.Fields(`StatusBadRequest StatusUnauthorized StatusForbidden StatusNotFound StatusMethodNotAllowed StatusConflict
	StatusGone StatusPreconditionFailed StatusRequestEntityTooLarge StatusUnprocessableEntity StatusLocked StatusPreconditionRequired
	StatusTooManyRequests StatusInternalServerError StatusBadGateway StatusServiceUnavailable StatusGatewayTimeout`)

// errorIs is errors.Is and errors.As: never of no error, nor of one a
// request already answered gives back, whose way ended there.
func (follow *follower) errorIs(call *ast.CallExpr, facts wayFacts, handed []wayValue) []wayAnswer {
	if len(call.Args) > 0 && handed[0].kind == valueNil {
		return one(facts, wayValue{kind: valueFalse})
	}
	if len(call.Args) > 1 {
		if target, named := call.Args[1].(*ast.Ident); named && slices.Contains(answeredErrors, target.Name) {
			return one(facts, wayValue{kind: valueFalse})
		}
	}
	known := facts
	if len(call.Args) > 0 {
		known = learned(facts, call.Args[0], wayValue{kind: valueSet})
	}
	return []wayAnswer{{known, []wayValue{{kind: valueTrue}}}, {facts, []wayValue{{kind: valueFalse}}}}
}

// method follows a method call: into the method of its receiver's type, or
// into each of that name read here where the type isn't told.
func (follow *follower) method(frame *wayFrame, selector *ast.SelectorExpr, facts wayFacts, handed []wayValue) []wayAnswer {
	among := []*ast.FuncDecl{}
	kind := follow.typeOf(selector.X, 0)
	for _, method := range follow.methods[selector.Sel.Name] {
		if (fields(method.Type.Params) == len(handed) || isVariadic(method.Type.Params)) && (kind == "" || typeIdent(method.Recv.List[0].Type) == kind) {
			among = append(among, method)
		}
	}
	if len(among) == 0 {
		return follow.unread(frame, selector.Sel.Name, facts, handed)
	}
	answers := []wayAnswer{}
	for _, method := range among {
		answers = append(answers, follow.into(frame, wayValue{kind: valueFunction, declared: method}, facts, handed)...)
	}
	return answers
}

func fields(list *ast.FieldList) int {
	if list == nil {
		return 0
	}
	return list.NumFields()
}

func isVariadic(list *ast.FieldList) bool {
	if list == nil || len(list.List) == 0 {
		return false
	}
	_, variadic := list.List[len(list.List)-1].Type.(*ast.Ellipsis)
	return variadic
}

// unread is a call of a function not read here — another package's, or one
// kept in a field: what it answers isn't told, and what is handed to it as a
// function is called by it or, but for a transaction, isn't.
func (follow *follower) unread(frame *wayFrame, name string, facts wayFacts, handed []wayValue) []wayAnswer {
	inside := slices.IndexFunc(handed, func(value wayValue) bool { return value.kind == valueFunction && follow.matters(value) })
	if inside < 0 {
		return []wayAnswer{{facts: letGoHanded(facts, handed)}}
	}
	handed, facts = handed[inside:inside+1], letGoHanded(facts, slices.Delete(slices.Clone(handed), inside, inside+1))
	transaction := name == "RunInTransaction" || name == "AuxRunInTransaction"
	answers := []wayAnswer{}
	for _, answer := range follow.into(frame, handed[0], facts, nil) {
		value := wayValue{}
		if transaction && answer.value().kind == valueSet {
			value.kind = valueSet
		}
		answers = append(answers, wayAnswer{answer.facts, []wayValue{value}})
	}
	if !transaction {
		answers = append(answers, wayAnswer{facts: facts})
	}
	return answers
}

// into follows a function's body with what it is handed, and is each way
// back from it.
func (follow *follower) into(frame *wayFrame, value wayValue, facts wayFacts, handed []wayValue) []wayAnswer {
	kind, body, from, to := (*ast.FuncType)(nil), (*ast.BlockStmt)(nil), token.NoPos, token.NoPos
	if value.closure != nil {
		kind, body, from, to = value.closure.Type, value.closure.Body, value.closure.Pos(), value.closure.End()
	} else {
		// One that neither asks nor refuses is gone into for the function
		// handed to it that does, or for the handler it makes.
		if !follow.telling[value.declared] && !slices.ContainsFunc(handed, follow.matters) &&
			!(frame.depth == 0 && answersFunction(value.declared)) {
			answer := follow.unread(frame, value.declared.Name.Name, facts, handed)
			if follow.refusals[value.declared] {
				answer[0].values = []wayValue{{kind: valueSet}}
			}
			return answer
		}
		kind, body, from, to = value.declared.Type, value.declared.Body, value.declared.Pos(), value.declared.End()
	}
	follow.steps--
	if frame.depth >= deepestCall || follow.steps < 0 {
		return []wayAnswer{{facts: facts}}
	}
	// A function that takes no function and holds none ends the same each time.
	plain := value.declared != nil && !slices.ContainsFunc(handed, func(value wayValue) bool { return value.kind == valueFunction || value.literal != nil })
	key := ""
	if plain {
		key = value.key() + "@" + follow.fileSet.Position(from).String() + "(" + valuesKey(handed) + ")"
		if follow.going[key] {
			return nil
		}
		if known, before := follow.known[key]; before && frame.depth > 0 {
			follow.asks, follow.opens = follow.asks || known.asks, follow.opens || known.opens
			answers := make([]wayAnswer, 0, len(known.ends))
			for _, values := range known.ends {
				answers = append(answers, wayAnswer{facts, values})
			}
			return answers
		}
		follow.going[key] = true
		defer delete(follow.going, key)
		asks, opens := follow.asks, follow.opens
		follow.asks, follow.opens = false, false
		defer func() { follow.asks, follow.opens = follow.asks || asks, follow.opens || opens }()
	}
	inside := facts
	for variable, known := range value.among {
		if _, kept := inside[variable]; !kept {
			inside = inside.with(variable, known)
		}
	}
	index := 0
	for _, field := range kind.Params.List {
		for _, name := range field.Names {
			given := wayValue{}
			if _, rest := field.Type.(*ast.Ellipsis); !rest && index < len(handed) {
				given = handed[index]
			}
			inside = inside.with(name.Obj, given)
			index++
		}
	}
	own := &wayFrame{results: kind.Results, breaks: map[string][]wayFacts{}, continues: map[string][]wayFacts{}, from: from, to: to, depth: frame.depth + 1}
	if kind.Results != nil {
		for _, field := range kind.Results.List {
			if named, isIdent := field.Type.(*ast.Ident); isIdent {
				first := wayValue{kind: map[string]valueKind{"error": valueNil, "bool": valueFalse, "string": valueText}[named.Name]}
				for _, name := range field.Names {
					inside = inside.with(name.Obj, first)
				}
			}
		}
	}
	for _, left := range follow.block(own, body.List, []wayFacts{inside}) {
		own.ends = append(own.ends, wayEnd{facts: left, at: body.Rbrace})
	}
	answers, seen := []wayAnswer{}, map[string]bool{}
	ends := [][]wayValue{}
	for _, end := range own.ends {
		back := end.facts
		if value.closure == nil {
			back = facts
			if !plain {
				back = end.facts.outside(from, to)
			}
		} else {
			back = back.outside(from, to)
		}
		so := valuesKey(end.values)
		if at := so + "|" + back.key(); !seen[at] {
			seen[at] = true
			answers = append(answers, wayAnswer{back, end.values})
			if plain {
				ends = append(ends, end.values)
			}
		}
	}
	if plain {
		follow.known[key] = knownEnds{ends, follow.asks, follow.opens}
	}
	if frame.depth == 0 {
		frame.ends = own.ends
	}
	return answers
}
