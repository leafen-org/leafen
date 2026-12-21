// An app's screen in its sandboxed frame with no origin, and the only
// channel it has (platform-web/src/main.ts lists the messages). Its page
// and each place it has in Leafen's pages draw it here.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { frameReveal } from "@leafen/shared-web/frameReveal";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import type { Ask } from "./asks";
import { askCredential } from "./credentials";
import { followInstalled } from "./newVersion";
import { pagesPageID } from "./pagesWords";
import { refusal } from "./refusals";
import { readScreenWords } from "./screenWords";
import { keepScreenWhole, type ScreenFiles } from "./whole";

export type Screen = {
  frame: HTMLIFrameElement;
  /** Says something to the app's screen. */
  say: (message: object) => void;
};

export type ScreenOptions = {
  slug: string;
  name: string;
  /** The address the screen opens at for this person. */
  address: string;
  /** The app's files as its address gives them, with their sizes. */
  files: ScreenFiles;
  session: Session;
  /** The browser's features the app declared, which its frame lets it ask for. */
  device?: string[];
  /** Where in a page its actions are run from, for the worker to be told. */
  from?: () => Record<string, string>;
  /** What the screen is told of where it is, as it asks and as that changes. */
  context: () => object | undefined;
  /** What an action left waiting for the person. */
  asks: (asks: Ask[]) => void;
  /** Opens a page of Leafen's the person pressed in the screen. */
  open: (path: string) => void;
  /** What else the place it is in takes from it; false for what it doesn't. */
  takes?: (message: { leafen: string } & Record<string, unknown>) => boolean;
  /** The package the screen is drawn from (its digest), followed while it stands (newVersion.ts). */
  installed: string | undefined;
  /** Says over the screen that another package of the app was installed since. */
  newer: () => void;
  /** The line that says the app opens, kept in the screen's place till it is drawn; a place in a page has the page's own. */
  opening?: HTMLElement;
  /** Told once the screen is drawn, unseen till then: a block's place tells its page. */
  shown?: () => void;
};

/** The language the page reads, which its screen is told refusals in (refusals.ts). */
const spoken = () => document.documentElement.lang || "en";

/** The most a screen that never finishes loading, or waits for an answer that never comes, stays unseen: what it has by then is shown. */
const openingMost = 10_000;

