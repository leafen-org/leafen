//go:build !leafen_noapps

package platformmount

// The files `leafen app init` starts an app with (appcli.go): notes its people
// keep together, one action that reads them and one that adds one.

const initWorker = `//go:build wasip1

// {{name}}: notes its people keep together. Each action is a function the
// screen runs by name (the manifest's actions); host.go is the SDK's helper.
package main

import (
	"encoding/json"
	"strings"
)

type note struct {
	ID     int64  ` + "`json:\"id\"`" + `
	Author string ` + "`json:\"author\"`" + `
	Body   string ` + "`json:\"body\"`" + `
	At     string ` + "`json:\"at\"`" + `
}

// list answers the newest notes. It is in the manifest's reads: it changes nothing.
//
//go:wasmexport list
func list() int32 {
	kept, err := rows(` + "`SELECT id, author, body, at FROM notes ORDER BY id DESC LIMIT 50`" + `)
	if err != nil {
		return fail("The notes couldn't be read.")
	}
	notes := []note{}
	for _, row := range kept {
		each := note{}
		_ = json.Unmarshal(row[0], &each.ID)
		_ = json.Unmarshal(row[1], &each.Author)
		_ = json.Unmarshal(row[2], &each.Body)
		_ = json.Unmarshal(row[3], &each.At)
		notes = append(notes, each)
	}
	return output(map[string]any{"notes": notes})
}

// add keeps a note under the name of the person who wrote it.
//
//go:wasmexport add
func add() int32 {
	from := readTold()
	if from.Person == nil {
		return fail("A note is written by a person.")
	}
	asked := struct {
		Body string ` + "`json:\"body\"`" + `
	}{}
	if json.Unmarshal(from.Input, &asked) != nil || strings.TrimSpace(asked.Body) == "" || len(asked.Body) > 2000 {
		return fail("Write a note of 1 to 2,000 characters.")
	}
	if err := exec(` + "`INSERT INTO notes (author, body, at) VALUES (?, ?, ?)`" + `, from.Person.Name, strings.TrimSpace(asked.Body), from.Now); err != nil {
		return fail("The note wasn't kept.")
	}
	return output(map[string]any{"ok": true})
}

func main() {}
`

const initScreen = `<!doctype html>
<html>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<title>{{name}}</title>
<style>
  body { font: 15px/1.5 -apple-system, "Segoe UI", sans-serif; margin: 24px; max-width: 640px; }
  [data-theme="dark"] body { background: #191919; color: #d4d4d4; }
  form { display: flex; gap: 8px; margin-bottom: 16px; }
  input { flex: 1; font: inherit; padding: 4px 8px; }
  li { margin: 6px 0; } small { opacity: 0.6; }
</style>
<body>
<h1>{{name}}</h1>
<form id="add"><input name="body" autocomplete="off"><button></button></form>
<p id="count"></p>
<p id="problem" role="alert"></p>
<ul id="notes"></ul>
<script type="module" src="./app.js"></script>
</body>
</html>
`

const initScreenScript = `// The screen: it runs the app's actions through the page around it (leafen.js),
// in its person's language — its words are ui/locales/<language>.json, English's
// where a language or a word is missing.
import { context, run, words } from "./leafen.js";

const list = document.getElementById("notes");
const problem = document.getElementById("problem");
const form = document.getElementById("add");
const say = await words();
form.body.placeholder = say("write");
form.querySelector("button").textContent = say("add");

async function draw() {
  const { notes } = await run("list");
  document.getElementById("count").textContent = say("count", { count: notes.length });
  list.replaceChildren(...notes.map((note) => {
    const line = document.createElement("li");
    const by = document.createElement("small");
    by.textContent = " — " + note.author;
    line.append(note.body, by);
    return line;
  }));
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  problem.textContent = "";
  try {
    await run("add", { body: form.body.value });
    form.reset();
    await draw();
  } catch (error) {
    problem.textContent = error.message;
  }
});

context.then(({ theme }) => { document.documentElement.dataset.theme = theme ?? "light"; });
draw().catch((error) => { problem.textContent = error.message; });
`

// initWords are the screen's words: English's, the original, and Korean's. A
// language Leafen speaks that the app lacks reads English.
var initWords = map[string]string{
	"en": `{
  "write": "Write a note",
  "add": "Add",
  "count_one": "{{count}} note",
  "count_other": "{{count}} notes"
}
`,
	"ko": `{
  "write": "메모 쓰기",
  "add": "추가",
  "count_other": "메모 {{count}}개"
}
`,
}

const initIcon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="#2383e2"/><path d="M18 20h28M18 32h28M18 44h18" stroke="#fff" stroke-width="5" stroke-linecap="round"/></svg>
`

const initReadme = "# {{name}}\n\nAn app for Leafen's app platform. `leafen-service-app.json` says what it is and what it may reach; `ui/` is its screen, " +
	"`worker/` its Go worker, `data/` its SQL steps. The screen's words are `ui/locales/<language>.json`, a file for each of the 58 languages Leafen speaks " +
	"(English's where one is missing). `AGENTS.md` is the short guide; `docs/platform-apps.md` in Leafen's source the full one.\n\n" +
	"    leafen app build        pack it into <slug>-<version>.zip, building the worker\n\n" +
	"Install the package in Server admin → Apps → Install from file, or have your agent install it as `AGENTS.md` says. `worker/host.go`, `ui/leafen.js` and `AGENTS.md` are the SDK's (Apache-2.0, `SDK-LICENSE`).\n"
