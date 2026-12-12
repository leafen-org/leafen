import { useEffect, useRef, useState } from "react";
import { openInBrowserSignedIn, openInBrowserAt } from "./desktopBrowserOpen";
import type { NativePageMutationBrowser } from "./nativePageMutationBrowser";
import { otherSessionsIn, sessionFromStored } from "./authSessionStore";
import { changeKeptSignIn } from "./keptSignIns";
import { activeProfileId, listProfiles, LOCAL_PROFILE_ID } from "./profileRegistry";
import { openAccountOnServer, openProfile } from "./profileSwitch";
import { replaceRoute } from "./router";
import { serverAway } from "./serverAnswers";
import type { Session } from "@/types";

// The first start of a version whose window no longer shows pages hands
// what the window kept open to the browser (desktop/browser_handoff.go).
// Every change the window kept unsent goes first: the window's store is the
// only place it is, and a browser can't read it. So a page of a sign-in
// whose tabs wait shows the pages as before while anything of its account
// is unsent here — in the outbox, or page text the server wasn't seen to
// take — and keeps sending it as the pages always did; once nothing is
// left, and nothing was typed for a moment, it opens that sign-in's kept
// tabs in the browser, signed in, and the window shows its start screen.
// A server away keeps them in the window until it answers again. A copy the
// server won't take as it stands — its sending let it go untaken, or its
// page is one this account no longer opens — holds nothing: it stays here,
// as a sign-out finds it, the start screen says how many did, and it is not
// opened or asked about again while it stays so. One page
// of a sign-in takes its tabs; a page whose tabs another page took goes to
// the start screen once they went. The window shows one sign-in at a time,
// so once this one's are gone it goes on to the next sign-in with tabs
// waiting, which sends and hands its own the same way, each once in the
// window's life (nextSignInWaiting). A sign-in the app no longer keeps — its
// account signed out, its server taken off — has no page to send or hand its
// tabs: they are let go, none opens, and the start screen counts them, so
// they never hold the window on its way there. The start screen says so once
// (takeNotice).

export type HandoffTab = { path: string; profile?: string; user?: string };

// The copies whose pages this account can't be asked about, as they stood
// (user, page, the copy's next sequence): not asked about again till changed.
const unaskedCopies = new Set<string>();
// How many pages' copies the hand-over left here, said once on the start screen.
const LEFT_KEY = "leafen:v2:handoff-left";
type HandoffState = { pending: boolean; tabs: HandoffTab[] | null; noticeDue: boolean; opened: number; gone?: HandoffTab[] | null };

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  const { Call } = await import("@wailsio/runtime");
  return await Call.ByName(`main.BrowserHandoff.${method}`, ...args) as T;
}

const handoff = {
  state: () => call<HandoffState>("State"),
  take: (profile: string, user: string) => call<string[] | null>("Take", profile, user),
  giveBack: (profile: string, user: string) => call<void>("GiveBack", profile, user),
  handed: (profile: string, user: string, opened: number) => call<void>("Handed", profile, user, opened),
  letGo: (profile: string, user: string) => call<number>("LetGo", profile, user),
  takeNotice: () => call<{ due: boolean; opened: number; unopened?: number }>("TakeNotice"),
};

/**
 * The hand-over's one notice, for the start screen that shows it: how many
 * tabs opened, how many didn't as their sign-in isn't kept here, and how many
 * pages' copies stayed here — or null.
 */
export async function takeHandoffNotice(): Promise<{ opened: number; unopened: number; left: number } | null> {
  const notice = await handoff.takeNotice().catch(() => null);
  if (!notice?.due) return null;
  let left = 0;
  try {
    left = Number(sessionStorage.getItem(LEFT_KEY) ?? 0) || 0;
    sessionStorage.removeItem(LEFT_KEY);
  } catch {
    left = 0;
  }
  return { opened: notice.opened, unopened: notice.unopened ?? 0, left };
}

/** Adds the pages whose copies a sign-in's hand-over left here, for the start screen's notice. */
function noteLeft(count: number) {
  if (count <= 0) return;
  try {
    sessionStorage.setItem(LEFT_KEY, String((Number(sessionStorage.getItem(LEFT_KEY) ?? 0) || 0) + count));
  } catch {
    // Not said where nothing is kept.
  }
}

/** Whether a kept tab is this sign-in's: its server profile and account, the account used last there, or any where it kept none. */
export function handedBy(tab: HandoffTab, profile: string, user: string): boolean {
  return !tab.profile || (tab.profile === profile && (!tab.user || tab.user === user));
}

