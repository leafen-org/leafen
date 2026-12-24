// A tab of the Leafen app's window not looked at for long rests: its page is
// let go to spare the computer's memory, and opens again at its address as it
// is pressed. The window asks the page first, and the page answers whether it
// may go with nothing asked of the person, and with what it needs to come
// back where they were reading. A page that doesn't answer, or still holds
// something of theirs, is left as it is.
//
// The window asks with the event TAB_RESTS_EVENT, whose detail is the ask's
// number; the page writes its answer on its root element (TAB_REST_MARK), as
// it does its state (tabState.ts). What it kept comes back as a page loaded
// again finds it: in the new page's session storage, with the history's state,
// both put there before any of the page's code runs. So a part of a page that
// already comes back where it was through a reload needs nothing more.
//
// A page let go so wasn't left: its tab is there still. What a page does as
// it is left for good — a file made new and never written in goes with it —
// it doesn't then (tabStays).
import { toldTab } from "./tabState";

export const TAB_RESTS_EVENT = "leafen:tab-rests";
export const TAB_REST_MARK = "data-leafen-tab-rest";
/**
 * Asked before the person closes the tab: the page answers at the same place whether closing it loses nothing of theirs —
 * what the server hasn't and this device can't keep. One still finding out says so first (`may: null`).
 */
export const TAB_CLOSES_EVENT = "leafen:tab-closes";

/** What comes back with the tab: the history's state, and what is put in the page's session storage by name. */
export type TabSeen = { state: unknown; kept: Record<string, string> };
/** `sent`: the server has all that was changed here, though the page may not rest: opened in a browser too, its place misses nothing. */
export type TabRestAnswer = { ask: number; may: boolean; sent?: boolean; seen: TabSeen | null };
type Closes = { ask: number; may: boolean | null };

type Kept = Record<string, string> | null;
type Keeps = () => Kept | Promise<Kept>;
type Holds = () => boolean | Promise<boolean>;
/** What closing would lose: nothing, something, or something on its way to where it isn't lost. */
export type Loses = boolean | "soon";
const keeping = new Set<Keeps>();
const holding = new Set<Holds>();
const losing = new Set<() => Loses | Promise<Loses>>();

// Nothing is held only once the page says so twice this far apart: what was
// just typed is on its way a moment after the key. And this is the longest
// the page waits for what it holds to be sent.
const LOOK_AGAIN_MS = 250;
const LONGEST_MS = 5_000;
// How long nobody uses a page before it opens again by itself (mayOpenAnew).
const QUIET_FOR_MS = 5_000;
// How long a tab being closed waits for what is on its way.
const CLOSES_WITHIN_MS = 2_000;
// What comes back is where the person was, not the page's work: one that keeps more than this keeps nothing.
const MOST_KEPT = 64 * 1024;

const wait = (ms: number) => new Promise<void>((done) => window.setTimeout(done, ms));

/** Has the page answer its window's asks: a page that names nothing to keep still answers. */
export function answersTabRests(): void {
  if (listening) return;
  listening = true;
  window.addEventListener(TAB_RESTS_EVENT, (event) => void answer(Number((event as CustomEvent<unknown>).detail)));
  window.addEventListener(TAB_CLOSES_EVENT, (event) => void closes(Number((event as CustomEvent<unknown>).detail)));
  window.addEventListener("beforeinput", (event) => {
    const field = event.target;
    if (wordsField(field) && !typedIn.has(field)) typedIn.set(field, field.value);
  }, { capture: true });
}
let listening = false;

/**
 * Says that this page stays in its tab, whatever it holds: an installed app's screen may show what it keeps nowhere else,
 * and nothing tells this page so. It answers the window all the same, which asks before it opens the place on the web too.
 */
export function neverRests(): void {
  rests = false;
  answersTabRests();
}
let rests = true;

