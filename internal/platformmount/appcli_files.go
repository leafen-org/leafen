//go:build !leafen_noapps

package platformmount

// The files `leafen app init` starts an app with (appcli.go): notes its people
// keep together, one action that reads them and one that adds one.

const initWorker = `//go:build wasip1

// {{name}}: notes its people keep together. Each action is a function the
// screen runs by name (the manifest's actions); host.go and the host_*.go beside
// it are the SDK's helper.
package main

import (
	"embed"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

type note struct {
	ID     int64  ` + "`json:\"id\"`" + `
	Author string ` + "`json:\"author\"`" + `
	Body   string ` + "`json:\"body\"`" + `
	At     string ` + "`json:\"at\"`" + `
}

// What the worker refuses with is a sentence its person reads, in their
// language: words/<language>.json, English's where a language or a word is missing.
//
//go:embed words
var words embed.FS

func refuse(language, word string) int32 {
	for _, each := range []string{language, "en"} {
		said := map[string]string{}
		file, _ := words.ReadFile("words/" + each + ".json")
		if json.Unmarshal(file, &said) == nil && said[word] != "" {
			return fail(said[word])
		}
	}
	return fail(word)
}

// list answers the newest notes. It is in the manifest's reads: it changes nothing.
//
//go:wasmexport list
func list() int32 {
	kept, err := rows(` + "`SELECT id, author, body, at FROM notes ORDER BY id DESC LIMIT 50`" + `)
	if err != nil {
		return refuse(readTold().Language, "unread")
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
		return refuse(from.Language, "person")
	}
	asked := struct {
		Body string ` + "`json:\"body\"`" + `
	}{}
	if json.Unmarshal(from.Input, &asked) != nil || strings.TrimSpace(asked.Body) == "" || utf8.RuneCountInString(asked.Body) > 2000 {
		return refuse(from.Language, "length")
	}
	if err := exec(` + "`INSERT INTO notes (author, body, at) VALUES (?, ?, ?)`" + `, from.Person.Name, strings.TrimSpace(asked.Body), from.Now); err != nil {
		return refuse(from.Language, "unkept")
	}
	return output(map[string]any{"ok": true})
}

func main() {}
`

const initScreen = `<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<title>{{name}}</title>
<style>
  body { font: 16px/1.5 -apple-system, "Segoe UI", sans-serif; margin: 24px; max-width: 640px; }
  [data-theme="dark"] body { background: #191919; color: #d4d4d4; }
  form { display: flex; gap: 8px; margin-bottom: 16px; }
  input { flex: 1; font: inherit; padding: 4px 8px; }
  li { margin: 6px 0; } small { opacity: 0.6; }
</style>
<body>
<h1 data-say="title">Notes</h1>
<form id="add"><input name="body" autocomplete="off" required maxlength="2000" data-say-label="write" aria-label="Write a note" placeholder="Write a note"><button data-say="add">Add</button></form>
<p id="count"></p>
<p id="problem" role="alert"></p>
<ul id="notes"></ul>
<script type="module" src="./app.js"></script>
</body>
</html>
`

const initScreenScript = `// The screen: it runs the app's actions through the page around it (leafen.js),
// in its person's language — its words are ui/locales/<language>.json, English's
// where a language or a word is missing. index.html has English's, and names the
// word of each: data-say its text's, data-say-label a field's name.
import { context, copyText, on, run, words } from "./leafen.js";

const list = document.getElementById("notes");
const problem = document.getElementById("problem");
const form = document.getElementById("add");
const say = await words();
for (const part of document.querySelectorAll("[data-say]")) part.textContent = say(part.dataset.say);
for (const field of document.querySelectorAll("[data-say-label]")) field.placeholder = field.ariaLabel = say(field.dataset.sayLabel);

async function draw() {
  const { notes } = await run("list");
  document.getElementById("count").textContent = say("count", { count: notes.length });
  list.replaceChildren(...notes.map((note) => {
    const line = document.createElement("li");
    const by = document.createElement("small");
    by.textContent = " — " + note.author + " ";
    line.append(note.body, by, copying(note.body));
    return line;
  }));
}

// A button that copies a text, on a server opened by plain http too.
function copying(text) {
  const button = document.createElement("button");
  button.textContent = say("copy");
  button.addEventListener("click", async () => {
    try {
      if (await copyText(text)) button.textContent = say("copied");
    } catch (error) {
      problem.textContent = error.message;
    }
  });
  return button;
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

// Light or dark, as Leafen is for the person now, and as they change it.
const look = ({ theme }) => { document.documentElement.dataset.theme = theme ?? "light"; };
context.then(look);
on("context", look);
draw().catch((error) => { problem.textContent = error.message; });
`

// initWords are the screen's words: English's, the original, and Korean's. A
// language Leafen speaks that the app lacks reads English.
var initWords = map[string]string{
	"en": `{
  "title": "Notes",
  "write": "Write a note",
  "add": "Add",
  "copy": "Copy",
  "copied": "Copied",
  "count_one": "{{count}} note",
  "count_other": "{{count}} notes"
}
`,
	"ko": `{
  "title": "메모",
  "write": "메모 쓰기",
  "add": "추가",
  "copy": "복사",
  "copied": "복사됨",
  "count_other": "메모 {{count}}개"
}
`,
}

// initRefusals are the worker's words, what it refuses with, in the same languages.
var initRefusals = map[string]string{
	"en": `{
  "unread": "The notes couldn't be read.",
  "person": "A note is written by a person.",
  "length": "Write a note of 1 to 2,000 characters.",
  "unkept": "The note wasn't kept."
}
`,
	"ko": `{
  "unread": "메모를 읽지 못했습니다.",
  "person": "메모는 사람만 쓸 수 있습니다.",
  "length": "메모는 1자에서 2,000자까지 쓸 수 있습니다.",
  "unkept": "메모를 저장하지 못했습니다."
}
`,
}

const initIcon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="#2383e2"/><path d="M18 20h28M18 32h28M18 44h18" stroke="#fff" stroke-width="5" stroke-linecap="round"/></svg>
`

const initReadme = "# {{name}}\n\nAn app for Leafen's app platform. `leafen-service-app.json` says what it is and what it may reach; `ui/` is its screen, " +
	"`worker/` its Go worker, `data/` its SQL steps. The screen's words are `ui/locales/<language>.json`, a file for each of the 58 languages Leafen speaks " +
	"(English's where one is missing), and what the worker refuses with `worker/words/<language>.json`. `AGENTS.md` is the short guide; `docs/platform-apps.md` in Leafen's source the full one.\n\n" +
	"    leafen app dev          try it on a Leafen of its own on this computer; `leafen app try` asks that one\n" +
	"    leafen app build        pack it into <slug>-<version>.zip, building the worker\n\n" +
	"Install the package in Server admin → Apps → Install from file, or have your agent install it as `AGENTS.md` says. `worker/host.go` and the four `worker/host_*.go`, `ui/leafen.js`, `ui/leafen-room.js`, `ui/leafen-doc.js` and `AGENTS.md` are the SDK's (Apache-2.0, `SDK-LICENSE`).\n"
