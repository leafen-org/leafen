// What the server's administrator hasn't turned on for the app, in one line
// over its screen: an app may not look at what it can do here (context.can),
// and would leave its person at an empty screen, or have them let it what isn't
// theirs to. Each part's name opens the window that says why and has them ask
// for it (explain.ts), an administrator turn it on. Closed, it isn't said again
// of the same parts in this browser.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { explainHere, partName, type Can } from "./explain";
import { element } from "./parts";
import { wordsIn } from "./words";

const saidKey = (slug: string, session: Session) => `leafen-app-shut:${slug}:${session.user.id}`;

/** The parts of these this browser hasn't been told of, as it was closed. */
function unsaidOf(shut: readonly string[], key: string): string[] {
  try {
    const said = (window.localStorage.getItem(key) ?? "").split(" ");
    if (!shut.length) window.localStorage.removeItem(key);
    return shut.filter((part) => !said.includes(part));
  } catch {
    return [...shut];
  }
}

/** Draws the line over the app's screen in the place of the one before; none where nothing is off, or all of it was said. `letHere` is done once an administrator turned one on there. */
export function sayShut(app: { slug: string; name: string }, shut: readonly string[], session: Session, language: string, can: Can, letHere: () => void): void {
  const key = saidKey(app.slug, session);
  document.querySelector(".shut-band")?.remove();
  if (!unsaidOf(shut, key).length) return;
  const text = wordsIn(language, "shut");
  // Several ways to the same thing have one name: the first of them is told of.
  const named = new Map<string, string>();
  for (const part of shut) if (!named.has(partName(language, part, false))) named.set(partName(language, part, false), part);
  const band = element("div", undefined, "shut-band");
  band.setAttribute("role", "note");
  band.dataset.shutBand = shut.join(" ");
  const names = element("span", undefined, "names");
  for (const [name, part] of named) {
    const button = element("button", name);
    button.type = "button";
    button.dataset.shutPart = part;
    button.addEventListener("click", () => void explainHere(app, part, session, language, letHere, can));
    names.append(button);
  }
  const close = element("button", "×", "close");
  close.type = "button";
  close.setAttribute("aria-label", text.close);
  close.addEventListener("click", () => {
    try {
      window.localStorage.setItem(key, shut.join(" "));
    } catch {
      // A browser that keeps nothing says it again next time.
    }
    band.remove();
  });
  const line = element("p", text.line);
  line.append(" ", names);
  band.append(line, close);
  document.getElementById("place")?.before(band);
}
