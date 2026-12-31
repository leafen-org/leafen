// Command check-service-boundaries fails when the documents (internal/app)
// and the packages beside them reach into each other. A service of its own —
// a package tree beside internal/app, or a repository of its own inside
// Leafen's folder (scripts/apprepositories) — reaches who a request is only through
// the account package (internal/account), which the server fills before the
// service's handler runs (internal/app/service_routes.go), and the documents
// only through their public API, as they reach it through its. So, reading
// the imports of every package of the module and of the apps' modules in it
// (all their files, whatever their build constraints, tests aside), it refuses:
//
//   - a package other than a program (package main), the organization
//     module or the programs' shared mounting of the services
//     (internal/servicemount) that depends on internal/app, directly or
//     through others;
//   - internal/app depending, within the module, on a package not listed in
//     shared below: a service is never one of them, and a package shared
//     with the services joins the list when it is written;
//   - the account package importing anything but the standard library and the
//     lines a person is asked in (internal/meant), so a service built on it
//     carries nothing of the documents' code or their framework;
//   - the data files package (internal/datafiles) importing anything but the
//     standard library and the SQLite driver, for the same reason;
//   - the delivery package (internal/delivery), which every service sends
//     mail and pushes by, importing from outside the standard library anything
//     but dbx — the query builder that works on any SQL connection — or from
//     the module a package not on the shared list;
//   - the stored files package (internal/storedfiles) importing anything but
//     the standard library, for the same reason;
//   - the served files package (internal/servedfiles), which decides how a
//     stored file's bytes leave Leafen's origin, importing anything but the
//     standard library, for the same reason;
//   - a package beside the documents that keeps stored files
//     (internal/storedfiles) answering with http.ServeContent itself: a
//     stored file's bytes go out through internal/servedfiles, which names
//     their type and policy, so no service's address runs one on Leafen's
//     origin;
//   - the search engine (internal/searchengine) importing anything but the
//     standard library, golang.org/x/text and the Korean and English
//     analysers it reads words with, for the same reason;
//   - the file text package (internal/filetext), which reads the words of
//     office and PDF files for the documents' search and every service's,
//     importing anything but the standard library, the PDF reader,
//     golang.org/x/text's character sets and internal/apart, which works on
//     a file in a process of its own, for the same reason; internal/apart
//     importing anything but the standard library and internal/childstart,
//     and that anything but the standard library;
//   - the agent tools package (internal/agenttools), the tools a service
//     offers a person's agent, importing anything but the standard library,
//     for the same reason;
//   - the handover package (internal/handover), an app's files handed to the
//     service that takes the app's place, importing anything but the
//     standard library, for the same reason;
//   - the app engine (internal/appengine), which runs apps' server code shut
//     in for the platform's apps and the page plugins alike, importing
//     anything but the standard library, Extism and its runtime, the system
//     calls it narrows its child with on Windows and the package it starts
//     its child with (internal/childstart), for the same reason;
//   - the hosted JavaScript package (internal/hostedjs), which runs code a
//     service is handed, shut in, importing anything but the standard
//     library and the app engine it runs it in, for the same reason;
//   - the app frame package (internal/appframe), what Leafen puts in the
//     pages of the platform's apps and the page plugins alike, importing
//     anything but the standard library, for the same reason;
//   - the media door package (internal/mediadoor), by which a call's sound
//     and pictures come in where the server's pages do, importing anything
//     but the standard library, for the same reason;
//   - the send room package (internal/sendroom), by which what the server's
//     connections have waiting for their readers has an end, importing
//     anything but the standard library and the system calls it asks what
//     waits with, for the same reason;
//   - the service links package (internal/servicelinks), by which a link to
//     one service's thing put into another is read and shared, importing
//     anything but the standard library and the account package, for the
//     same reason;
//   - the sign-in return package (internal/signinreturn), which keeps a
//     sign-in at another service with the browser it was started in,
//     importing anything but the standard library, for the same reason;
//   - the pressed tabs package (internal/pressedtabs), by which a tab opened
//     as its person presses waits for where it goes, importing anything but
//     the standard library, for the same reason;
//   - the bring in package (internal/bringin), what every service fills to
//     have its things go from one Leafen to another by a link, importing
//     anything but the standard library, the account package and the lines a
//     person is asked in, for the same reason.
//
// One rule of the account package it can't read from imports: the account
// an address names (account.Checks.AccountByEmail) is for a service's
// decisions inside it, and no route of a service answers whether an address
// has an account on the server or names the account found — what a service
// shows of a decision made with it is its own (see that field's comment).
//
// It reads only the source, building nothing:
//
//	go run ./scripts/check-service-boundaries
package main

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"leafen.org/leafen/scripts/apprepositories"
)

