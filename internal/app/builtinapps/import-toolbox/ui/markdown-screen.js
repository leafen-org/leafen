// The Markdown tools card's screen: the person chooses a Markdown export —
// Bear's, Joplin's, Craft's, Roam's — or an Obsidian vault's folder as a ZIP,
// or Leafen hands the screen a vault the person picked from their drive (as a
// ZIP of its folder, importSource.driveFolder); the toolbox turns it into a
// bundle and hands it to Leafen. What stops a vault is said of a vault, in
// the words of every card that moves one (vaultFailed); an export's, of an
// export.
import { connect } from "./leafen-app-sdk.js";
import { lossLine } from "./losses.js";
import { markdownToolBundle } from "./markdown-tools.js";
import { countsLine, say, strings } from "./strings.js";
import { nameScreen } from "./screen-words.js";
import { ZipError } from "./zip.js";

const app = await connect();
const text = strings(app.context);
nameScreen(app.context);
const $ = (id) => document.getElementById(id);
// The tool an export came from, by its own name in every language.
const TOOL_NAMES = { bear: "Bear", joplin: "Joplin", roam: "Roam", obsidian: "Obsidian", markdown: "Markdown" };
document.documentElement.dataset.theme = app.context.theme;
app.onTheme((theme) => { document.documentElement.dataset.theme = theme; });
$("pick-label").textContent = text.markdownPick;
$("choose").textContent = text.choose;
$("lead").textContent = text.markdownLead;
$("go").textContent = text.go;
const state = (message, tone) => {
  $("state").textContent = message;
  if (tone) $("state").dataset.tone = tone;
  else delete $("state").dataset.tone;
};

let made = null;
let turn = 0;
// What was chosen last is what moves: a ZIP the person chose, or the vault
// Leafen handed as the screen opened; one read earlier and finished later is dropped.
async function prepare(file, vaultName = "") {
  const mine = ++turn;
  made = null;
  $("go").disabled = true;
  $("summary").hidden = true;
  $("choose").textContent = vaultName || file.name;
  try {
    const read = await markdownToolBundle(file, {
      labels: text, earlier: app.context.importSource?.earlier ?? [], vaultName,
      progress: (done, total) => { if (mine === turn) state(say(app.context, "markdownReading", { done, total })); },
    });
    if (mine !== turn) return;
    made = read;
    $("summary-title").textContent = `${made.name} · ${TOOL_NAMES[made.tool]}`;
    $("summary-counts").textContent = countsLine(app.context, [["countPages", made.counts.pages], ["countFiles", made.counts.files]]);
    $("summary-again").textContent = made.tool === "obsidian" ? text.obsidianAgain : text.markdownAgain;
    $("summary-again").hidden = !(app.context.importSource?.earlier ?? []).includes(made.sourceId);
    $("summary-losses").replaceChildren(...made.losses.map((loss) => {
      const item = document.createElement("li");
      item.textContent = lossLine(loss, [text.lossCsv]);
      return item;
    }));
    $("summary").hidden = false;
    $("go").disabled = false;
    state("");
  } catch (error) {
    if (mine !== turn) return;
    const reason = error instanceof ZipError ? (error.message === "not-zip" ? text.notZip : error.message) : error.message;
    state(say(app.context, error?.vault ? "vaultFailed" : "failed", { reason }), "error");
  }
}
$("choose").addEventListener("click", () => $("file").click());
$("file").addEventListener("change", () => {
  const file = $("file").files?.[0];
  $("file").value = "";
  if (file) void prepare(file);
});
const handed = app.context.importSource?.driveFolder;
if (handed?.file instanceof Blob) void prepare(handed.file, String(handed.name ?? ""));
$("go").addEventListener("click", async () => {
  if (!made) return;
  const moving = made;
  $("go").disabled = true;
  $("choose").disabled = true;
  state(text.handing);
  try {
    await app.importBundle(moving.blob);
    state(text.taken);
  } catch (error) {
    state(say(app.context, moving.tool === "obsidian" ? "vaultFailed" : "failed", { reason: error.message }), "error");
    $("go").disabled = false;
    $("choose").disabled = false;
  }
});