/** Draws an app's screen in place and listens to it. */
export function drawScreen(place: HTMLElement, options: ScreenOptions): Screen {
  const address = serverPath(options.address);
  // Set before the frame goes anywhere: it stays within the app's own files.
  keepFrameTo(new URL(".", new URL(address, window.location.href)).href);
  const frame = document.createElement("iframe");
  frame.setAttribute("sandbox", "allow-scripts allow-forms");
  frame.setAttribute("referrerpolicy", "no-referrer");
  // The browser's features the app declared (its manifest's device), and none else.
  frame.setAttribute("allow", (options.device ?? []).filter((each) => /^[a-z-]+$/u.test(each)).join("; "));
  frame.title = options.name;
  frame.src = address;
  const { opening, shown } = options;
  const reveal = (opening || shown) && frameReveal(() => {
    frame.classList.remove("unseen");
    opening?.remove();
    shown?.();
  }, openingMost);
  if (reveal) {
    frame.classList.add("unseen");
    frame.addEventListener("load", reveal.loaded);
  }
  // The asks for its words not answered yet: it may have nothing to say before. And those for anything else.
  const wordsAsked = new Set<unknown>(), othersAsked = new Set<unknown>();
  const say = (message: object) => {
    frame.contentWindow?.postMessage(message, "*");
    const { leafen, id } = message as { leafen?: unknown; id?: unknown };
    if (leafen !== "result") return;
    if (wordsAsked.delete(id)) reveal?.answered();
    else if (othersAsked.delete(id)) reveal?.came();
  };
  window.addEventListener("message", (event) => {
    // A frame with no origin posts as "null"; only the app's own frame is heard.
    if (event.source !== frame.contentWindow || event.origin !== "null") return;
    const message = event.data as { leafen: string; id?: unknown; action?: unknown; input?: unknown };
    if (typeof message !== "object" || message === null || typeof message.leafen !== "string") return;
    if (message.leafen === "hello") {
      const context = options.context();
      reveal?.opened();
      if (context) say({ leafen: "context", ...context });
      if (context) reveal?.ready();
      return;
    }
    // Leafen's own script in its page tells that something of it is drawn (internal/appframe/drawn.go).
    if (message.leafen === "draws") return reveal?.draws();
    if (message.leafen === "drawn") return reveal?.drawn();
    if (typeof message.id === "number" && message.leafen !== "words" && !othersAsked.has(message.id)) {
      othersAsked.add(message.id);
      reveal?.waits();
    }
    if (message.leafen === "action" && typeof message.id === "number" && typeof message.action === "string") {
      void carry(say, message.id, message.action, message.input, options);
      return;
    }
    if (message.leafen === "open") {
      const path = leafenPage((message as { path?: unknown }).path);
      // Only as the person pressed something there just now.
      if (path && (navigator.userActivation?.isActive ?? true)) options.open(path);
      return;
    }
    // A credential is asked for only as the person pressed something there just now.
    if (message.leafen === "credential" && typeof message.id === "number") {
      const { id, key } = message as { id: number; key?: unknown };
      const reply = (given: boolean) => say({ leafen: "result", id, ok: true, given });
      if (typeof key !== "string" || !(navigator.userActivation?.isActive ?? true)) reply(false);
      else void askCredential({ slug: options.slug, name: options.name }, key, options.session, document.documentElement.lang || "en").then(reply, () => reply(false));
      return;
    }
    if (message.leafen === "oauth" && typeof message.id === "number") {
      const { id, key } = message as { id: number; key?: unknown };
      if (typeof key !== "string" || !(navigator.userActivation?.isActive ?? true)) say({ leafen: "result", id, ok: false, ...refusal(spoken(), "oauth_not_pressed") });
      else void startLogin(options, key, id, say);
      return;
    }
    if (message.leafen === "room" && typeof message.id === "number") {
      const { id, room } = message as { id: number; room?: unknown };
      if (typeof room !== "string" || !/^[A-Za-z0-9_-]{1,64}$/u.test(room)) {
        say({ leafen: "result", id, ok: false, ...refusal(spoken(), "room_not_found") });
        return;
      }
      // With the ticket goes what the screen says if the room's server then
      // doesn't let its socket in, which only the screen sees (unjoined).
      void fetchSignedIn(`/a/${options.slug}/_/rooms/${room}`, { method: "POST" }, options.session)
        .then(async (response) => ({ response, body: (await response.json()) as Record<string, unknown> }))
        .then(({ response, body }) => say(response.ok ? { leafen: "result", id, ok: true, room: body, unjoined: refusal(spoken(), "room_failed") }
          : { leafen: "result", id, ok: false, ...refusal(spoken(), body.error, body.message, { otherwise: "room_failed" }) }),
        () => say({ leafen: "result", id, ok: false, ...refusal(spoken(), "room_failed") }));
      return;
    }
    if (message.leafen === "guestLink" && typeof message.id === "number") {
      const { id, room, minutes } = message as { id: number; room?: unknown; minutes?: unknown };
      void fetchSignedIn(`/a/${options.slug}/_/guests`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ room, minutes }) }, options.session)
        .then(async (response) => ({ response, body: (await response.json()) as Record<string, unknown> }))
        .then(({ response, body }) => say(response.ok ? { leafen: "result", id, ok: true, link: body }
          : { leafen: "result", id, ok: false, ...refusal(spoken(), body.error, body.message, { otherwise: "guest_failed" }) }),
        () => say({ leafen: "result", id, ok: false, ...refusal(spoken(), "guest_failed") }));
      return;
    }
    if (message.leafen === "logins" && typeof message.id === "number") {
      const id = message.id;
      void fetchSignedIn(`/a/${options.slug}/_/oauth`, {}, options.session).then((response) => response.json())
        .then((body: { logins?: unknown }) => say({ leafen: "result", id, ok: true, logins: body.logins ?? [] }), () => say({ leafen: "result", id, ok: false, ...refusal(spoken(), "unreachable") }));
      return;
    }
    // The screen's words, in its person's language or the one it names: its frame can't read its own files.
    if (message.leafen === "words" && typeof message.id === "number") {
      const id = message.id, asked = (message as { language?: unknown }).language;
      wordsAsked.add(id);
      reveal?.asked();
      const told = (options.context() as { language?: unknown } | undefined)?.language;
      const language = typeof asked === "string" ? asked : typeof told === "string" ? told : document.documentElement.lang || "en";
      void readScreenWords(options.files.folder, language, (file) => Object.hasOwn(options.files.sizes, file))
        .then((words) => say({ leafen: "result", id, ...words }));
      return;
    }
    // A file of the person's, read as the app acting as them: the screen reaches nothing of Leafen's itself.
    if (message.leafen === "file" && typeof message.id === "number") {
      void readFile(options, message as { id: number; file?: unknown; width?: unknown; poster?: unknown }, say);
      return;
    }
    if (message.leafen === "save") {
      const { name, text } = message as { name?: unknown; text?: unknown };
      if (navigator.userActivation?.isActive ?? true) saveFile(name, text);
      return;
    }
    options.takes?.(message);
  });
  keepScreenWhole(frame, options.files);
  place.replaceChildren(frame, ...(opening ? [opening] : []));
  followInstalled(options.slug, options.session, options.installed, options.newer);
  return { frame, say };
}

