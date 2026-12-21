// A guest's page: someone with no account opens an app's room by a link a
// person made (/a/<slug>/_/guest#<token>). The token after "#" opens a guest
// session (sent back in X-Leafen-Guest, never a cookie), and the app's screen
// is drawn in its sealed frame, told it is a guest's; it reaches the link's
// room alone — no Leafen data, actions or outside addresses.
import { element } from "./parts";
import { refusal } from "./refusals";
import { readScreenWords } from "./screenWords";
import { wordsIn, readWords } from "./words";

type Opened = { session: string; name: string; room: string; screen: string; expires: string; device?: string[] | null };

/** Whether this page is a guest's. */
export const guestPage = /^\/a\/[^/]+\/_\/guest$/u.test(window.location.pathname);

/** Opens the app for a guest. */
export async function openAsGuest(slug: string): Promise<void> {
  const language = navigator.language || "en";
  await readWords(language).catch(() => undefined);
  const text = wordsIn(language, "guest");
  const token = window.location.hash.slice(1);
  // The token leaves the address at once: nothing keeps or sends it on.
  history.replaceState(null, "", window.location.pathname);
  // Another link opened in this tab changes only what follows "#": it opens anew.
  window.addEventListener("hashchange", () => window.location.reload(), { once: true });
  const say = (line: string) => document.body.replaceChildren(element("p", line, "problem"));
  let opened: Opened;
  try {
    const response = await fetch(`/a/${slug}/_/guest/session`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ token }) });
    if (!response.ok) {
      // Too many opened from here this minute, or the server full: the link itself still stands.
      say(response.status === 429 || response.status === 503 ? text.busy : text.gone);
      return;
    }
    opened = (await response.json()) as Opened;
  } catch {
    say(text.unreachable);
    return;
  }
  document.title = opened.name;
  const frame = document.createElement("iframe");
  frame.setAttribute("sandbox", "allow-scripts allow-forms");
  frame.setAttribute("referrerpolicy", "no-referrer");
  // The browser's features the app declared, as a person's frame (screen.ts).
  frame.setAttribute("allow", (opened.device ?? []).filter((each) => /^[a-z-]+$/u.test(each)).join("; "));
  frame.title = opened.name;
  frame.src = opened.screen;
  frame.className = "guest-screen";
  const tell = (message: object) => frame.contentWindow?.postMessage(message, "*");
  window.addEventListener("message", (event) => {
    if (event.source !== frame.contentWindow || event.origin !== "null") return;
    const message = event.data as { leafen?: unknown; id?: unknown; room?: unknown };
    if (typeof message !== "object" || message === null || typeof message.leafen !== "string") return;
    if (message.leafen === "hello") {
      tell({ leafen: "context", place: "guest", guest: true, room: opened.room, language });
      return;
    }
    if (typeof message.id !== "number") return;
    const id = message.id;
    if (message.leafen === "room" && message.room === opened.room) {
      void fetch(`/a/${slug}/_/guest/room`, { method: "POST", headers: { "X-Leafen-Guest": opened.session } })
        .then(async (response) => ({ response, body: (await response.json()) as Record<string, unknown> }))
        .then(({ response, body }) => tell(response.ok ? { leafen: "result", id, ok: true, room: body, unjoined: refusal(language, "room_failed") }
          : { leafen: "result", id, ok: false, ...refusal(language, body.error, body.message, { otherwise: "room_failed" }) }),
        () => tell({ leafen: "result", id, ok: false, ...refusal(language, "room_failed") }));
      return;
    }
    // The screen's words, in the guest's browser's language or the one it names (screenWords.ts).
    if (message.leafen === "words") {
      const asked = (message as { language?: unknown }).language;
      void readScreenWords(new URL(".", new URL(opened.screen, window.location.href)).href, typeof asked === "string" ? asked : language)
        .then((words) => tell({ leafen: "result", id, ...words }));
      return;
    }
    // Anything else is a person's, never a guest's.
    tell({ leafen: "result", id, ok: false, ...refusal(language, "guest_refused") });
  });
  document.body.replaceChildren(frame);
}