// modulePath is the module the packages' imports name each other by; an app's
// module is named by its folder under it.
const modulePath = "leafen.org/leafen"

const (
	documents        = modulePath + "/internal/app"
	accountPackage   = modulePath + "/internal/account"
	dataFilesPackage = modulePath + "/internal/datafiles"
	deliveryPackage  = modulePath + "/internal/delivery"
	// storedFilesPackage is the large-file folder as every service reaches it.
	storedFilesPackage = modulePath + "/internal/storedfiles"
	// servedFilesPackage decides how a stored file's bytes go out.
	servedFilesPackage = modulePath + "/internal/servedfiles"
	searchEngine       = modulePath + "/internal/searchengine"
	// fileText reads the words of office and PDF files.
	fileText = modulePath + "/internal/filetext"
	// childStart starts the programs Leafen runs beside itself, the file
	// text package's reader among them.
	childStart = modulePath + "/internal/childstart"
	// apartPackage works on a file someone sent in a process of its own.
	apartPackage = modulePath + "/internal/apart"
	// bringInPackage is what every service fills to have its things go from one Leafen to another by a link.
	bringInPackage = modulePath + "/internal/bringin"
	// agentTools are the tools a service offers a person's agent.
	agentTools = modulePath + "/internal/agenttools"
	// handoverPackage is an app's files handed to the service taking its place.
	handoverPackage = modulePath + "/internal/handover"
	// appEngine runs apps' server code shut in.
	appEngine = modulePath + "/internal/appengine"
	// hostedJS runs JavaScript a service is handed, in the app engine.
	hostedJS = modulePath + "/internal/hostedjs"
	// appFrame is what Leafen puts in an installed app's pages.
	appFrame = modulePath + "/internal/appframe"
	// appListing is what a catalog entry carries for Leafen's list of apps
	// beyond the package, which both kinds' publish commands write.
	appListing = modulePath + "/internal/applisting"
	// mediaDoor is the way in of a call's sound and pictures beside the pages.
	mediaDoor = modulePath + "/internal/mediadoor"
	// sendRoom bounds what the server's connections have waiting for their readers.
	sendRoom = modulePath + "/internal/sendroom"
	// serviceLinks reads and shares a link to one service's thing in another.
	serviceLinks = modulePath + "/internal/servicelinks"
	// signInReturn keeps a sign-in at another service with its browser.
	signInReturn = modulePath + "/internal/signinreturn"
	// pressedTabs sends a tab opened by a press on to where it goes.
	pressedTabs = modulePath + "/internal/pressedtabs"
	// sqliteDriver is the one outside package the data files package uses.
	sqliteDriver = "modernc.org/sqlite"
)

// deliveryOutside are the imports outside the standard library the delivery
// package may have.
var deliveryOutside = map[string]bool{"ganigeorgiev.com/pocketbase/dbx": true}

// searchEngineOutside are the outside modules the search engine reads words
// with: Unicode's normal forms, the Korean dictionary and its reader, and
// English's stems.
var searchEngineOutside = []string{
	"golang.org/x/text/",
	"github.com/ikawaha/kagome-dict-ko",
	"github.com/ikawaha/kagome/v2/",
	"github.com/kljensen/snowball/",
}

// fileTextOutside are the outside modules the file text package reads
// files with — the PDF reader, and the character sets of older Korean,
// Japanese and Chinese files — and the module's package it reads them in a
// process of its own with.
var fileTextOutside = []string{
	"github.com/ledongthuc/pdf",
	"golang.org/x/text/",
	apartPackage,
}

