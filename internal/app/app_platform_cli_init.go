//go:build !leafen_noapps

package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	appsdk "leafen.org/leafen/sdk/app"
)

// `leafen app init` writes a new app's folder: its manifest, a screen on the
// app SDK with its words in English and Korean and, when asked, a Go worker
// with a copy of the SDK's helper, so it builds without fetching anything (on
// a closed network too).

var appInitSlugCleaner = regexp.MustCompile(`[^a-z0-9-]+`)

// appPagePluginPlace is where a page plugin is found once on a Leafen, and
// how it is shared: the market's apps and games leave page plugins out, and
// Leafen's list of apps takes none but its own.
const appPagePluginPlace = "In Leafen a page plugin is found in the pages' Settings → Organization → Page plugins, " +
	"where the organization turns it on for its people; only the server's administrator installs one. " +
	"Share it as its .leafenapp file or a release of its GitHub repository: an administrator installs it from a file " +
	"or by the repository's address (Leafen's list of apps takes apps on the app platform, not page plugins)."

func appInitCommand() *cobra.Command {
	id, slug, name, developer, worker, pagePlugin := "", "", "", "", false, false
	command := &cobra.Command{
		// New apps are the app platform's, which the program writes before
		// this command is reached (internal/platformmount); this one writes a
		// page plugin, with --page-plugin.
		Use: "init <folder>", Short: "Write a new app's folder: an app platform app, or with --page-plugin a page plugin", Args: appArguments("folder for the new app", true),
		RunE: func(command *cobra.Command, args []string) error {
			folder := args[0]
			if entries, err := os.ReadDir(folder); err == nil && len(entries) > 0 {
				return fmt.Errorf("%s isn't empty", folder)
			}
			if slug == "" {
				slug = strings.Trim(appInitSlugCleaner.ReplaceAllString(strings.ToLower(filepath.Base(folder)), "-"), "-")
			}
			if !appSlugPattern.MatchString(slug) {
				return fmt.Errorf("the slug %q isn't 2-40 lowercase letters, digits or dashes: pass --slug", slug)
			}
			if id == "" {
				id = "com.example." + slug
			}
			if !appIDPattern.MatchString(id) {
				return fmt.Errorf("the id %q isn't a reverse domain name such as com.example.approvals: pass --id", id)
			}
			if name == "" {
				name = strings.ToUpper(slug[:1]) + strings.ReplaceAll(slug[1:], "-", " ")
			}
			files, err := appInitFiles(id, slug, name, developer, worker)
			if err != nil {
				return err
			}
			for path, data := range files {
				target := filepath.Join(folder, filepath.FromSlash(path))
				if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(target, data, 0o644); err != nil {
					return err
				}
			}
			out := command.OutOrStdout()
			fmt.Fprintf(out, "wrote %s (%s, %s)\n\n", folder, id, pagesAddress("/apps/"+slug))
			// The next commands name the program as it is typed here; the
			// README the folder keeps names leafen, as a document read on
			// any computer does (docs/apps.md).
			fmt.Fprintf(out, "  %s        try it on a throwaway local Leafen\n", appTypedCommand("dev", folder))
			fmt.Fprintf(out, "  %s   check it as Leafen does\n", appTypedCommand("validate", folder))
			fmt.Fprintf(out, "  %s      pack it into a .leafenapp file\n", appTypedCommand("build", folder))
			if worker {
				fmt.Fprintln(out, "\nThe Go worker in worker/ builds to workers/main.wasm on each of these (Go 1.24 or later).")
			}
			fmt.Fprintln(out, "\n"+appPagePluginPlace)
			return nil
		},
	}
	command.Flags().StringVar(&id, "id", "", "the app's id, a reverse domain name (default com.example.<slug>)")
	command.Flags().StringVar(&slug, "slug", "", "the app's address: /a/<slug>/, or under /apps/ for a page plugin (default: the folder's name)")
	command.Flags().StringVar(&name, "name", "", "the app's name")
	command.Flags().StringVar(&developer, "developer", "Your name", "who makes the app")
	command.Flags().BoolVar(&worker, "worker", false, "with --page-plugin, add a Go worker with an action")
	command.Flags().BoolVar(&pagePlugin, "page-plugin", false, "write a page plugin, a tool keeping its data in pages and databases, rather than an app platform app")
	return command
}

