// What the app's page and the administration draw alike: elements, and the
// line that says what failed, why, and how to go on.
import { logFailure } from "@leafen/shared-web/failureLog";

/** Makes an element; a window over the app's screen is appWindow.ts's alone to make. */
export function element<K extends Exclude<keyof HTMLElementTagNameMap, "dialog">>(tag: K, text?: string, className?: string): HTMLElementTagNameMap[K] {
  const made = document.createElement(tag);
  if (text !== undefined) made.textContent = text;
  if (className) made.className = className;
  return made;
}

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
 * in the reader's language — the refusal's code kept in the log.
 */
export function unsaid(code: string, line: string): string {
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