// Said by the app as it has the page go (desktop window_tab_leaves.go, app_leave.go).
let staying = false;
if (typeof window !== "undefined") {
  window.addEventListener("leafen:app-closes-page", (event) => {
    const how = event instanceof CustomEvent ? (event.detail as unknown) : null;
    staying = how === "tab-stays" || how === "reload";
  }, { capture: true });
}

/** Whether the page going now comes back in its tab: it rests, the app ends and opens its tabs again, or the app loads it again. */
export const tabStays = (): boolean => staying;

// The fields the person typed in here, each with what it held before. Words
// still in one — a comment not sent, a form half filled in — are on no server
// and go with the page, whatever app's they are; an app that keeps or sends
// them itself empties the field or takes it away. A line outside any window
// or form — a bar's size — shows what was done already, words looked for
// with anywhere — a search box, one that offers its finds as they are typed,
// in a form or a window too — are no work of the person's, and one too small
// to see is an editor's own, for the keys.
const typedIn = new Map<HTMLInputElement | HTMLTextAreaElement, string>();
const SEEN_PX = 10;
const LOOKED_FOR = "[type='search'], [role='searchbox'], [role='combobox']";

function wordsField(field: EventTarget | null): field is HTMLInputElement | HTMLTextAreaElement {
  if (field instanceof HTMLTextAreaElement) return field.offsetWidth >= SEEN_PX && field.offsetHeight >= SEEN_PX;
  return field instanceof HTMLInputElement && !field.matches(LOOKED_FOR)
    && field.closest("[role='dialog'], [role='alertdialog'], dialog, form") !== null;
}

function writing(): boolean {
  for (const [field, before] of typedIn) {
    if (!field.isConnected) typedIn.delete(field);
    else if (field.value.trim() && field.value !== before) return true;
  }
  return false;
}

/** Names what this part of the page keeps for the tab's coming back, by the session storage names it reads as the page loads. */
export function onTabRests(keeps: Keeps): () => void {
  answersTabRests();
  keeping.add(keeps);
  return () => void keeping.delete(keeps);
}

/** Says whether this part of the page holds something of the person's that the server doesn't have yet. */
export function holdsTab(holds: Holds): () => void {
  answersTabRests();
  holding.add(holds);
  return () => void holding.delete(holds);
}

/**
 * Says what closing the tab would lose of this part of the page: only what the server doesn't have and this device can't
 * keep either — the person is asked over it before the tab closes. Words half written in a field are seen without it.
 */
export function losesTab(loses: () => Loses | Promise<Loses>): () => void {
  answersTabRests();
  losing.add(loses);
  return () => void losing.delete(loses);
}

async function lost(): Promise<Loses> {
  if (writing()) return true;
  const all = await Promise.all([...losing].map(async (one) => one()));
  return all.includes(true) || (all.includes("soon") && "soon");
}

async function closes(ask: number): Promise<void> {
  const until = performance.now() + CLOSES_WITHIN_MS;
  const look = () => Promise.race([lost().catch((): Loses => false), wait(Math.max(LOOK_AGAIN_MS, until - performance.now())).then((): Loses => "soon")]);
  for (let said = false; ; said = true) {
    const first = said ? null : wait(LOOK_AGAIN_MS).then(() => null);
    const looking = look();
    let now = first ? await Promise.race([looking, first]) : await looking;
    if (now === null) {
      say({ ask, may: null });
      now = await looking;
    }
    if (now !== "soon" || performance.now() >= until) return say({ ask, may: now === false });
    if (!said) say({ ask, may: null });
    await wait(LOOK_AGAIN_MS);
  }
}

// Whether something on the page would ask a browser closing it to stay — its beforeunload — or holds something unsent, or,
// where the page is to go (`goes`), words half written.
async function held(goes: boolean): Promise<boolean> {
  const asked = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(asked);
  if (asked.defaultPrevented || (goes && writing())) return true;
  const all = await Promise.all([...holding].map(async (one) => one()));
  return all.some(Boolean);
}