// saveFile has the person's browser keep a file the app wrote, which its
// sealed frame can't do: plain text of a kind that runs nothing, by a name
// with no folder in it.
function saveFile(name: unknown, text: unknown): void {
  const most = 20 * 1024 * 1024;
  if (typeof name !== "string" || typeof text !== "string" || text.length > most || !/^[^\\/:*?"<>|\p{Cc}\p{Cf}]{1,120}\.(csv|tsv|txt|md|json|ics)$/u.test(name) || name.startsWith(".")) return;
  const address = URL.createObjectURL(new Blob([text], { type: "text/plain;charset=utf-8" }));
  const link = document.createElement("a");
  link.href = address;
  link.download = name;
  link.click();
  setTimeout(() => URL.revokeObjectURL(address), 60_000);
}

// leafenPage is an address an app may open for its person: a page of this
// server's that shows something, never one that answers a program or does
// something as it opens, and never another server's. A page is at /p/<ID>,
// or at /pages/<ID> as Leafen's API and agents now give its address — only a
// page's own there, never one of the pages' words (pagesWords.ts). The
// address is judged as the browser reads it too, so "/p/../v1" is no page.
const shown = /^\/(p|pages|drive|messenger|office|a)\//u;
export function leafenPage(path: unknown): string {
  if (typeof path !== "string" || !shown.test(path) || path.includes("\\") || path.includes("//") || path.length > 2000) return "";
  const address = new URL(path, window.location.origin);
  const tidy = address.pathname;
  const program = /^\/(drive\/(v\d|admin|activity|import|dav)|messenger\/(api|upload|files)|a\/[^/]*\/_)(\/|$)/u.test(tidy);
  const page = !tidy.startsWith("/pages/") || pagesPageID(tidy.slice("/pages/".length));
  return address.origin === window.location.origin && shown.test(tidy) && !program && page ? tidy + address.search + address.hash : "";
}

// keepFrameTo narrows where the page's frames may go to one folder: the
// app's files, at the address this person opens them by. A policy added to
// the page holds beside those it has.
function keepFrameTo(folder: string): void {
  const policy = document.createElement("meta");
  policy.httpEquiv = "Content-Security-Policy";
  policy.content = `frame-src ${folder}`;
  document.head.append(policy);
}

// carry runs an action for the screen and gives it the answer.
async function carry(say: Screen["say"], id: number, action: string, input: unknown, options: ScreenOptions): Promise<void> {
  const reply = (value: object) => say({ leafen: "result", id, ...value });
  if (!/^[a-z][a-z0-9_]{0,39}$/u.test(action)) {
    reply({ ok: false, ...refusal(spoken(), "action_not_found") });
    return;
  }
  const from = new URLSearchParams(options.from?.() ?? {}).toString();
  try {
    const response = await fetchSignedIn(`/a/${options.slug}/_/actions/${action}${from ? `?${from}` : ""}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input ?? null),
    }, options.session);
    const body = (await response.json()) as { ok: boolean; output?: unknown; error?: string; message?: string; asks?: Ask[] };
    reply(body.ok ? { ok: true, output: body.output } : { ok: false, ...refusal(spoken(), body.error, body.message) });
    if (body.asks?.length) options.asks(body.asks);
  } catch {
    reply({ ok: false, ...refusal(spoken(), "unreachable") });
  }
}

// readFile reads a file's bytes as the app acting as its person
// (GET /a/<slug>/_/files/{id}) and gives the screen them whole, to show by
// an address of its own (blob:): a picture at one of the widths the pages
// keep a smaller copy at (512, 1024, 2048), or a film's still.
async function readFile(options: ScreenOptions, asked: { id: number; file?: unknown; width?: unknown; poster?: unknown }, say: Screen["say"]): Promise<void> {
  const reply = (value: object) => say({ leafen: "result", id: asked.id, ...value });
  if (typeof asked.file !== "string" || !/^[A-Za-z0-9_-]{1,64}$/u.test(asked.file)) {
    reply({ ok: false, ...refusal(spoken(), "file_not_found") });
    return;
  }
  const query = new URLSearchParams();
  if (asked.width === 512 || asked.width === 1024 || asked.width === 2048) query.set("w", String(asked.width));
  if (asked.poster === true) query.set("poster", "1");
  const search = query.toString();
  try {
    const response = await fetchSignedIn(`/a/${options.slug}/_/files/${asked.file}${search ? `?${search}` : ""}`, {}, options.session);
    if (!response.ok) {
      // The platform's refusal ({error, message}) or the pages' ({error: {code, message}}).
      const body = (await response.json().catch(() => ({}))) as { error?: string | { code?: string; message?: string }; message?: string };
      const said = typeof body.error === "object" ? body.error : { code: body.error, message: body.message };
      reply({ ok: false, ...refusal(spoken(), said?.code, said?.message, { otherwise: "file_unread" }), status: response.status });
      return;
    }
    reply({ ok: true, blob: await response.blob() });
  } catch {
    reply({ ok: false, ...refusal(spoken(), "unreachable") });
  }
}

// startLogin opens the provider's login page for one of the app's outside
// logins: in place of the app's page, or in a new tab from a place in a
// page, which a page's frame can't leave.
async function startLogin(options: ScreenOptions, key: string, id: number, say: Screen["say"]): Promise<void> {
  const opened = window.top === window ? null : window.open("about:blank", "_blank");
  // The provider's page gets no hold on Leafen's.
  if (opened) opened.opener = null;
  try {
    const response = await fetchSignedIn(`/a/${options.slug}/_/oauth/${encodeURIComponent(key)}`, { method: "POST" }, options.session);
    const body = (await response.json()) as { authorizeUrl?: string; error?: string; message?: string };
    if (!response.ok || !body.authorizeUrl || !/^https:\/\//u.test(body.authorizeUrl)) {
      opened?.close();
      say({ leafen: "result", id, ok: false, ...refusal(spoken(), response.ok ? "oauth_failed" : body.error, body.message, { otherwise: "oauth_failed" }) });
      return;
    }
    say({ leafen: "result", id, ok: true });
    if (opened) opened.location.href = body.authorizeUrl;
    else window.location.assign(body.authorizeUrl);
  } catch {
    opened?.close();
    say({ leafen: "result", id, ok: false, ...refusal(spoken(), "oauth_failed") });
  }
}
