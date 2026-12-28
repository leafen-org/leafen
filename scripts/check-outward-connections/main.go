// Command check-outward-connections fails when a connection out of the
// server could skip the one switch that keeps it to its network
// (internal/app/outward_connections.go, LEAFEN_OUTWARD_CONNECTIONS): every
// HTTP request passes it as its transport's Proxy, netproxy.ForRequest, and
// every other connection before it dials. It reads the server's Go source,
// the messenger's and the drive's in their repositories with it
// (scripts/apprepositories), and refuses:
//
//   - an http.Transport whose Proxy isn't set, or is set to something that
//     doesn't go by netproxy.ForRequest (outboundPublicProxy does, and what
//     it asks for a destination, outbound.PublicProxy);
//   - a transport's Proxy set to anything else afterwards;
//   - a net.Dialer or tls.Dialer made, or net.Dial…, tls.Dial…, smtp.Dial
//     or smtp.SendMail called, in a function that doesn't pass the boundary
//     (outwardDial, outwardDestinationRefused, outboundPublicDialContext,
//     netproxy.Guard) or set the Proxy of the transport it dials for.
//
// A site kept on purpose says why on its line or the line before, in a
// comment starting "outward:". http.Client values with no transport of
// their own, http.DefaultClient and clones of http.DefaultTransport go by
// the default transport, whose Proxy the server's start sets, so they pass.
//
//	go run ./scripts/check-outward-connections
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"leafen.org/leafen/scripts/apprepositories"
)

// sources are Leafen's own folders of the server's code; the apps' servers join them.
var sources = []string{"internal", "cmd", "organization"}

// proxies are the Proxy values that pass the boundary.
var proxies = []string{"netproxy.ForRequest", "outboundPublicProxy", "outbound.PublicProxy", "ForRequest"}

// passes are the names a function holding a dial calls to pass it.
// A function that sets a transport's Proxy to one of proxies dials for
// that transport, so it passes too.
var passes = []string{"outwardDial", "outwardDestinationRefused", "outboundPublicDialContext", "netproxy.Guard", "Guard(",
	"outboundPublicProxy", "outbound.PublicProxy", "netproxy.ForRequest"}

var dials = map[string]bool{
	"net.Dial": true, "net.DialTimeout": true, "net.DialTCP": true, "net.DialUDP": true, "net.DialIP": true,
	"tls.Dial": true, "tls.DialWithDialer": true, "smtp.Dial": true, "smtp.SendMail": true,
}

func main() {
	repositories, err := apprepositories.Read()
	if err != nil {
		fmt.Fprintln(os.Stderr, "check-outward-connections:", err)
		os.Exit(1)
	}
	for _, repository := range repositories {
		if repository.Server != "" {
			sources = append(sources, repository.Server)
		}
	}
	failures := []string{}
	for _, root := range sources {
		err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "third_party" || entry.Name() == "node_modules" || entry.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			failures = append(failures, checkFile(path)...)
			return nil
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, "check-outward-connections:", err)
			os.Exit(1)
		}
	}
	if len(failures) > 0 {
		sort.Strings(failures)
		fmt.Fprintln(os.Stderr, "A connection out of the server skips the outside connections switch (internal/app/outward_connections.go):")
		for _, failure := range failures {
			fmt.Fprintln(os.Stderr, "  "+failure)
		}
		fmt.Fprintln(os.Stderr, "Set the transport's Proxy to netproxy.ForRequest (or outboundPublicProxy), dial through outwardDial,")
		fmt.Fprintln(os.Stderr, "or say on the line why it stays inside, in a comment starting \"outward:\".")
		os.Exit(1)
	}
}

func checkFile(path string) []string {
	source, err := os.ReadFile(path)
	if err != nil {
		return []string{path + ": " + err.Error()}
	}
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, path, source, parser.ParseComments)
	if err != nil {
		return []string{path + ": " + err.Error()}
	}
	marked := map[int]bool{}
	for _, group := range file.Comments {
		for _, comment := range group.List {
			text := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(comment.Text, "//"), "/*"))
			if strings.HasPrefix(text, "outward:") {
				line := files.Position(comment.Pos()).Line
				marked[line], marked[line+1] = true, true
			}
		}
	}
	text := func(node ast.Node) string {
		return string(source[files.Position(node.Pos()).Offset:files.Position(node.End()).Offset])
	}
	kept := func(node ast.Node) bool { return marked[files.Position(node.Pos()).Line] }
	where := func(node ast.Node) string {
		position := files.Position(node.Pos())
		return fmt.Sprintf("%s:%d", filepath.ToSlash(position.Filename), position.Line)
	}
	goesByProxy := func(value ast.Expr) bool {
		written := text(value)
		for _, proxy := range proxies {
			if strings.Contains(written, proxy) {
				return true
			}
		}
		return false
	}
	failures := []string{}
	var visit func(node ast.Node, function ast.Node)
	visit = func(node ast.Node, function ast.Node) {
		ast.Inspect(node, func(child ast.Node) bool {
			if child == nil {
				return false
			}
			if declaration, ok := child.(*ast.FuncDecl); ok && declaration != function {
				if declaration.Body != nil {
					visit(declaration.Body, declaration)
				}
				return false
			}
			switch typed := child.(type) {
			case *ast.CompositeLit:
				switch selectorName(typed.Type) {
				case "http.Transport":
					var proxy ast.Expr
					for _, element := range typed.Elts {
						if pair, ok := element.(*ast.KeyValueExpr); ok {
							if key, ok := pair.Key.(*ast.Ident); ok && key.Name == "Proxy" {
								proxy = pair.Value
							}
						}
					}
					if !kept(typed) && (proxy == nil || !goesByProxy(proxy)) {
						failures = append(failures, where(typed)+": an http.Transport whose Proxy doesn't go by netproxy.ForRequest")
					}
				case "net.Dialer", "tls.Dialer":
					if !kept(typed) && !passesBoundary(function, text) {
						failures = append(failures, where(typed)+": a "+selectorName(typed.Type)+" in a function that doesn't pass the boundary")
					}
				}
			case *ast.AssignStmt:
				for index, left := range typed.Lhs {
					if selector, ok := left.(*ast.SelectorExpr); ok && selector.Sel.Name == "Proxy" && index < len(typed.Rhs) {
						if !kept(typed) && !goesByProxy(typed.Rhs[index]) {
							failures = append(failures, where(typed)+": a transport's Proxy set to something that doesn't go by netproxy.ForRequest")
						}
					}
				}
			case *ast.CallExpr:
				if name := selectorName(typed.Fun); dials[name] && !kept(typed) && !passesBoundary(function, text) {
					failures = append(failures, where(typed)+": "+name+" in a function that doesn't pass the boundary")
				}
			}
			return true
		})
	}
	visit(file, nil)
	return failures
}

// passesBoundary says whether the function holding a dial passes the
// boundary somewhere in it; a dial outside any function never does.
func passesBoundary(function ast.Node, text func(ast.Node) string) bool {
	if function == nil {
		return false
	}
	body := text(function)
	for _, pass := range passes {
		if strings.Contains(body, pass) {
			return true
		}
	}
	return false
}

func selectorName(expression ast.Expr) string {
	if star, ok := expression.(*ast.StarExpr); ok {
		expression = star.X
	}
	selector, ok := expression.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	if pkg, ok := selector.X.(*ast.Ident); ok {
		return pkg.Name + "." + selector.Sel.Name
	}
	return ""
}