// appEngineOutside are the outside modules the app engine runs a module
// with — Extism and its WebAssembly runtime — the system calls it narrows
// its child with on Windows, and the module's package it starts its child
// with.
var appEngineOutside = []string{
	"github.com/extism/go-sdk",
	"github.com/tetratelabs/wazero/",
	"golang.org/x/sys/windows",
	childStart,
}

// mayUseDocuments are the packages, besides programs, that may depend on
// internal/app: the organization module, which attaches to it, and the
// programs' shared part that mounts the services in it
// (internal/servicemount), which no service depends on.
var mayUseDocuments = map[string]bool{modulePath + "/organization": true, modulePath + "/internal/servicemount": true}

// shared are the module's packages internal/app may depend on: the account
// package, the data files package (the server's SQLite files as one set for
// backups, restores, the replica and upgrades), the delivery package (mail
// and push for every service), the stored files package (the large-file
// folder the services keep their files' bytes in), the served files package
// (how a stored file's bytes leave Leafen's origin), the search engine (how
// text is read for search and asked of an index), the file text package (the
// words of office and PDF files, read in a process of its own by
// internal/apart, which the drive copies and reads files by too), the
// installed apps package (an installed app's files as a service reads them),
// the agent tools package (the tools
// a service offers a person's agent), the handover package (an app's files
// handed to the service taking its place), the app engine (apps' server code
// run shut in, the page plugins' and the platform's) and where it keeps their
// machine code (internal/appengine/machinecode, apart from it for the edition
// without apps), the app frame package
// (what Leafen puts in the pages of both), the app listing package (what a
// catalog entry carries for Leafen's list of apps, which both kinds' publish
// commands write), the app words package (what an app's screen words lack,
// which both kinds' build commands say), the media door package (a call's
// way in at the server's own address), the service links package (links
// between services, the pages' among them), the screens' server (how a service's
// web app is answered, internal/webscreens), what a device code looks like
// (internal/devicecode, which the apps read codes by too), how an app
// reaches outside through Leafen (internal/outbound, the page plugins' and
// the platform's one boundary), apps' realtime rooms and who their guests are
// (internal/approoms, both kinds' too), apps' volatile store (internal/appkv,
// both kinds' as well), how a live room is closed while a change goes into it
// (internal/roomclosing, the pages', the page plugins' and the messenger's
// canvases'), the turns apps' own calls take (internal/appturns, both kinds'),
// which new versions of apps come by themselves (internal/appupdate, the one
// rule of both kinds), when a server goes by a clock that was put back
// (internal/clockback, the one rule of all that comes again at set times),
// the room kept on the data folder's disk for what deletes in any service
// (internal/keptroom), a package's file kept zstd-compressed
// (internal/keptzstd, the drive's engines' and the apps' frames'), whether a
// request refused for now had anything done of it (internal/nothingdone, the
// one rule of what may be asked again), the report of a problem in Leafen an agent drafts
// (internal/bugreport), a sign-in at another service kept with its browser
// (internal/signinreturn), how several values typed as one text are told
// apart (internal/typedvalues), how a count says its noun
// (internal/countwords), how each language writes a date
// (internal/datewords), the screens' live connections by plain requests
// (internal/liveline, whose address the policy of an app's page names too),
// the card of a link to one of the server's pages (internal/linkcard, the
// server's own and an installed app's), what goes from one Leafen to another
// by a link (internal/bringin, the one promise every service fills), where words
// say to go (internal/directions) and what
// of its maker a file still holds as it goes out (internal/filetraces),
// the server's programs' helpers and the Office Editor's files.
var shared = map[string]bool{
	accountPackage:                          true,
	dataFilesPackage:                        true,
	deliveryPackage:                         true,
	storedFilesPackage:                      true,
	servedFilesPackage:                      true,
	searchEngine:                            true,
	fileText:                                true,
	apartPackage:                            true,
	childStart:                              true,
	agentTools:                              true,
	handoverPackage:                         true,
	appEngine:                               true,
	appFrame:                                true,
	appListing:                              true,
	mediaDoor:                               true,
	sendRoom:                                true,
	serviceLinks:                            true,
	signInReturn:                            true,
	pressedTabs:                             true,
	modulePath + "/internal/webscreens":     true,
	modulePath + "/internal/appbuild":       true,
	appEngine + "/machinecode":              true,
	modulePath + "/internal/appkv":          true,
	modulePath + "/internal/approoms":       true,
	modulePath + "/internal/appturns":       true,
	modulePath + "/internal/appupdate":      true,
	modulePath + "/internal/appwords":       true,
	bringInPackage:                          true,
	modulePath + "/internal/directions":     true,
	modulePath + "/internal/bugreport":      true,
	modulePath + "/internal/clockback":      true,
	modulePath + "/internal/filetraces":     true,
	modulePath + "/internal/commandline":    true,
	modulePath + "/internal/containerstart": true,
	modulePath + "/internal/countwords":     true,
	modulePath + "/internal/csvcell":        true,
	modulePath + "/internal/datewords":      true,
	modulePath + "/internal/devicecode":     true,
	modulePath + "/internal/keptroom":       true,
	modulePath + "/internal/keptzstd":       true,
	modulePath + "/internal/linkcard":       true,
	modulePath + "/internal/liveline":       true,
	modulePath + "/internal/netproxy":       true,
	modulePath + "/internal/nothingdone":    true,
	modulePath + "/internal/outbound":       true,
	modulePath + "/internal/portmap":        true,
	modulePath + "/internal/roomclosing":    true,
	// Whether the server was started to try apps on, which what sends, keeps time and answers pages asks alike.
	modulePath + "/internal/tryapps":     true,
	modulePath + "/internal/typedvalues": true,
	modulePath + "/internal/zipentry":    true,
	modulePath + "/sdk/app":              true,
	modulePath + "/web":                  true,

	// The file preview's page and light view, which the office's engine
	// package carries too.
	modulePath + "/internal/app/documentpreview": true,
}

