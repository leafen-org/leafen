// The tab shows one of the server's screens at a time — the pages, the
// service chooser at the root, the server's page, the account's page — and
// moving to another takes the one shown down with what it holds: a file's
// window whose app has changes not saved yet, a settings section's changes.
// Moving within a screen keeps them (a file's window stays over the pages
// while their address changes), but for what goes with the page it is on — a
// page plugin's screen, block or side panel (leaves) —, so only a move that
// takes something down asks first, as closing each of them does: a link's
// (lib/router.ts navigate) and the browser's back and forward
// (followHistoryMove), which the signed-in session tells apart
// (components/auth/AuthenticatedSession.tsx). Kept, the screen stays as it
// was; let go, they go with it.

/** Something a screen holds that is lost when another screen takes its place. */
export type ScreenLeaveAsk = {
  /** Whether it holds something unsaved now. */
  holds(): boolean;
  /** Asks the person, its own way; true when they let it go. */
  ask(): Promise<boolean>;
  /** Whether a move within the screen takes it down too, as another page does a page plugin's own screen. */
  leaves?(from: string, to: string): boolean;
};

const asks = new Set<ScreenLeaveAsk>();

/** Asks before the screen holding it goes; returns its removal. */
export function askBeforeScreenGoes(ask: ScreenLeaveAsk): () => void {
  asks.add(ask);
  return () => { asks.delete(ask); };
}

/**
 * Whether what those asking hold may go: null at once when none of them
 * holds anything unsaved, else the person's answer, each asking in turn until
 * one is kept.
 */
function mayGo(leaving: readonly ScreenLeaveAsk[]): Promise<boolean> | null {
  const holding = leaving.filter((ask) => ask.holds());
  if (!holding.length) return null;
  return (async () => {
    for (const ask of holding) if (!await ask.ask()) return false;
    return true;
  })().catch(() => false);
}

// Whether a move from one address to another shows another screen, as the signed-in session says.
let leavesScreen: ((from: string, to: string) => boolean) | null = null;
// The move the person let go, which then goes without asking again.
let passing: string | null = null;
// The question being asked: a move meanwhile to another screen is dropped.
let asking: Promise<boolean> | null = null;

/** Sets which moves show another screen; returns its removal. */
export function askBeforeLeavingScreens(leaves: (from: string, to: string) => boolean): () => void {
  leavesScreen = leaves;
  return () => { if (leavesScreen === leaves) leavesScreen = null; };
}

/** What a move from one address of this tab to another waits for: null to go at once, else whether it may. */
export function moveWaitsFor(from: string, to: string): Promise<boolean> | null {
  const passed = passing === to;
  passing = null;
  if (passed || from === to) return null;
  const screen = Boolean(leavesScreen?.(from, to));
  const leaving = [...asks].filter((ask) => screen || ask.leaves?.(from, to));
  if (!leaving.length) return null;
  if (asking) return asking.then(() => false);
  const asked = mayGo(leaving);
  if (!asked) return null;
  asking = asked;
  void asked.then((go) => {
    if (asking === asked) asking = null;
    if (go) passing = to;
  });
  return asked;
}

/** Goes to an address once what a move there would take down may go: for a way that draws the place before the router moves. */
export function whenMayLeaveFor(to: string, go: () => void): void {
  const waits = moveWaitsFor(addressNow(), to);
  if (waits) void waits.then((may) => { if (may) go(); });
  else go();
}

const addressNow = () => `${window.location.pathname}${window.location.search}${window.location.hash}`;
// The step the tab shows as the router last followed it, with its history
// state — the marks lib/historyStep.ts and lib/historyReach.ts give a step as
// it is made, after the move is heard, hence a moment later.
const routed = { address: "/", state: null as unknown };
const noteRouted = () => {
  routed.address = addressNow();
  queueMicrotask(() => { routed.state = window.history.state; });
};

/**
 * Gives the step the tab shows another address, in place and quietly — the
 * screen on it is the same and no route changed (an old address taken on to
 * the app's, a comment named or let go): the step a question brings back
 * (historyMoveHeld) has the address it has now.
 */
export function replaceShownAddress(address: string): void {
  window.history.replaceState(window.history.state, "", address);
  noteRouted();
}
if (typeof window !== "undefined") {
  routed.address = addressNow();
  routed.state = window.history.state;
  // lib/router.ts ROUTE_CHANGE_EVENT, named here as that module reads this one.
  window.addEventListener("leafen:routechange", noteRouted);
}

/**
 * Whether the browser's back or forward, just made, waits for the person
 * (the router's way with them): the step left comes back in place, so the
 * screen stays as it was while asked, and once the person lets it go the
 * history goes back to the step reached.
 */
export function historyMoveHeld(): boolean {
  const to = addressNow();
  const waits = moveWaitsFor(routed.address, to);
  if (!waits) {
    noteRouted();
    return false;
  }
  window.history.pushState(routed.state, "", routed.address);
  void waits.then((go) => { if (go) window.history.back(); });
  return true;
}