func appInitFiles(id, slug, name, developer string, worker bool) (map[string][]byte, error) {
	manifest := appManifest{Schema: 1, ID: id, Slug: slug, Version: "0.1.0", Name: map[string]string{"en": name, "ko": name},
		Description: map[string]string{"en": "What " + name + " does.", "ko": name + "에서 하는 일."}, Developer: appManifestDeveloper{Name: developer}, Category: "work",
		Surfaces: appManifestSurfaces{FullPage: &appManifestEntry{Entry: "ui/index.html"}}, PersonAccess: "read"}
	if worker {
		manifest.Workers = []appManifestWorker{{Name: "main", Module: "workers/main.wasm", Functions: []string{"hello"}}}
		manifest.Actions = []appManifestAction{{Key: "hello", Name: map[string]string{"en": "Say hello", "ko": "인사하기"},
			Input: json.RawMessage(`{"type":"object","properties":{"name":{"type":"string","maxLength":60}}}`),
			RunAs: "app", Worker: "main", Function: "hello", Risk: "low"}}
	}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	module, err := fs.ReadFile(appsdk.Files, "dist/index.js")
	if err != nil {
		return nil, err
	}
	agents, err := fs.ReadFile(appsdk.Files, "AGENTS.md")
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{
		appManifestFile:        append(encoded, '\n'),
		"ui/index.html":        []byte(strings.ReplaceAll(appInitPage, "{{name}}", name)),
		"ui/app.js":            []byte(appInitScript(worker)),
		"ui/leafen-app-sdk.js": module,
		"README.md":            []byte(strings.NewReplacer("{{name}}", name, "{{slug}}", slug).Replace(appInitReadme)),
		"AGENTS.md":            agents,
		".gitignore":           []byte("*.leafenapp\n"),
		"ui/locales/en.json":   []byte(appInitWords["en"]),
		"ui/locales/ko.json":   []byte(appInitWords["ko"]),
	}
	if !worker {
		return files, nil
	}
	files[".gitignore"] = []byte("*.leafenapp\n/workers/main.wasm\n")
	files["worker/go.mod"] = []byte("module " + slug + "/worker\n\ngo 1.24\n")
	files["worker/main.go"] = []byte(strings.ReplaceAll(appInitWorker, "{{module}}", slug+"/worker"))
	helper := map[string]string{}
	raw, err := fs.ReadFile(appsdk.Files, "dist/go-helper.json")
	if err != nil || json.Unmarshal(raw, &helper) != nil || len(helper) == 0 {
		return nil, errors.New("this build has no Go helper from the SDK")
	}
	for path, text := range helper {
		files["worker/"+path] = []byte(text)
	}
	return files, nil
}

const appInitPage = `<!doctype html>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{name}}</title>
<style>
  :root { color-scheme: light dark; font: 15px/1.5 system-ui, sans-serif; }
  body { margin: 24px; }
  [data-theme="dark"] body { background: #191919; color: #e9e9e7; }
  button, input { font: inherit; }
</style>
<h1>{{name}}</h1>
<p id="hello">Connecting to Leafen…</p>
<script type="module" src="./app.js"></script>
`

func appInitScript(worker bool) string {
	script := `// The app's screen: it reaches Leafen only through the SDK's channel, in its
// person's language — its words are ui/locales/<language>.json, English's
// where a language or a word is missing.
import { connect } from "./leafen-app-sdk.js";

const leafen = await connect();
document.documentElement.dataset.theme = leafen.context.theme;
leafen.onTheme((theme) => { document.documentElement.dataset.theme = theme; });
const say = await leafen.words();

const me = await leafen.api("GET", "/account/profile");
const name = me.status === 200 ? me.body.displayName : "";
document.getElementById("hello").textContent = name ? say("hello", { name }) : say("helloAnyone");
`
	if worker {
		script += `
// The worker's action, run on the server.
const button = document.createElement("button");
button.textContent = say("ask");
button.addEventListener("click", async () => {
  const { output } = await leafen.action("hello", { name });
  await leafen.notice(output.message);
});
document.body.append(button);
`
	}
	return script
}

// appInitWords are the screen's words: English's, the original, and Korean's.
// A language Leafen speaks that the app lacks reads English.
var appInitWords = map[string]string{
	"en": "{\n  \"hello\": \"Hello, {{name}}.\",\n  \"helloAnyone\": \"Hello.\",\n  \"ask\": \"Ask the worker\"\n}\n",
	"ko": "{\n  \"hello\": \"{{name}}님, 안녕하세요.\",\n  \"helloAnyone\": \"안녕하세요.\",\n  \"ask\": \"워커에게 묻기\"\n}\n",
}

const appInitWorker = `// The app's worker. Each function the manifest's worker lists is exported
// here; leafen app validate, build and dev build this folder to
// workers/main.wasm, as its own module (local modules come by replace lines
// in go.mod). A toolchain line in go.mod makes the same bytes on any machine.
package main

import "{{module}}/leafen"

//go:wasmexport hello
func hello() int32 {
	input := struct {
		Name string ` + "`json:\"name\"`" + `
	}{}
	if _, err := leafen.Action(&input); err != nil {
		return leafen.Fail("the input isn't JSON")
	}
	leafen.Log("said hello to " + input.Name)
	if err := leafen.OutputJSON(map[string]string{"message": "Hello from the worker, " + input.Name + "!"}); err != nil {
		return leafen.Fail(err.Error())
	}
	return 0
}

func main() {}
`

const appInitReadme = "# {{name}}\n\nA Leafen app. `leafen-app.json` says what it is and what it may reach; `ui/` is its\n" +
	"screen, which reaches Leafen through `ui/leafen-app-sdk.js` (the app SDK, Apache-2.0). Its words are\n" +
	"`ui/locales/<language>.json`, a file for each of the 58 languages Leafen speaks (English's where one is missing).\n\n" +
	"- `leafen app dev .` — try it on a throwaway local Leafen; it reinstalls when files change.\n" +
	"- `leafen app validate .` — check it as Leafen does.\n" +
	"- `leafen app build .` — pack it into `{{slug}}-<version>.leafenapp` for an administrator to install.\n" +
	"- `leafen app key key.json`, then `leafen app sign <file> --key key.json` — sign it (keep the key secret).\n"