// source is one package of the module: whether it is a program, and the
// module's packages it imports.
type source struct {
	program bool
	imports map[string]bool
	// outside are the imports outside the standard library.
	outside map[string]bool
	// files are its files.
	files []string
}

func main() {
	packages, err := load(".")
	if err != nil {
		fmt.Fprintln(os.Stderr, "check-service-boundaries:", err)
		os.Exit(1)
	}
	problems := []string{}
	names := make([]string, 0, len(packages))
	for name := range packages {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if name == documents || packages[name].program || mayUseDocuments[name] {
			continue
		}
		if way := pathTo(packages, name, documents); way != nil {
			problems = append(problems, fmt.Sprintf("%s depends on internal/app (%s): a package beside the documents "+
				"reaches who a request is through internal/account and the documents through their API", short(name), joined(way)))
		}
	}
	for _, name := range reached(packages, documents) {
		if !shared[name] {
			problems = append(problems, fmt.Sprintf("internal/app depends on %s (%s): it reaches a service through the "+
				"service's API; a package it shares with the services goes on the shared list in scripts/check-service-boundaries",
				short(name), joined(pathTo(packages, documents, name))))
		}
	}
	if account, ok := packages[accountPackage]; ok {
		for _, imported := range sorted(account.outside) {
			if imported != meantLines {
				problems = append(problems, fmt.Sprintf("internal/account imports %s: it keeps to the standard library and the lines a person is asked in", imported))
			}
		}
	}
	if dataFiles, ok := packages[dataFilesPackage]; ok {
		for _, imported := range sorted(dataFiles.imports) {
			problems = append(problems, fmt.Sprintf("internal/datafiles imports %s: it keeps to the standard library and the SQLite driver", short(imported)))
		}
		for _, imported := range sorted(dataFiles.outside) {
			if imported != sqliteDriver {
				problems = append(problems, fmt.Sprintf("internal/datafiles imports %s: it keeps to the standard library and the SQLite driver", imported))
			}
		}
	}
	if delivery, ok := packages[deliveryPackage]; ok {
		for _, imported := range sorted(delivery.outside) {
			if !deliveryOutside[imported] && !strings.HasPrefix(imported, modulePath+"/") {
				problems = append(problems, fmt.Sprintf("internal/delivery imports %s: outside the standard library it "+
					"keeps to dbx, so a service sending by it carries nothing of the documents' framework", imported))
			}
		}
		for _, imported := range sorted(delivery.imports) {
			if !shared[imported] {
				problems = append(problems, fmt.Sprintf("internal/delivery imports %s: of the module it reaches only "+
					"the packages on the shared list", short(imported)))
			}
		}
	}
	if storedFiles, ok := packages[storedFilesPackage]; ok {
		// The module's own packages are outside the standard library too.
		for _, imported := range sorted(storedFiles.outside) {
			problems = append(problems, fmt.Sprintf("internal/storedfiles imports %s: it keeps to the standard library", short(imported)))
		}
	}
	if servedFiles, ok := packages[servedFilesPackage]; ok {
		// The module's own packages are outside the standard library too.
		for _, imported := range sorted(servedFiles.outside) {
			problems = append(problems, fmt.Sprintf("internal/servedfiles imports %s: it keeps to the standard library", short(imported)))
		}
	}
	answered, err := answeredByItself(packages, names)
	if err != nil {
		fmt.Fprintln(os.Stderr, "check-service-boundaries:", err)
		os.Exit(1)
	}
	problems = append(append(problems, answered...), fileNamesProblems(packages)...)
	problems = append(append(problems, composedTextProblems(packages)...), meantLinesProblems(packages)...)
	if engine, ok := packages[searchEngine]; ok {
		// The module's own packages are outside the standard library too.
		for _, imported := range sorted(engine.outside) {
			if !searchEngineReads(imported) {
				problems = append(problems, fmt.Sprintf("internal/searchengine imports %s: it keeps to the standard library "+
					"and the analysers it reads words with", short(imported)))
			}
		}
	}
	// The module's own packages are outside the standard library too; the
	// package that works apart starts its process with internal/childstart,
	// and the page a login comes back to says names as questions do, in
	// the screens' own words.
	for _, name := range []string{apartPackage, childStart, agentTools, handoverPackage, appFrame, signInReturn, pressedTabs, mediaDoor} {
		if kept, ok := packages[name]; ok {
			for _, imported := range sorted(kept.outside) {
				if (name != apartPackage || imported != childStart) && (name != signInReturn || imported != meantLines && imported != sharedWebWords) {
					problems = append(problems, fmt.Sprintf("%s imports %s: it keeps to the standard library", short(name), short(imported)))
				}
			}
		}
	}
	if room, ok := packages[sendRoom]; ok {
		// The module's own packages are outside the standard library too.
		for _, imported := range sorted(room.outside) {
			if !outsideAllowed([]string{"golang.org/x/sys/"}, imported) {
				problems = append(problems, fmt.Sprintf("internal/sendroom imports %s: it keeps to the standard library "+
					"and the system calls", short(imported)))
			}
		}
	}
	if engine, ok := packages[appEngine]; ok {
		// The module's own packages are outside the standard library too.
		for _, imported := range sorted(engine.outside) {
			if !outsideAllowed(appEngineOutside, imported) {
				problems = append(problems, fmt.Sprintf("internal/appengine imports %s: it keeps to the standard library, "+
					"Extism and its runtime, Windows' system calls and the package it starts its child with", short(imported)))
			}
		}
	}
	if bringIn, ok := packages[bringInPackage]; ok {
		// The module's own packages are outside the standard library too.
		for _, imported := range sorted(bringIn.outside) {
			if imported != accountPackage && imported != meantLines {
				problems = append(problems, fmt.Sprintf("internal/bringin imports %s: it keeps to the standard library, "+
					"the account package and the lines a person is asked in", short(imported)))
			}
		}
	}
	if hosted, ok := packages[hostedJS]; ok {
		// The module's own packages are outside the standard library too.
		for _, imported := range sorted(hosted.outside) {
			if imported != appEngine {
				problems = append(problems, fmt.Sprintf("internal/hostedjs imports %s: it keeps to the standard "+
					"library and the app engine", short(imported)))
			}
		}
	}
	if links, ok := packages[serviceLinks]; ok {
		// The module's own packages are outside the standard library too.
		for _, imported := range sorted(links.outside) {
			if imported != accountPackage {
				problems = append(problems, fmt.Sprintf("internal/servicelinks imports %s: it keeps to the standard "+
					"library and the account package", short(imported)))
			}
		}
	}
	if files, ok := packages[fileText]; ok {
		// The module's own packages are outside the standard library too.
		for _, imported := range sorted(files.outside) {
			if !outsideAllowed(fileTextOutside, imported) {
				problems = append(problems, fmt.Sprintf("internal/filetext imports %s: it keeps to the standard library, "+
					"the PDF reader and the character sets it reads files with", short(imported)))
			}
		}
	}
	if len(problems) > 0 {
		fmt.Fprintln(os.Stderr, strings.Join(problems, "\n"))
		os.Exit(1)
	}
}

