import { connect } from "./leafen-app-sdk.js";
import { strings } from "./strings.js";
import { nameScreen } from "./screen-words.js";

const app = await connect();
const text = strings(app.context);
nameScreen(app.context, text.title);
document.documentElement.dataset.theme = app.context.theme;
app.onTheme((theme) => { document.documentElement.dataset.theme = theme; });
document.getElementById("title").textContent = text.title;
document.getElementById("lead").textContent = text.lead;
// Where each tool's window opens, and its cards on the import screen, whose own
// box at the top takes other files.
const imports = `${new URL(app.context.homeUrl).origin}/settings?section=import&tool=app.leafen.importtoolbox`;
const how = document.getElementById("how");
how.textContent = text.how;
how.addEventListener("click", () => void app.openLink(imports));
// In the order of the words' list.
const TOOLS = ["confluence", "evernote", "logseq", "siyuan", "markdown"];
text.tools.forEach((words, index) => {
  const item = document.createElement("li");
  const open = document.createElement("button");
  open.type = "button";
  open.className = "choice";
  open.dataset.tool = TOOLS[index];
  open.textContent = words;
  open.addEventListener("click", () => void app.openLink(`${imports}:${TOOLS[index]}`));
  item.append(open);
  document.getElementById("tools").append(item);
});
