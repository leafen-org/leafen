// Command check-app-guide fails when the app platform's guide
// (docs/platform-apps.md) and what it tells of have come apart: a field a
// manifest takes that no one who writes an app can find, one it names that
// isn't taken, a function of the SDK it never says. What an app may write is
// read off the types it is read into, so whoever adds a field there is told
// here to say it. It holds that:
//
//   - the manifest's table has a row for each field of Manifest and for no
//     other, and each row names the parts of its field, in backticks or quotes;
//     what is within those is named somewhere in the guide;
//   - each host function (hostTakes, internal/platform/unknown_fields.go) is in
//     the guide, and each field of its call in the sections headed by its
//     name, or anywhere where it has none; and the guide names no other;
//   - each function of the SDK, the screen's (sdk/platform/ui/leafen.js) and
//     the worker's (sdk/platform/worker/*.go.txt), is in the guide;
//   - each name a screen is refused by (platform-web's words of them) is in the
//     guide;
//   - each address of the pages' API the guide gives (POST /api/leafen/v1/…) is
//     one the server has: its path is written in internal/app;
//   - the kinds of file that aren't kept from an app's screen are the same on
//     the server and in the page around it (file_save_names.go, savedNames.ts).
//
// A name the guide leaves out on purpose is in leftOut, with why.
//
//	go run ./scripts/check-app-guide
package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	guidePath    = "docs/platform-apps.md"
	screenPath   = "sdk/platform/ui/leafen.js"
	workerPaths  = "sdk/platform/worker/*.go.txt"
	keptPath     = "internal/platform/file_save_names.go"
	keptPagePath = "platform-web/src/savedNames.ts"
	refusalsPath = "platform-web/src/locales/en/platform.json"
)

// leftOut are names the guide doesn't say, and why.
var leftOut = map[string]string{
	"leafen_operations":            "a tool of the server's for agents, not a worker's",
	"the worker's hostFree":        "ask gives back what it read, and store and load say when it is called",
	"the screen's connection":      "leafen-doc.js's own, which joinDoc is made with (leafen-room.js)",
	"a screen's only_here":         "what stands beside a link the page shows, no refusal",
	"a screen's only_here_ask":     "as only_here, to someone who may ask the administrator",
	"a screen's guest_link_gone":   "said by the page to whoever opened the link: no screen is open",
	"a screen's guest_link_closed": "as guest_link_gone",
	"a screen's guest_no_files":    "the words for upload where a guest hears guests",
	"a screen's save_kind_drive":   "the words for save_kind of a file the drive has",
	"a screen's save_name_none":    "the words for save_name of a file whose own name has no extension",
	"a screen's room_doc_full":     "the words onSaved has beside takes: false",
	"a screen's room_doc_unsaved":  "the words onSaved has beside saved: false",
	"a screen's room_renewed":      "leafen-doc.js goes by it: it opens the screen anew",
}

// plumbing are the worker's functions between the SDK's others and the
// platform: an app calls what is made of them.
var plumbing = regexp.MustCompile(`^(input|output|error|store|load|length|alloc|leafen)[A-Z0-9]|^(alloc|length|store|load|ask|answerOf|refusalIn|sqlExec|sqlQuery|relayCarrying|roomSays|driveEscaped)$`)

var failures []string

func fails(format string, args ...any) { failures = append(failures, fmt.Sprintf(format, args...)) }

func main() {
	guide := read(guidePath)
	source := &source{packages: map[string]map[string]*ast.File{}, set: token.NewFileSet()}
	manifest(guide, source)
	functions(guide, source)
	sdk(guide)
	refusals(guide)
	addresses(guide)
	kept()
	if len(failures) > 0 {
		slices.Sort(failures)
		fmt.Fprintf(os.Stderr, "check-app-guide: the guide and the app platform say different things (%s):\n  %s\n", guidePath, strings.Join(slices.Compact(failures), "\n  "))
		os.Exit(1)
	}
}