// searchEngineReads is whether an outside package is one the search engine
// reads words with.
func searchEngineReads(imported string) bool {
	return outsideAllowed(searchEngineOutside, imported)
}

// outsideAllowed is whether an outside package is one of allowed: a module
// named whole, or one under a path ending in a slash.
func outsideAllowed(allowed []string, imported string) bool {
	for _, each := range allowed {
		if imported == strings.TrimSuffix(each, "/") || strings.HasSuffix(each, "/") && strings.HasPrefix(imported, each) {
			return true
		}
	}
	return false
}

// load reads the imports of every package of the module under root and of the
// messenger's, the drive's and the office's in it, leaving out the other
// modules nested in it and what Go leaves out of a package.
func load(root string) (map[string]*source, error) {
	repositories, err := apprepositories.Read()
	if err != nil {
		return nil, err
	}
	apps := map[string]bool{}
	for _, repository := range repositories {
		apps[repository.Folder] = true
	}
	packages := map[string]*source{}
	fileSet := token.NewFileSet()
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() {
			if path != root && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") ||
				name == "testdata" || name == "node_modules" || name == "vendor") {
				return filepath.SkipDir
			}
			if path != root && !apps[filepath.ToSlash(path)] {
				if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") ||
			strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			return nil
		}
		file, err := parser.ParseFile(fileSet, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		importPath := modulePath
		if dir := filepath.ToSlash(filepath.Dir(path)); dir != "." {
			importPath += "/" + strings.TrimPrefix(dir, "./")
		}
		current := packages[importPath]
		if current == nil {
			current = &source{imports: map[string]bool{}, outside: map[string]bool{}}
			packages[importPath] = current
		}
		current.program = current.program || file.Name.Name == "main"
		current.files = append(current.files, path)
		for _, spec := range file.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if imported == modulePath || strings.HasPrefix(imported, modulePath+"/") {
				current.imports[imported] = true
			}
			if first, _, _ := strings.Cut(imported, "/"); strings.Contains(first, ".") {
				current.outside[imported] = true
			}
		}
		return nil
	})
	return packages, err
}