// Whether the page holds nothing of the person's: a call and words half written too, where it is to go.
async function quiet(goes = true): Promise<boolean> {
  const began = performance.now();
  for (let clear = 0; clear < 2;) {
    const { callSince, uploading } = toldTab();
    const left = LONGEST_MS - (performance.now() - began);
    if ((goes && callSince) || uploading || left <= 0) return false;
    // A part still finding out — the server it asks doesn't answer — holds the page.
    clear = (await Promise.race([held(goes), wait(left).then(() => true)])) || toldTab().saving ? 0 : clear + 1;
    if (clear < 2) await wait(LOOK_AGAIN_MS);
  }
  return true;
}

/**
 * Whether the page may be opened again now by itself, taking nothing from the person: it holds nothing the server
 * doesn't have, asked as a tab about to rest is, and nothing was pressed or moved over meanwhile.
 */
export async function mayOpenAnew(): Promise<boolean> {
  let used = false;
  const use = () => (used = true), uses = ["pointerdown", "pointermove", "wheel", "keydown"];
  for (const type of uses) window.addEventListener(type, use, { capture: true, passive: true });
  await wait(QUIET_FOR_MS);
  const may = !used && await quiet().catch(() => false);
  for (const type of uses) window.removeEventListener(type, use, { capture: true });
  return may && !used;
}

async function answer(ask: number): Promise<void> {
  // A page shown again meanwhile, or pressed, is being used: it doesn't rest.
  let used = false;
  const use = () => (used = true);
  for (const type of ["pointerdown", "keydown"]) window.addEventListener(type, use, { capture: true, once: true });
  // Letting go of a field saves it, as leaving it does.
  const field = document.activeElement;
  if (field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement) field.blur();
  const [may, sent] = await Promise.all([rests && quiet().catch(() => false), quiet(false).catch(() => false)]);
  const seen = may && !used ? await seenNow() : null;
  for (const type of ["pointerdown", "keydown"]) window.removeEventListener(type, use, { capture: true });
  say({ ask, may: may && !used, sent, seen: used ? null : seen });
}

async function seenNow(): Promise<TabSeen | null> {
  const kept: Record<string, string> = {};
  for (const keeps of keeping) {
    try {
      Object.assign(kept, (await keeps()) ?? {});
    } catch {
      // That part comes back as a page just opened has it.
    }
  }
  const seen = { state: window.history.state as unknown, kept };
  try {
    return JSON.stringify(seen).length > MOST_KEPT ? null : seen;
  } catch {
    return null;
  }
}

const say = (said: TabRestAnswer | Closes) => document.documentElement.setAttribute(TAB_REST_MARK, JSON.stringify(said));

/** Reads an answer to an ask; null for none, or one to another ask. */
export function readTabRest(mark: string | null | undefined, ask: number): TabRestAnswer | null {
  try {
    const said = JSON.parse(mark ?? "null") as TabRestAnswer | null;
    return said && said.ask === ask && typeof said.may === "boolean" ? said : null;
  } catch {
    return null;
  }
}

/**
 * The script that gives a page opened again what it kept, which the window runs before any of the page's own code, once
 * and only on the server it was kept on: a page the tab goes on to later, or one its address now leads to elsewhere, is
 * another's.
 */
export function comesBackScript(seen: TabSeen, origin: string): string {
  return `(()=>{try{if(window.top!==window||location.origin!==${JSON.stringify(origin)})return;const seen=${JSON.stringify(seen).replace(/</gu, "\\u003c").replace(/\u2028/gu, "\\u2028").replace(/\u2029/gu, "\\u2029")};`
    + "for(const name in seen.kept)sessionStorage.setItem(name,seen.kept[name]);history.replaceState(seen.state,\"\")}catch{}})()";
}

/** Takes what was kept under a name, once. */
export function takeTabSeen<T>(name: string): T | null {
  try {
    const kept = window.sessionStorage.getItem(name);
    if (kept === null) return null;
    window.sessionStorage.removeItem(name);
    return JSON.parse(kept) as T;
  } catch {
    return null;
  }
}