func read(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "check-app-guide:", err)
		os.Exit(1)
	}
	return string(data)
}

// says is whether a text names something as code does: in backticks, by itself
// or as the start or a part of what stands there, or in quotes.
func says(text, name string) bool {
	return regexp.MustCompile("[\"`.{ ]"+regexp.QuoteMeta(name)+"[\"`.(: ,\\[]").MatchString(text) &&
		regexp.MustCompile("(\""+regexp.QuoteMeta(name)+"\"|`[^`\n]*\\b"+regexp.QuoteMeta(name)+"\\b[^`\n]*`|\\b"+regexp.QuoteMeta(name)+"\\()").MatchString(text)
}

var manifestRow = regexp.MustCompile("^\\| `([a-zA-Z.]+)` \\| (.*) \\|$")

func manifest(guide string, source *source) {
	_, table, found := strings.Cut(guide, "| Field | What it is |\n|---|---|\n")
	if !found {
		fails("the manifest's table (| Field | What it is |) isn't there")
		return
	}
	table, _, _ = strings.Cut(table, "\n\n")
	rows := map[string]string{}
	for line := range strings.Lines(table) {
		if row := manifestRow.FindStringSubmatch(strings.TrimRight(line, "\n")); row != nil {
			name, part, _ := strings.Cut(row[1], ".")
			rows[name] += " `" + part + "` " + row[2]
		} else {
			fails("a row of the manifest's table doesn't read: %.60s", line)
		}
	}
	fields := source.fields("platform", ast.NewIdent("Manifest"))
	for _, field := range fields {
		row, told := rows[field.name]
		if !told {
			fails("the manifest's table has no %s", field.name)
			continue
		}
		delete(rows, field.name)
		for _, part := range source.fields(field.in, field.kind) {
			if !says(row, part.name) {
				fails("the manifest's table says nothing of %s in the row of %s", part.name, field.name)
			}
			for _, deeper := range source.within(part, 0) {
				if !says(guide, deeper.name) {
					fails("the guide never names %s, within %s.%s", deeper.name, field.name, part.name)
				}
			}
		}
	}
	for name := range rows {
		fails("the manifest's table has %s, which no manifest takes", name)
	}
}

var (
	hostName = regexp.MustCompile(`\bleafen_[a-z_]+`)
	heading  = regexp.MustCompile("(?m)^#{2,4} .*$")
)

func functions(guide string, source *source) {
	known := map[string]bool{}
	for _, function := range source.table("platform", "hostTakes") {
		known[function.name] = true
		if !strings.Contains(guide, function.name) {
			fails("the guide never names %s", function.name)
			continue
		}
		section, where := guide, "the guide"
		if own := sectionsOf(guide, function.name); own != "" {
			section, where = own, "the section on "+function.name
		}
		for _, field := range source.fields(function.in, function.kind) {
			if !says(section, field.name) {
				fails("%s says nothing of %s, which %s takes", where, field.name, function.name)
			}
			for _, deeper := range source.within(field, 0) {
				if !says(guide, deeper.name) {
					fails("the guide never names %s, within the %s of %s", deeper.name, field.name, function.name)
				}
			}
		}
	}
	for _, name := range hostName.FindAllString(guide, -1) {
		// leafen_socket stands for the four of them.
		if several := name + "_"; !known[name] && leftOut[name] == "" && !slices.ContainsFunc(slices.Collect(maps.Keys(known)), func(each string) bool { return strings.HasPrefix(each, several) }) {
			fails("the guide names %s, which is no host function", name)
		}
	}
}

// sectionsOf is what stands under the headings that name a function, or the
// several it is one of, each as far as the next of its level or above, "" where none does.
func sectionsOf(guide, name string) string {
	all, found := heading.FindAllStringIndex(guide, -1), ""
	for index, at := range all {
		line := guide[at[0]:at[1]]
		if headed := hostName.FindString(line); headed != name && (headed == "" || !strings.HasPrefix(name, headed+"_")) {
			continue
		}
		level, end := len(line)-len(strings.TrimLeft(line, "#")), len(guide)
		for _, next := range all[index+1:] {
			if other := guide[next[0]:next[1]]; len(other)-len(strings.TrimLeft(other, "#")) <= level {
				end = next[0]
				break
			}
		}
		found += guide[at[0]:end]
	}
	return found
}