// reached are the module's packages from depends on, directly or through
// others, sorted.
func reached(packages map[string]*source, from string) []string {
	seen := map[string]bool{}
	var walk func(string)
	walk = func(name string) {
		current, ok := packages[name]
		if !ok {
			return
		}
		for imported := range current.imports {
			if !seen[imported] {
				seen[imported] = true
				walk(imported)
			}
		}
	}
	walk(from)
	delete(seen, from)
	return sorted(seen)
}

// pathTo is a chain of imports from one package to another, nil for none.
func pathTo(packages map[string]*source, from, to string) []string {
	previous := map[string]string{from: ""}
	queue := []string{from}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		if name == to {
			way := []string{}
			for step := to; step != ""; step = previous[step] {
				way = append([]string{step}, way...)
			}
			return way
		}
		if current, ok := packages[name]; ok {
			for _, imported := range sorted(current.imports) {
				if _, seen := previous[imported]; !seen {
					previous[imported] = name
					queue = append(queue, imported)
				}
			}
		}
	}
	return nil
}

func sorted(set map[string]bool) []string {
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func short(name string) string {
	return strings.TrimPrefix(name, modulePath+"/")
}

func joined(way []string) string {
	steps := make([]string, len(way))
	for index, step := range way {
		steps[index] = short(step)
	}
	return strings.Join(steps, " → ")
}
