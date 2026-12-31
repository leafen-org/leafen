// What the app's page and the administration draw alike: elements, and the
// line that says what failed, why, and how to go on.
import { logFailure } from "@leafen/shared-web/failureLog";
import { hasArrow, waysCut } from "@leafen/shared-web/waysWhole/ways";
import { noteAway } from "./serverAway";
import { wordsIn } from "./words";

/** Makes an element; a window over the app's screen is appWindow.ts's alone to make. */
export function element<K extends Exclude<keyof HTMLElementTagNameMap, "dialog">>(tag: K, text?: string, className?: string): HTMLElementTagNameMap[K] {
  const made = document.createElement(tag);
  const ways = text !== undefined && hasArrow(text) ? waysCut(text) : null;
  if (ways) made.append(inLine("leafen-line", ...ways.map((part) => typeof part === "string" ? part : wayDrawn(part))));
  else if (text !== undefined) made.textContent = text;
  if (className) made.className = className;
  return made;
}

/** An element of a line with a way in it: of a name of its own, which no screen's rule for its spans reaches, and underlined as what it is in. */
function inLine(name: "leafen-line" | "leafen-way" | "leafen-name", ...parts: (string | Node)[]): HTMLElement {
  const made = document.createElement(name);
  made.style.textDecoration = "inherit";
  if (name !== "leafen-line") made.style.display = "inline-block";
  made.append(...parts);
  return made;
}

/** A way through the screens said in a line, drawn whole: it folds between its names where the line has no room for all (shared-web waysWhole). */
const wayDrawn = (names: string[]) => inLine("leafen-way", ...names.map((name, at) =>
  at % 2 === 0 ? inLine("leafen-name", name) : name || document.createElement("wbr")));

/** What an app says of itself, or a person wrote, in a line of its own: it reads its own way whichever way the screen does (shared-web readingSides.css). */
export function ownWords<E extends HTMLElement>(made: E): E {
  made.dataset.ownWords = "";
  return made;
}

/** A refusal as the platform answers it: its code, and its reason in the server's words. */
export class Refused extends Error {
  constructor(readonly code: string, message: string) {
    super(message);
  }
}

/** Reads a refusal from an answer, whatever is left of it. */
export async function refusalOf(response: Response): Promise<Refused> {
  const body = (await response.json().catch(() => ({}))) as { error?: unknown; message?: unknown };
  return new Refused(typeof body.error === "string" ? body.error : "", typeof body.message === "string" ? body.message : `HTTP ${response.status}`);
}

/**
 * What a screen says of a refusal it has no words for: its own line for any,
 * in the reader's language — the refusal's code kept in the log; and of a
 * server that takes no changes of its own, that nothing is saved here.
 */
export function unsaid(code: string, line: string): string {
  if (noteAway(code)) return wordsIn(document.documentElement.lang || "en", "refusals")[code === "server_moved" ? "server_moved" : "server_paused"];
  logFailure("platform", { code });
  return line;
}

/** What failed, with a button that tries it again when trying may help. */
export function failureLine(said: string, again?: { label: string; run: () => void }): HTMLElement {
  const line = element("div", undefined, "failure");
  line.setAttribute("role", "alert");
  line.append(element("p", said));
  if (again) {
    const button = element("button", again.label);
    button.type = "button";
    button.addEventListener("click", () => {
      button.disabled = true;
      again.run();
    });
    line.append(button);
  }
  return line;
}
