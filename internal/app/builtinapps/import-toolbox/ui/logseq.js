// The Logseq card's screen: the person chooses their graph folder as a ZIP,
// or Leafen hands the screen the one they chose before it opened
// (importSource.driveFolder); the toolbox turns it into a bundle and hands it
// to Leafen.
import { connect } from "./leafen-app-sdk.js";
import { logseqBundle } from "./logseq-convert.js";
import { countsLine, say, strings } from "./strings.js";
import { nameScreen } from "./screen-words.js";
import { ZipError } from "./zip.js";

const app = await connect();
const text = strings(app.context);
nameScreen(app.context);
const $ = (id) => document.getElementById(id);
document.documentElement.dataset.theme = app.context.theme;
app.onTheme((theme) => { document.documentElement.dataset.theme = theme; });
$("pick-label").textContent = text.logseqPick;
$("choose").textContent = text.choose;
$("lead").textContent = text.logseqLead;
$("go").textContent = text.go;
const state = (message, tone) => {
  $("state").textContent = message;
  if (tone) $("state").dataset.tone = tone;
  else delete $("state").dataset.tone;
};

let made = null;
let turn = 0;
// What was chosen last is what moves; one read earlier and finished later is dropped.
async function prepare(file) {
  const mine = ++turn;
  made = null;
  $("go").disabled = true;
  $("summary").hidden = true;
  $("choose").textContent = file.name;
  try {
    const read = await logseqBundle(file, {
      labels: text, progress: (done, total) => { if (mine === turn) state(say(app.context, "logseqReading", { done, count: total })); },
    });
    if (mine !== turn) return;
    made = read;
    $("summary-title").textContent = made.graph;
    $("summary-counts").textContent = countsLine(app.context, [["countPages", made.counts.pages], ["countFiles", made.counts.files]]);
    $("summary-again").textContent = text.logseqAgain;
    $("summary-again").hidden = !(app.context.importSource?.earlier ?? []).includes(made.sourceId);
    $("summary-losses").replaceChildren(...made.losses.map((loss) => {
      const item = document.createElement("li");
      item.textContent = `${loss.what} ${loss.count} — ${loss.why}`;
      return item;
    }));
    $("summary").hidden = false;
    $("go").disabled = false;
    state("");
  } catch (error) {
    if (mine !== turn) return;
    const reason = error instanceof ZipError ? (error.message === "not-zip" ? text.notZip : error.message) : error.message;
    state(say(app.context, "failed", { reason }), "error");
  }
}
$("choose").addEventListener("click", () => $("file").click());
$("file").addEventListener("change", () => {
  const file = $("file").files?.[0];
  $("file").value = "";
  if (file) void prepare(file);
});
const handed = app.context.importSource?.driveFolder;
if (handed?.file instanceof Blob) void prepare(handed.file);
$("go").addEventListener("click", async () => {
  if (!made) return;
  $("go").disabled = true;
  $("choose").disabled = true;
  state(text.handing);
  try {
    await app.importBundle(made.blob);
    state(text.taken);
  } catch (error) {
    state(say(app.context, "failed", { reason: error.message }), "error");
    $("go").disabled = false;
    $("choose").disabled = false;
  }
});