/**
 * What the window keeps of the account that the server may not have and
 * may still take, which the tabs wait for — the outbox's changes, page
 * changes from before it, and page text not seen taken — and how many
 * pages' copies it won't take as they stand, which stay here (left).
 */
export async function unsentHere(session: Session, outbox: Pick<NativePageMutationBrowser<unknown>, "readPendingCount">): Promise<{ waiting: number; left: number }> {
  const kept = await outbox.readPendingCount();
  if (kept > 0) return { waiting: kept, left: 0 };
  const [{ countLegacyPageMutations }, { keepWrittenDownPageTexts }, { listYgoRecoveryLocalEdits, listYgoRecoveryUnsentPages }, { pageCopyStanding },
    { copyNotTaken }] = await Promise.all([import("./nativePageMutationLegacy"), import("./pageTextLeaving"), import("./ygoRecoveryLog"),
    import("./deviceSignOutData"), import("./keptPageTextSend")]);
  const userId = session.user.id;
  let waiting = await countLegacyPageMutations();
  let left = 0;
  // Text written down as a page went is counted with its page's copy.
  await keepWrittenDownPageTexts(userId);
  for (const page of await listYgoRecoveryUnsentPages(userId)) {
    const copy = JSON.stringify([userId, page.pageId, page.through]);
    if (copyNotTaken(userId, page.pageId, page.through) || unaskedCopies.has(copy)) {
      left += 1;
      continue;
    }
    const [edits] = await listYgoRecoveryLocalEdits(userId, { unsent: true, pageId: page.pageId });
    if (!edits || edits.updates.length === 0) continue;
    const standing = await pageCopyStanding(session, edits);
    if (standing === "unasked") {
      unaskedCopies.add(copy);
      left += 1;
    } else if (standing === "unsent") {
      waiting += 1;
    }
  }
  return { waiting, left };
}

// The sign-ins this window went on to for their tabs, each once.
const WENT_TO_KEY = "leafen:v2:handoff-went-to";

/**
 * Whether the app keeps a kept tab's sign-in: a server in its list (or its
 * own) holding a sign-in — the tab's account where it names one. Null where
 * what the app keeps there can't be read now.
 */
async function signInKept(profile: string, user: string): Promise<boolean | null> {
  if (profile !== LOCAL_PROFILE_ID && !listProfiles().some(({ id }) => id === profile)) return false;
  let now: string | undefined;
  try {
    await changeKeptSignIn(profile, (value) => {
      now = value;
      return undefined;
    });
  } catch {
    return null;
  }
  if (now === undefined) return null;
  const held = sessionFromStored(now);
  if (!held) return false;
  return !user || held.user.id === user || otherSessionsIn(held).some((other) => other.user.id === user);
}

/**
 * Goes on to the next sign-in whose kept tabs wait, other than this one: one
 * this app still keeps and the window hasn't gone to before. The tabs of one
 * it no longer keeps are let go on the way (counted on the start screen); one
 * whose keeping can't be read now is left for a later start. Says whether it
 * went — not going, the window goes on to its start screen.
 */
async function nextSignInWaiting(state: HandoffState | null, profile: string, user: string): Promise<boolean> {
  let went: string[] = [];
  try {
    went = JSON.parse(sessionStorage.getItem(WENT_TO_KEY) ?? "[]") as string[];
  } catch {
    went = [];
  }
  const asked = new Set<string>();
  for (const tab of state?.pending ? state.tabs ?? [] : []) {
    if (!tab.profile || handedBy(tab, profile, user)) continue;
    const account = tab.user ?? "";
    const signIn = `${tab.profile}\u0000${account}`;
    if (went.includes(signIn) || asked.has(signIn)) continue;
    asked.add(signIn);
    const kept = await signInKept(tab.profile, account);
    if (kept === null) continue;
    if (kept) {
      went = [...went, signIn];
      try {
        sessionStorage.setItem(WENT_TO_KEY, JSON.stringify(went));
      } catch {
        return false;
      }
      if (!account) {
        openProfile(tab.profile, "", "/");
        return true;
      }
      if (await openAccountOnServer(tab.profile, account, "", "/")) return true;
    }
    // Signed out of, or its server taken off: its tabs can't open.
    await handoff.letGo(tab.profile, account).catch(() => 0);
  }
  return false;
}

/** How long nothing is typed or pressed in the pages before their tabs go. */
const QUIET_MS = 5_000;
/** How often a sign-in whose tabs wait looks again. */
const LOOK_EVERY_MS = 5_000;
/** The tabs after the first open this far apart, so each finds the browser signed in by the first. */
const TAB_APART_MS = 1_500;

