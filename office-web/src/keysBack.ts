// Where the keys are while something is over the page, and after it goes. A window has them while it is
// up — whatever asks for them behind it, an engine starting under the editors' introduction, say — and
// Tab goes round in it. Once what had them goes — a window, a menu, the version history, one of the
// drive's windows, the name written at the head, the cover over an editor while its file opens — the
// next key is an editor's document's again, wherever the press that opened it was, but where a pane
// beside it still asks something; on a home it is the button's that opened it. One place for every one the office has or gets: each only takes the keys as
// it comes (autoFocus), and one that gives them back itself is left to.

/** The windows: nothing behind one is used. A still copy playing its way out (motion.ts) is none, nor a drive's frame while the page is dimmed for its dialog to come (DriveDialog.tsx). */
const windows = ".scrim:not(.leaving), .versions-page, .drive-wait, .drive-frame:not([hidden]):not([data-waiting])";
/** What else comes over the page and goes. */
const small = ".menu, .menu-lines, .emoji-window, .split-box, .account-card, .status-card, .outside-said";
/** The cover over an editor while its file opens, under which the document may be hidden yet, as the spreadsheet's is when it was drawn first. */
const cover = ".office-opening";
const takesKeys = "input:not(:disabled), button:not(:disabled), select:not(:disabled), textarea:not(:disabled), a[href], [tabindex]";

// What had the keys last; the last of it that wasn't over the page; and what in a window had them.
let now: HTMLElement | null = null;
let last: HTMLElement | null = null;
const inWindow = new WeakMap<HTMLElement, HTMLElement>();

const windowNow = () => [...document.querySelectorAll<HTMLElement>(windows)].at(-1);
/** Whether a window is over the page: it has the keys. */
export const windowOver = () => Boolean(windowNow());
const there = (one: HTMLElement | null | undefined) => (one?.isConnected && one.checkVisibility() ? one : null);
function give(to: HTMLElement | null | undefined): void {
  to?.focus({ preventScroll: true });
  // The Hangul studio's frame given the keys leaves them on its page: its bridge puts them on what it types through.
  if (to instanceof HTMLIFrameElement && to.matches(".studio")) to.contentWindow?.postMessage({ leafenStudio: "focus" }, "*");
}

/** What stands over an editor's document in its stage and isn't it: a document's outline beside the page (OutlinePane.tsx). */
const besideDocument = ".doc-outline, .doc-outline-open";

/** An editor's document: what its engine takes keys by — its own hidden box, else its canvas — or the Hangul studio's frame. */
function documentIn(stage: HTMLElement): HTMLElement | null {
  if (last?.isConnected && stage.contains(last) && !last.closest(besideDocument)) return last;
  return stage.querySelector<HTMLElement>(".studio-stage:not([hidden]) iframe, canvas:not([hidden])");
}

/**
 * Puts an editor aside while what it has is read another way over it — a presentation in Commenting or Viewing
 * (editorModes.tsx), a document in Viewing, its suggestions previewed (changesPreview.ts) — or takes it back: neither its canvas nor the
 * box beside it the engine types through (which has the keys while a slide's or a cell's words are edited) takes a press
 * or a key meanwhile, so the keys given back as a menu or a window goes go to neither, and the engine can't take them itself.
 */
export function editorAside(canvas: HTMLCanvasElement | null, aside: boolean): void {
  if (!canvas) return;
  canvas.inert = aside;
  for (const box of canvas.parentElement?.querySelectorAll<HTMLElement>(":scope > input") ?? []) box.inert = aside;
}

/** Gives an editor's document the keys, unless a window is over it. */
export function keysToDocument(): void {
  const stage = document.querySelector<HTMLElement>(".office-stage");
  if (stage && !windowNow()) give(documentIn(stage));
}

function giveWindow(window: HTMLElement, tab: "on" | "back" | null): void {
  if (window instanceof HTMLIFrameElement) return give(window);
  const all = [...window.querySelectorAll<HTMLElement>(takesKeys)];
  give(tab ? all.at(tab === "on" ? 0 : -1) : there(inWindow.get(window)) ?? all[0]);
}

/** One of the drive's panes beside the document that has a window of its own open — a request for approval being written —, which a window over the page goes back to. */
const paneAsking = () => [...document.querySelectorAll<HTMLIFrameElement>("iframe.drive-pane")].find((pane) => pane.contentDocument?.querySelector("[aria-modal=true]"));

/** Puts the keys where they go once something came over the page or went (`went`), or what had them did. */
function settle(went: boolean): void {
  const on = document.activeElement;
  const free = !on || on === document.body;
  const window = windowNow();
  if (window) {
    if (free || !(on === window || window.contains(on) || on.closest(small))) giveWindow(window, null);
    return;
  }
  if (!free || !(went || (now && !there(now)))) return;
  now = null;
  const asking = paneAsking();
  if (asking) give(asking);
  else if (document.querySelector(".office-stage")) keysToDocument();
  else give(there(last));
}

/** Watches the page for what comes over it and goes. */
export function watchKeys(root: HTMLElement = document.body): () => void {
  // Which way Tab was pressed, if it was what moved the keys.
  let tab: "on" | "back" | null = null;
  const pressed = (event: KeyboardEvent) => void (tab = event.key !== "Tab" ? null : event.shiftKey ? "back" : "on");
  const taken = (event: FocusEvent) => {
    const at = event.target;
    if (!(at instanceof HTMLElement)) return;
    now = at;
    const its = at.closest<HTMLElement>(windows);
    if (its) return void inWindow.set(its, at);
    if (at.closest(small)) return;
    const window = windowNow();
    if (window) giveWindow(window, tab);
    else last = at;
  };
  // A frame of the drive's says nothing here of having the keys, so one that goes is known by its going.
  const goes = (node: Node) => node instanceof HTMLElement && node.matches(`.scrim, .versions-page, .drive-wait, .drive-frame, .drive-pane, ${small}, ${cover}`) && !node.classList.contains("leaving");
  let timer = 0;
  let went = false;
  // After what opened or closed it has done its own with the keys.
  const watcher = new MutationObserver((records) => {
    went ||= records.some((record) => (record.type === "attributes" ? goes(record.target) : [...record.removedNodes].some(goes)));
    window.clearTimeout(timer);
    timer = window.setTimeout(() => (settle(went), (went = false)));
  });
  document.addEventListener("keydown", pressed, true);
  document.addEventListener("focusin", taken);
  // One of the drive's windows is kept, out of sight, until its notice goes.
  watcher.observe(root, { childList: true, subtree: true, attributes: true, attributeFilter: ["hidden"] });
  return () => {
    document.removeEventListener("keydown", pressed, true);
    document.removeEventListener("focusin", taken);
    window.clearTimeout(timer);
    watcher.disconnect();
  };
}
