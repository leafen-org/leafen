// The window that lets other Leafens take what is set up in an app, a form or a
// board's columns, by a link: an app's screen asks for it as its person presses
// a button of its (sdk/platform/ui/leafen.js share; docs/platform-apps.md
// "Sharing with other Leafens by a link"). The part in it is the one every
// service has (shared-web takeLink.tsx), brought with React only as it opens, so
// an app's screen waits for neither. The app hears only that the window opened:
// no link, no title, no name of anyone's in it.
import { pressedInApp } from "./appPress";
import { openWindow, windowBusy } from "./appWindow";
import { element } from "./parts";
import { refusal } from "./refusals";
import { wordsIn } from "./words";

/** A setup of the app's by its key in the manifest and its own ID: what the server knows it by (internal/platform/share_setups.go). */
const setupThing = (slug: string, key: string, of: string) => ({ kind: "apps.setup", id: `${slug}/${key}/${of}` });

/**
 * Opens it for the setup an app's screen names, `key` and `of`, only as its person pressed something there just now; the
 * screen hears that it opens, or why it doesn't. Whether there is such a setup, and whether it is theirs to share, the
 * window says by the server's answer.
 */
export function shareAsked({ slug, message, language, say }: { slug: string; message: object; language: string; say: (message: object) => void }): void {
  const { id, key, of } = message as { id: number; key?: unknown; of?: unknown };
  const answer = (why?: string) => say({ leafen: "result", id, ...(why ? { ok: false, ...refusal(language, why) } : { ok: true }) });
  if (typeof key !== "string" || typeof of !== "string" || !key || !of) return answer("failed");
  void pressedInApp().then(async (pressed) => {
    if (!pressed) return answer("not_pressed");
    if (!(await windowBusy())) void open(setupThing(slug, key, of), key, language);
    return answer();
  }, () => answer("failed"));
}

function open(thing: { kind: string; id: string }, key: string, language: string): Promise<boolean> {
  const text = wordsIn(language, "share"), close = element("button", text.close);
  close.type = "button";
  const waits = element("p", wordsIn(language, "main").opening, "muted");
  waits.setAttribute("role", "status");
  let gone: (() => void) | undefined;
  return openWindow({ asked: true, language, label: text.title, name: { share: key }, first: () => close, draw: (over) => {
    const head = element("div", undefined, "manage-head"), body = element("div", undefined, "take");
    close.addEventListener("click", () => over.close(true));
    head.append(element("h2", text.title), close);
    body.append(waits);
    over.card.classList.add("manage-window");
    over.card.append(head, body);
    let stands = true;
    over.card.addEventListener("close", () => {
      stands = false;
      gone?.();
    });
    void Promise.all([import("react"), import("react-dom/client"), import("@leafen/shared-web/takeLink")]).then(([{ createElement }, { createRoot }, { TakeLink }]) => {
      if (!stands) return;
      const root = createRoot(body);
      gone = () => root.unmount();
      root.render(createElement(TakeLink, { things: [thing], language }));
    }, () => { waits.textContent = text.failed; });
  } });
}