var (
	screenName = regexp.MustCompile(`(?m)^export (?:async )?(?:function|const) ([a-zA-Z]+)`)
	workerName = regexp.MustCompile(`(?m)^func ([a-zA-Z0-9]+)\(`)
)

func sdk(guide string) {
	named := func(whose, path string, names, plumbing *regexp.Regexp) {
		for _, found := range names.FindAllStringSubmatch(read(path), -1) {
			name := found[1]
			if plumbing != nil && plumbing.MatchString(name) || leftOut[whose+" "+name] != "" || says(guide, name) || strings.Contains(guide, name+"(") {
				continue
			}
			fails("the guide never names %s %s (%s)", whose, name, path)
		}
	}
	named("the screen's", screenPath, screenName, nil)
	paths, err := filepath.Glob(workerPaths)
	if err != nil || len(paths) == 0 {
		fails("%s has no files to read", workerPaths)
	}
	for _, path := range paths {
		named("the worker's", path, workerName, plumbing)
	}
}

// refusals holds the guide to the names the page around a screen has words for.
func refusals(guide string) {
	words := struct {
		Refusals map[string]string `json:"refusals"`
	}{}
	if err := json.Unmarshal([]byte(read(refusalsPath)), &words); err != nil || len(words.Refusals) == 0 {
		fails("%s has no refusals to read", refusalsPath)
	}
	for name := range words.Refusals {
		if leftOut["a screen's "+name] == "" && !strings.Contains(guide, "`"+name+"`") {
			fails("the guide never names %s, which a screen may be refused by (%s)", name, refusalsPath)
		}
	}
}

var address = regexp.MustCompile(`(?:GET|POST|PUT|PATCH|DELETE)\s+/api/leafen/v1(/[a-zA-Z0-9_/{}.-]+)`)

var braced = regexp.MustCompile(`\\\{[a-zA-Z]+\\\}`)

func addresses(guide string) {
	asked := map[string]bool{}
	for _, found := range address.FindAllStringSubmatch(guide, -1) {
		asked[strings.TrimRight(found[1], ".")] = true
	}
	paths, _ := filepath.Glob("internal/app/*.go")
	for _, path := range paths {
		if len(asked) == 0 {
			return
		}
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		text := read(path)
		for each := range asked {
			// A part in braces is named otherwise here and there.
			if regexp.MustCompile(`"` + braced.ReplaceAllString(regexp.QuoteMeta(each), `\{[a-zA-Z]+\}`) + `"`).MatchString(text) {
				delete(asked, each)
			}
		}
	}
	for each := range asked {
		fails("the guide gives %s, which the server has no such address for", each)
	}
}

// kept holds the two lists of files that run as they are opened to one.
func kept() {
	server := listed(keptPath, regexp.MustCompile("(?s)runningKinds = strings\\.Fields\\(`(.*?)`\\)"))
	page := listed(keptPagePath, regexp.MustCompile("(?s)const running = new Set\\(`(.*?)`"))
	for _, each := range server {
		if !slices.Contains(page, each) {
			fails("%s has %q among the files that run, and %s hasn't", keptPath, each, keptPagePath)
		}
	}
	for _, each := range page {
		if !slices.Contains(server, each) {
			fails("%s has %q among the files that run, and %s hasn't", keptPagePath, each, keptPath)
		}
	}
}

func listed(path string, list *regexp.Regexp) []string {
	found := list.FindStringSubmatch(read(path))
	if found == nil {
		fails("%s has no list of the files that run", path)
		return nil
	}
	return strings.Fields(found[1])
}

// source reads Go's types as they are written, a package of internal/ by its folder.
type source struct {
	packages map[string]map[string]*ast.File
	set      *token.FileSet
}