/**
 * Opens the kept tabs in the browser: the first on a device code's page,
 * which signs the browser in, and the rest at their pages once it has, which
 * follow that sign-in (the browser's pages share it).
 */
async function openTabs(session: Session, paths: readonly string[]): Promise<void> {
  const [first, ...rest] = paths;
  if (first === undefined) return;
  await openInBrowserSignedIn(session, first);
  // Opened in the browser, the first went: one of the rest that doesn't open is left, not tried again.
  for (const path of rest) {
    await new Promise((resolve) => { window.setTimeout(resolve, TAB_APART_MS); });
    await openInBrowserAt(path).catch(() => undefined);
  }
}

/**
 * What a Mac or Windows window shows for the sign-in: "checking" while the
 * hand-over is asked about, "pages" while its tabs wait for its unsent
 * changes to go, else "start" (the start screen). `ready` waits for the
 * device's lock, without which the outbox can't be read.
 */
export function useDesktopHandoff(session: Session, outbox: NativePageMutationBrowser<unknown>, enabled: boolean, ready: boolean): "checking" | "pages" | "start" {
  const [shown, setShown] = useState<"checking" | "pages" | "start">(enabled ? "checking" : "start");
  const showing = useRef(shown);
  showing.current = shown;
  useEffect(() => {
    if (!enabled || !ready) return undefined;
    let live = true;
    let timer = 0;
    const profile = activeProfileId();
    const user = session.user.id;
    // Typing or pressing in the pages holds the hand-over a moment.
    let pressedAt = 0;
    const pressed = () => { pressedAt = Date.now(); };
    document.addEventListener("keydown", pressed, true);
    document.addEventListener("pointerdown", pressed, true);
    const again = () => { if (live) timer = window.setTimeout(() => void look(), LOOK_EVERY_MS); };
    // Whether this sign-in had tabs waiting: its page then leaves the kept
    // page it showed, which went to the browser with them; else the page it
    // was asked for goes on to the start screen, which opens it in the browser.
    let waited = false;
    // The pages go to the start screen: in place where they never showed, else
    // through a fresh start of the page, which writes down what it holds as a
    // page going away does — or on to the next sign-in with tabs waiting.
    const toStart = async (state: HandoffState | null): Promise<void> => {
      if (await nextSignInWaiting(state, profile, user) || !live) return;
      if (waited) replaceRoute("/");
      if (showing.current === "pages") window.location.reload();
      else setShown("start");
    };
    const look = async (): Promise<void> => {
      const state = await handoff.state().catch(() => null);
      if (!live) return;
      const mine = state?.pending ? (state.tabs ?? []).filter((tab) => handedBy(tab, profile, user)) : [];
      if (mine.length === 0) {
        // A page starting on a tab another page just handed over leaves it: it is open in the browser already.
        if ((state?.gone ?? []).some((tab) => handedBy(tab, profile, user)
          && new URL(tab.path, window.location.href).pathname === window.location.pathname)) waited = true;
        await toStart(state);
        return;
      }
      waited = true;
      const unsent = await unsentHere(session, outbox).catch(() => ({ waiting: 1, left: 0 }));
      if (!live) return;
      if (unsent.waiting > 0 || serverAway() || Date.now() - pressedAt < QUIET_MS) {
        setShown("pages");
        again();
        return;
      }
      const paths = await handoff.take(profile, user).catch(() => null);
      if (!live) return;
      // Another page of the sign-in has them: the pages stay till they went.
      if (!paths?.length) {
        if (showing.current === "checking") setShown("pages");
        again();
        return;
      }
      // Anything kept while the tabs were taken holds them still.
      const unsentNow = await unsentHere(session, outbox).catch(() => ({ waiting: 1, left: 0 }));
      if (unsentNow.waiting > 0) {
        await handoff.giveBack(profile, user).catch(() => undefined);
        setShown("pages");
        again();
        return;
      }
      try {
        await openTabs(session, paths);
      } catch {
        await handoff.giveBack(profile, user).catch(() => undefined);
        if (showing.current === "checking") setShown("pages");
        again();
        return;
      }
      noteLeft(unsentNow.left);
      await handoff.handed(profile, user, paths.length).catch(() => undefined);
      if (live) await toStart(await handoff.state().catch(() => null));
    };
    void look();
    return () => {
      live = false;
      window.clearTimeout(timer);
      document.removeEventListener("keydown", pressed, true);
      document.removeEventListener("pointerdown", pressed, true);
    };
  }, [enabled, outbox, ready, session]);
  return enabled ? shown : "start";
}
