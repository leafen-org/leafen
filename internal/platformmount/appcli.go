//go:build !leafen_noapps

package platformmount

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/appbuild"
	"leafen.org/leafen/internal/appframe"
	"leafen.org/leafen/internal/appwords"
	"leafen.org/leafen/internal/platform"
	platformsdk "leafen.org/leafen/sdk/platform"
)

// New apps are built for the app platform: `leafen app init <folder>` writes
// one — its manifest, a screen on the SDK's module with its words in English
// and Korean, a Go worker with the SDK's helper and its first SQL step — and
// `leafen app build` packs a folder holding leafen-service-app.json into the
// zip the platform installs, building its worker, and says which of Leafen's
// languages its words lack (internal/appwords). A page plugin is the other kind,
// and the page plugins' own commands go on: `leafen app init --page-plugin`,
// and `leafen app build` of a folder with leafen-app.json.

// runAppCommand answers the app platform's `leafen app init`, `build`, `dev`,
// `try`, `sign` and `publish`; false leaves the arguments to the page plugins'
// commands, whose kind the folder or the package is — and whose help is of both
// kinds. What they print to run next names the program as program does.
func runAppCommand(program Program, args []string, stdout, stderr io.Writer) (int, bool) {
	if len(args) < 2 || args[0] != "app" || slices.ContainsFunc(args[2:], asksHelp) {
		return 0, false
	}
	switch args[1] {
	case "init":
		for _, arg := range args[2:] {
			if arg == "--page-plugin" || arg == "-page-plugin" {
				return 0, false
			}
		}
		return report(initApp(program, args[2:], stdout), stderr), true
	case "build":
		folder, out, ok := buildArguments(args[2:])
		if _, err := os.Stat(filepath.Join(folder, platform.ManifestName)); err != nil || !ok {
			return 0, false
		}
		err := buildApp(program, folder, out, stdout, stderr)
		if err == nil {
			saysLanguages(folder, stderr)
		}
		return report(err, stderr), true
	case "sign":
		// The same key signs both kinds; a page plugin's package is the documents' own command's.
		if !slices.ContainsFunc(args[2:], isServiceAppPackage) {
			return 0, false
		}
		return report(signApp(program, args[2:], stdout), stderr), true
	case "validate", "dev":
		if at := slices.IndexFunc(args[2:], isServiceAppPackage); at >= 0 && args[1] == "validate" {
			return report(validatePackage(args[2+at], stdout), stderr), true
		}
		// The page plugins' check and trial server read their own manifest.
		folder := "."
		if at := slices.IndexFunc(args[2:], func(arg string) bool { return !strings.HasPrefix(arg, "-") }); at >= 0 {
			folder = args[2+at]
		}
		if _, err := os.Stat(filepath.Join(folder, platform.ManifestName)); err != nil {
			return 0, false
		}
		if args[1] == "validate" {
			return report(validateApp(program, folder, stdout, stderr), stderr), true
		}
		return report(devApp(program, args[2:], stdout, stderr), stderr), true
	case "try":
		return report(tryApp(program, args[2:], stdout, stderr), stderr), true
	case "publish":
		// An app on the app platform's package; a page plugin's is the documents' own command's.
		if len(args) < 3 || strings.HasPrefix(args[2], "-") || !isServiceAppPackage(args[2]) {
			return 0, false
		}
		return report(publishApp(program, args[2:], stdout), stderr), true
	}
	return 0, false
}

func asksHelp(arg string) bool { return arg == "-h" || arg == "--help" }

// validateApp checks an app on the app platform's folder as its package is
// checked, packing it where nothing is kept.
func validateApp(program Program, folder string, stdout, stderr io.Writer) error {
	work, err := os.MkdirTemp("", "leafen-app-validate-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err := buildApp(program, folder, filepath.Join(work, "app.zip"), io.Discard, stderr); err != nil {
		return err
	}
	saysLanguages(folder, stderr)
	fmt.Fprintf(stdout, "%s checks: it packs and would install. `%s` makes its package.\n", folder, program.Command("app build", folder))
	return nil
}

// validatePackage checks an app's package as it is, as whoever reviews one
// does, and says who runs each of its actions.
func validatePackage(file string, stdout io.Writer) error {
	pack, err := readPackage(file)
	if err != nil {
		return err
	}
	manifest, err := platform.CheckBuiltPackage(pack)
	if err != nil {
		return fmt.Errorf("the package wouldn't install: %w", err)
	}
	fmt.Fprintf(stdout, "%s checks: it is %s %s, and would install.\n", file, manifest.ID, manifest.Version)
	saysCallers(manifest, stdout)
	return nil
}