// field is one a JSON object takes: its name, and its type as the package it is in writes it.
type field struct {
	name, in string
	kind     ast.Expr
}

func (from *source) files(folder string) map[string]*ast.File {
	if held, read := from.packages[folder]; read {
		return held
	}
	files := map[string]*ast.File{}
	paths, _ := filepath.Glob(filepath.Join("internal", folder, "*.go"))
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(from.set, path, nil, parser.SkipObjectResolution)
		if err != nil {
			fmt.Fprintln(os.Stderr, "check-app-guide:", err)
			os.Exit(1)
		}
		files[path] = file
	}
	from.packages[folder] = files
	return files
}

// find is a type or a variable of a package by its name.
func (from *source) find(folder, name string) ast.Expr {
	for _, file := range from.files(folder) {
		for _, declared := range file.Decls {
			general, is := declared.(*ast.GenDecl)
			if !is {
				continue
			}
			for _, spec := range general.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					if spec.Name.Name == name {
						return spec.Type
					}
				case *ast.ValueSpec:
					for index, each := range spec.Names {
						if each.Name == name && index < len(spec.Values) {
							return spec.Values[index]
						}
					}
				}
			}
		}
	}
	return nil
}

// fields are those a type's JSON object has, of what is in a list or a map
// too, and none for one that isn't an object.
func (from *source) fields(folder string, kind ast.Expr) []field {
	switch kind := kind.(type) {
	case *ast.StarExpr:
		return from.fields(folder, kind.X)
	case *ast.ArrayType:
		return from.fields(folder, kind.Elt)
	case *ast.MapType:
		return from.fields(folder, kind.Value)
	case *ast.Ident:
		if named := from.find(folder, kind.Name); named != nil {
			return from.fields(folder, named)
		}
	case *ast.SelectorExpr:
		other := kind.X.(*ast.Ident).Name
		if named := from.find(other, kind.Sel.Name); named != nil {
			return from.fields(other, named)
		}
	case *ast.StructType:
		all := []field{}
		for _, each := range kind.Fields.List {
			name := ""
			if each.Tag != nil {
				tag, _ := strconv.Unquote(each.Tag.Value)
				if found := regexp.MustCompile(`json:"([^",]*)`).FindStringSubmatch(tag); found != nil {
					name = found[1]
				}
			}
			switch {
			case name == "-":
			case name != "":
				all = append(all, field{name: name, in: folder, kind: each.Type})
			case len(each.Names) == 0:
				all = append(all, from.fields(folder, each.Type)...)
			}
		}
		return all
	}
	return nil
}

// within are the fields inside one, however deep.
func (from *source) within(one field, deep int) []field {
	all := []field{}
	if deep > 6 {
		return all
	}
	for _, each := range from.fields(one.in, one.kind) {
		all = append(append(all, each), from.within(each, deep+1)...)
	}
	return all
}

// table is a map of names to reflect.TypeFor[…]() as fields of those types.
func (from *source) table(folder, name string) []field {
	table, is := from.find(folder, name).(*ast.CompositeLit)
	if !is {
		fails("internal/%s has no %s", folder, name)
		return nil
	}
	all := []field{}
	for _, each := range table.Elts {
		pair := each.(*ast.KeyValueExpr)
		key, _ := strconv.Unquote(pair.Key.(*ast.BasicLit).Value)
		in, value := folder, pair.Value
		if other, is := value.(*ast.SelectorExpr); is {
			in = other.X.(*ast.Ident).Name
			value = from.find(in, other.Sel.Name)
		}
		if call, is := value.(*ast.CallExpr); is {
			if typed, is := call.Fun.(*ast.IndexExpr); is {
				all = append(all, field{name: key, in: in, kind: typed.Index})
				continue
			}
		}
		fails("%s's %s isn't a reflect.TypeFor", name, key)
	}
	slices.SortFunc(all, func(one, other field) int { return cmp.Compare(one.name, other.name) })
	return all
}
