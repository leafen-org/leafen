// What a move asks of the start it leads to: the workspace to open — an
// invitation just taken, another account's or server's workspace chosen in
// the workspace menu — or the new workspace window.
//
// An ask is the tab's own, kept in its session storage through the load that
// comes: another tab of the app has a place of its own. Kept for all of
// them, whichever read its list first took it, and a workspace's invitation
// opened beside another tab moved that tab's sidebar into the workspace,
// over the page it had open.
//
// It is one start's: the page that asks is leaving and takes nothing it
// asked for itself, whatever it still draws or reads before it goes. The
// start that comes takes it with the first list it opens on
// (useAuthenticatedBootstrap.ts).

const OPEN_WORKSPACE_KEY = "leafen:v2:open-workspace";
const CREATE_WORKSPACE_KEY = "leafen:v2:create-workspace";
const MAX_TEXT = 200;

/** Which start an ask is for: the one a load from here leads to, or this page's own, still to come. */
export type AskedStart = "next" | "here";

// Whether this page asked for the start after it.
let leaving = false;

function keep(key: string, value: string, start: AskedStart): void {
  leaving = start === "next";
  try {
    window.sessionStorage.setItem(key, value);
  } catch {
    // The start opens where it would.
  }
}

function kept(key: string): string {
  if (leaving || typeof window === "undefined") return "";
  try {
    return window.sessionStorage.getItem(key) ?? "";
  } catch {
    return "";
  }
}

function settle(key: string): void {
  if (leaving) return;
  try {
    window.sessionStorage.removeItem(key);
  } catch {
    // Nothing was kept.
  }
}

/** Asks the start to open a workspace, which its list may not hold yet. */
export function requestWorkspaceOpen(workspaceId: string, start: AskedStart = "next"): void {
  if (workspaceId) keep(OPEN_WORKSPACE_KEY, workspaceId.slice(0, MAX_TEXT), start);
}

/** The workspace this page's start is asked to open, or "". */
export function workspaceOpenAsked(): string {
  return kept(OPEN_WORKSPACE_KEY);
}

/** The start opened it, or goes on without it. */
export function settleWorkspaceOpenAsk(): void {
  settle(OPEN_WORKSPACE_KEY);
}

/** Another account's "+ New workspace": its page opens the new workspace window as it starts. */
export function requestWorkspaceCreate(start: AskedStart = "next"): void {
  keep(CREATE_WORKSPACE_KEY, "1", start);
}

/** Whether the new workspace window is asked for, still waiting for the start that takes it. */
export function workspaceCreateAsked(): boolean {
  return kept(CREATE_WORKSPACE_KEY) === "1";
}

/** Whether it is asked for, once. */
export function takeWorkspaceCreateRequest(): boolean {
  const asked = workspaceCreateAsked();
  settle(CREATE_WORKSPACE_KEY);
  return asked;
}