// buildArguments are the folder `leafen app build` names, this one without,
// and the file it writes to, "" for the app's own name; false for what the
// app platform's build doesn't take, such as --help.
func buildArguments(args []string) (folder, out string, ok bool) {
	flags := flag.NewFlagSet("app build", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&out, "o", "", "")
	flags.StringVar(&out, "output", "", "")
	folders := []string{}
	for rest := args; len(rest) > 0; {
		if err := flags.Parse(rest); err != nil {
			return ".", "", false
		}
		if rest = flags.Args(); len(rest) > 0 {
			folders, rest = append(folders, rest[0]), rest[1:]
		}
	}
	if len(folders) == 0 {
		return ".", out, true
	}
	return folders[0], out, len(folders) == 1
}

func report(err error, stderr io.Writer) int {
	if err == nil {
		return 0
	}
	fmt.Fprintln(stderr, "Error:", err)
	return 1
}

var (
	slugCleaner = regexp.MustCompile(`[^a-z0-9-]+`)
	slugShape   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,38}[a-z0-9]$`)
	idShape     = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9-]*)+$`)
)

// initApp writes a new app's folder.
func initApp(program Program, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("app init", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	id := flags.String("id", "", "the app's id, a reverse domain name (default com.example.<slug>)")
	slug := flags.String("slug", "", "the app's address under /a/ (default: the folder's name)")
	name := flags.String("name", "", "the app's name")
	developer := flags.String("developer", "Your name", "who makes the app")
	folders := []string{}
	for rest := args; len(rest) > 0; {
		if err := flags.Parse(rest); err != nil {
			if slices.ContainsFunc(args, func(arg string) bool { return arg == "--worker" || arg == "-worker" }) {
				return fmt.Errorf("--worker goes with --page-plugin, for a page plugin with a Go worker: %s — an app on the app platform has one without asking",
					program.Command("app init <folder> --page-plugin --worker"))
			}
			return fmt.Errorf("%v — usage: %s (--page-plugin for a page plugin)", err,
				program.Command("app init <folder> [--id …] [--slug …] [--name …] [--developer …]"))
		}
		if rest = flags.Args(); len(rest) > 0 {
			folders, rest = append(folders, rest[0]), rest[1:]
		}
	}
	if len(folders) != 1 {
		return errors.New("name the new app's folder: " + program.Command("app init <folder>"))
	}
	folder := folders[0]
	if entries, err := os.ReadDir(folder); err == nil && len(entries) > 0 {
		return fmt.Errorf("%s isn't empty", folder)
	}
	if *slug == "" {
		*slug = strings.Trim(slugCleaner.ReplaceAllString(strings.ToLower(filepath.Base(folder)), "-"), "-")
	}
	if !slugShape.MatchString(*slug) {
		return fmt.Errorf("the slug %q isn't 2-40 lowercase letters, digits or dashes: pass --slug", *slug)
	}
	if *id == "" {
		*id = "com.example." + *slug
	}
	if !idShape.MatchString(*id) {
		return fmt.Errorf("the id %q isn't a reverse domain name such as com.example.notes: pass --id", *id)
	}
	if *name == "" {
		*name = strings.ToUpper((*slug)[:1]) + strings.ReplaceAll((*slug)[1:], "-", " ")
	}
	files, err := initFiles(*id, *slug, *name, *developer)
	if err != nil {
		return err
	}
	for file, content := range files {
		target := filepath.Join(folder, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, content, 0o644); err != nil {
			return err
		}
	}
	fmt.Fprintf(stdout, "wrote %s (%s, an app for the app platform at /a/%s/)\n\n", folder, *id, *slug)
	fmt.Fprintf(stdout, "  %s   try it on a Leafen of its own on this computer\n", program.Command("app dev", folder))
	fmt.Fprintf(stdout, "  %s   pack it, building its worker (Go 1.24 or later)\n", program.Command("app build", folder))
	fmt.Fprintln(stdout, "  then install the package in Server admin → Apps → Install from file, or have your agent install it (AGENTS.md)")
	fmt.Fprintf(stdout, "\nA page plugin — a small tool keeping its data in pages and databases — is `%s`.\n", program.Command("app init --page-plugin"))
	return nil
}

// initFiles are a new app's files: notes its people keep.
func initFiles(id, slug, name, developer string) (map[string][]byte, error) {
	manifest, err := json.MarshalIndent(map[string]any{
		"schema": 1, "id": id, "slug": slug, "version": "0.1.0", "name": map[string]string{"en": name, "ko": name},
		"description": map[string]string{"en": "Notes its people keep together.", "ko": "함께 쓰는 메모."}, "developer": map[string]string{"name": developer},
		"icon": "ui/icon.svg", "screen": "ui/index.html", "worker": "workers/main.wasm",
		"actions": []string{"list", "add"}, "reads": []string{"list"}, "device": []string{"clipboard-write"},
		"agent": map[string]any{"about": "Notes the people of this app keep together.", "actions": []map[string]any{
			{"action": "list", "name": map[string]string{"en": "List notes", "ko": "메모 보기"}, "about": "The newest notes, with who wrote each."}}},
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{
		platform.ManifestName: append(manifest, '\n'),
		"data/1.sql":          []byte("CREATE TABLE notes (id INTEGER PRIMARY KEY, author TEXT NOT NULL, body TEXT NOT NULL, at TEXT NOT NULL);\n"),
		"worker/go.mod":       []byte("module " + strings.ReplaceAll(id, ".", "/") + "/worker\n\ngo 1.24\n"),
		"worker/main.go":      []byte(strings.ReplaceAll(initWorker, "{{name}}", name)),
		"ui/index.html":       []byte(strings.ReplaceAll(initScreen, "{{name}}", name)),
		"ui/app.js":           []byte(initScreenScript),
		"ui/icon.svg":         []byte(initIcon),
		"README.md":           []byte(strings.ReplaceAll(initReadme, "{{name}}", name)),
		".gitignore":          []byte("workers/\n*.zip\n"),
	}
	for language, words := range initWords {
		files["ui/locales/"+language+".json"] = []byte(words)
		files["worker/words/"+language+".json"] = []byte(initRefusals[language])
	}
	for target, from := range platformsdk.Paths() {
		content, err := fs.ReadFile(platformsdk.Files, from)
		if err != nil {
			return nil, err
		}
		if target == "LICENSE" {
			target = "SDK-LICENSE"
		}
		files[target] = content
	}
	return files, nil
}

// buildApp packs an app's folder into out, <slug>-<version>.zip without one:
// its manifest, with data/*.sql as its steps, its ui/ and its run/, and its worker built
// from worker/ (or workers/ as they are, for one without a Go worker).
func buildApp(program Program, folder, out string, stdout, stderr io.Writer) error {
	raw, err := os.ReadFile(filepath.Join(folder, platform.ManifestName))
	if err != nil {
		return err
	}
	manifest := map[string]any{}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return fmt.Errorf("%s doesn't read: %v", platform.ManifestName, err)
	}
	steps, err := sqlSteps(filepath.Join(folder, "data"))
	if err != nil {
		return err
	}
	if steps != nil {
		manifest["storage"] = map[string]any{"migrations": steps}
	}
	files := map[string][]byte{}
	if source := filepath.Join(folder, "worker"); exists(filepath.Join(source, "go.mod")) {
		wasm, err := buildWorker(source, stderr)
		if err != nil {
			return err
		}
		worker, _ := manifest["worker"].(string)
		if worker == "" {
			worker = "workers/main.wasm"
		}
		files[worker] = wasm
	}
	for _, part := range []string{"ui", "workers", "tables", "site", "run"} {
		if err := addFolder(files, folder, part); err != nil {
			return err
		}
	}
	files[platform.ManifestName], _ = json.MarshalIndent(manifest, "", "  ")
	pack, err := zipped(files)
	if err != nil {
		return err
	}
	checked, err := platform.CheckBuiltPackage(pack)
	if err != nil {
		return fmt.Errorf("the package wouldn't install: %w", err)
	}
	if out == "" {
		out = checked.Slug + "-" + checked.Version + ".zip"
	}
	if err := os.WriteFile(out, pack, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "wrote %s (%d KB): install it in Server admin → Apps → Install from file, or have your agent install it (AGENTS.md)\n",
		out, (len(pack)+1023)/1024)
	saysCallers(checked, stdout)
	// What the screen's words lack goes with validate's answer too, whose own lines are discarded.
	for _, note := range appwords.Notes(folder, platform.ManifestName, manifest) {
		fmt.Fprintln(stderr, "Words: "+note+".")
	}
	for _, note := range slices.Concat(screenNotes(files), modulesApart(files), appframe.TakenByUpload(checked.Device)) {
		fmt.Fprintln(stderr, "Screen: "+note+".")
	}
	// What its files ask that Leafen will answer otherwise.
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if note := appbuild.Going(name, files[name]); note != "" {
			fmt.Fprintln(stderr, "Changing: "+note+".")
		}
	}
	if checked.Developer == nil || checked.Developer.KeyFingerprint == "" {
		fmt.Fprintf(stdout, "It isn't signed: `%s`, its fingerprint in developer.keyFingerprint, then `%s`.\n",
			program.Command("app key <file>"), program.Command("app sign"))
	} else {
		fmt.Fprintf(stdout, "Sign it: %s --key <key file> -o %s\n", program.Command("app sign", out),
			program.Word(strings.TrimSuffix(out, ".zip")+"-signed.zip"))
	}
	return nil
}

// sqlSteps are an app's data/*.sql, in the order of the numbers they start
// with; nil for an app without data/.
func sqlSteps(folder string) ([]string, error) {
	entries, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	number := func(name string) int {
		end := 0
		for end < len(name) && name[end] >= '0' && name[end] <= '9' {
			end++
		}
		value, _ := strconv.Atoi(name[:end])
		return value
	}
	sort.SliceStable(names, func(a, b int) bool { return number(names[a]) < number(names[b]) })
	steps := []string{}
	for _, name := range names {
		step, err := appbuild.ReadAtMost(filepath.Join(folder, name), platform.MaxPackageBytes)
		if errors.Is(err, appbuild.ErrOver) {
			return nil, fmt.Errorf("the package wouldn't install: with data/%s, %w", name, platform.ErrUnpacksTooLarge)
		}
		if err != nil {
			return nil, err
		}
		steps = append(steps, string(step))
	}
	return steps, nil
}

// buildWorker builds a worker's Go module, as `leafen app build` builds a
// page plugin's (internal/appbuild), and answers its bytes.
func buildWorker(source string, stderr io.Writer) ([]byte, error) {
	goMod, err := os.ReadFile(filepath.Join(source, "go.mod"))
	if err != nil {
		return nil, err
	}
	toolchain := appbuild.Toolchain(goMod)
	if err := appbuild.Available(source, toolchain); err != nil {
		return nil, err
	}
	target, err := os.CreateTemp("", "leafen-worker-*.wasm")
	if err != nil {
		return nil, err
	}
	name := target.Name()
	_ = target.Close()
	defer func() { _ = os.Remove(name) }()
	absolute, err := filepath.Abs(source)
	if err != nil {
		return nil, err
	}
	if err := appbuild.Build(absolute, name, toolchain, stderr); err != nil {
		// The machine's Go only where it is the cause; else the code, which the compiler's lines above name.
		if why := appbuild.Explain(absolute, toolchain, err); why != nil {
			return nil, fmt.Errorf("building the Go worker in %s: %w", source, why)
		}
		if why := helperApart(source); why != "" {
			return nil, fmt.Errorf("building the Go worker in %s failed: %s", source, why)
		}
		return nil, fmt.Errorf("building the Go worker in %s failed (%v): the Go compiler's messages above say where", source, err)
	}
	wasm, err := os.ReadFile(name)
	if err == nil && len(wasm) == 0 {
		err = fmt.Errorf("building the Go worker in %s made nothing", source)
	}
	return wasm, err
}

func exists(file string) bool {
	_, err := os.Stat(file)
	return err == nil
}

// readPackage is a package's bytes, read no further than what one may hold.
func readPackage(file string) ([]byte, error) {
	pack, err := appbuild.ReadAtMost(file, platform.MaxPackageBytes)
	if errors.Is(err, appbuild.ErrOver) {
		return nil, platform.ErrPackageTooLarge
	}
	return pack, err
}

// addFolder adds a folder's files under its name, as the package keeps them,
// stopping at the one that makes it more than a package may hold.
func addFolder(files map[string][]byte, root, part string) error {
	base := filepath.Join(root, part)
	if !exists(base) {
		return nil
	}
	left := int64(platform.MaxPackageBytes)
	for _, content := range files {
		left -= int64(len(content))
	}
	return filepath.WalkDir(base, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relative, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(relative)
		if _, built := files[name]; built {
			return nil
		}
		content, err := appbuild.ReadAtMost(file, max(left, 0))
		if errors.Is(err, appbuild.ErrOver) {
			return fmt.Errorf("the package wouldn't install: with %s, %w", name, platform.ErrUnpacksTooLarge)
		}
		files[name] = content
		left -= int64(len(content))
		return err
	})
}

// zipped is the package's zip, its files in the order of their names.
func zipped(files map[string][]byte) ([]byte, error) {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	buffer := &bytes.Buffer{}
	writer := zip.NewWriter(buffer)
	for _, name := range names {
		entry, err := writer.CreateHeader(&zip.FileHeader{Name: path.Clean(name), Method: zip.Deflate})
		if err != nil {
			return nil, err
		}
		if _, err := entry.Write(files[name]); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
