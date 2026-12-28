// What a page tells the tab it is in, in the Leafen app's window, which shows
// every app's tabs in one row: how much is unread, that it is still saving,
// the call it is in, what closing it would cut off, and whether its place is
// one to have open once. A tab knows an app by nothing else but its address,
// its name (the page's title) and its icon, so every app — the pages, a
// service, one to come — says these the one way.
//
// The page writes it on its root element, where the window reads it as the
// page comes and each time it changes. It only says: nothing comes back by
// it, and no page reaches the tabs, another tab or the app's own commands
// through it. An installed app's frame has a document of its own, whose
// root the window doesn't read.

/** What a tab is asked about before it closes: a call it would end, files still going up. */
export type TabAsks = "call" | "upload";

export type TabState = {
  /** How many are unread; 0 for none. */
  unread: number;
  /** Whether what the person changed is still on its way to the server. */
  saving: boolean;
  /** When the call the page is in began, by this computer's clock (ms); 0 for none. */
  callSince: number;
  /** Whether files are going up, which closing would cut off. */
  uploading: boolean;
  /** Whether the place is worked on in one tab at a time: a second one could only look on, so none is offered. */
  single: boolean;
  /** The account one of the app's own pages shows, which the person may change in it; "" where the page says none. The window hears it of those pages alone. */
  user: string;
  /** The server that page is on, by its profile in the app, and the workspace it shows; "" where the page says none. */
  server: string;
  workspace: string;
};

export const TAB_STATE_MARK = "data-leafen-tab";

export const NO_TAB_STATE: TabState = { unread: 0, saving: false, callSince: 0, uploading: false, single: false, user: "", server: "", workspace: "" };

const text = (value: unknown) => (typeof value === "string" ? value : "");
const count = (value: unknown) => (typeof value === "number" && Number.isFinite(value) && value > 0 ? Math.floor(value) : 0);

/** What a page's mark says; a mark nobody wrote, or one that isn't ours, says nothing. */
export function readTabState(mark: string | null | undefined): TabState {
  if (!mark) return NO_TAB_STATE;
  try {
    const said = JSON.parse(mark) as Partial<Record<keyof TabState, unknown>> | null;
    if (!said || typeof said !== "object") return NO_TAB_STATE;
    return {
      unread: count(said.unread), saving: said.saving === true, callSince: count(said.callSince),
      uploading: said.uploading === true, single: said.single === true, user: text(said.user),
      server: text(said.server), workspace: text(said.workspace),
    };
  } catch {
    return NO_TAB_STATE;
  }
}

/** What to ask before a tab closes, if anything: a call first, as it ends for others too. */
export function asksBeforeClosing(state: TabState): TabAsks | null {
  if (state.callSince > 0) return "call";
  return state.uploading ? "upload" : null;
}

let told: TabState = NO_TAB_STATE;

/** What the page last told its tab. */
export const toldTab = (): TabState => told;

/** Tells the tab what changed; what isn't named stays as it was told. */
export function tellTab(changed: Partial<TabState>): void {
  const next = { ...told, ...changed };
  if ((Object.keys(next) as (keyof TabState)[]).every((key) => next[key] === told[key])) return;
  told = next;
  document.documentElement.setAttribute(TAB_STATE_MARK, JSON.stringify(next));
}
