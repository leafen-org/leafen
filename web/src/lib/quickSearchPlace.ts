import { useEffect, useRef } from "react";
import type { Session } from "@/types";
import { loadSession, otherSessions, otherSessionsIn, sessionFromStored, switchToOtherSession } from "./authSessionStore";
import { onDesktopWindowEvent } from "./desktopMenuCommands";
import { keptWithActive } from "./keptSignInOrder";
import { changeKeptSignIn, followKeptSignIn } from "./keptSignIns";
import { followPlaceInUse, placeInUse, type PlaceInUse } from "./placeInUse";
import { activeProfileId, holdActiveProfile, listProfiles, LOCAL_PROFILE_ID } from "./profileRegistry";
import { HIDDEN_EVENT, isQuickSearchWindow, quickSearchGoesFirst, quickSearchMayMove, quickSearchMoved, quickSearchOpensAgain, startQuickSearchAnew } from "./quickSearchWindow";
import { serverIdentity } from "./serverOrigin";
import { requestWorkspaceOpen, settleWorkspaceOpenAsk } from "./startAsks";

// Where the command search's window looks: the server, the account and the
// workspace the person is in in the app's window (placeInUse.ts). Its page
// is made ahead and lives as long as the app, so it goes along as they go to
// another, while it is away: within the page to another workspace or another
// account of its server, and to another server by starting over, as the
// app's own pages do. Left where it started, it searched the account before
// after each change till the app started again. A press meanwhile waits for
// the search there (desktop/quick_search_desktop.go Moves), and nothing of
// the place before is seen.

// The place this page started at or went to since, as far as it is told.
let went: PlaceInUse | null = null;
let workspaceHere = "";
let goTo: ((workspaceId: string) => Promise<boolean>) | null = null;

/** Has the window's page start where the person is, before it takes a server or an account (main.tsx). */
export function startQuickSearchAtPlace(): void {
  if (!isQuickSearchWindow()) return;
  went = placeInUse();
  if (went && (went.profile === LOCAL_PROFILE_ID || listProfiles().some(({ id }) => id === went?.profile))) {
    holdActiveProfile(went.profile);
    asksFor(went.workspace);
  }
  followPlaceInUse(() => void follow());
  // On its way elsewhere by now, its search isn't one to show.
  quickSearchGoesFirst(() => {
    if (!ahead()) return false;
    void follow();
    return true;
  });
  // Up, it stays as it is till it goes away.
  onDesktopWindowEvent(HIDDEN_EVENT, () => void follow());
}

/**
 * The sign-ins the app keeps for the page's server, with the account the
 * person is in first, whom the window starts as; elsewhere, or where that
 * one isn't signed in there, as they are kept: the one used last first.
 */
export function keptAtPlace(kept: string): string {
  if (!isQuickSearchWindow() || !went || went.profile !== activeProfileId()) return kept;
  return keptWithActive(kept, went.user).value ?? kept;
}

/** Where the person is, if the page is to go there: to another server, account or workspace. */
function ahead(): { place: PlaceInUse; server: boolean; account: boolean } | null {
  const place = placeInUse();
  if (!place || (went && place.profile === went.profile && place.user === went.user && place.workspace === went.workspace)) return null;
  const own = loadSession()?.user.id;
  const server = place.profile !== (went?.profile ?? serverIdentity());
  const account = Boolean(own && place.user) && place.user !== own;
  if (server || account || (own && place.workspace && place.workspace !== workspaceHere)) return { place, server, account };
  went = place;
  // A page still starting takes the sign-in of whom it went to by then (keptAtPlace).
  if (!own) asksFor(place.workspace);
  return null;
}

// The start to come opens in this workspace, or in none in particular.
function asksFor(workspace: string): void {
  settleWorkspaceOpenAsk();
  requestWorkspaceOpen(workspace, "here");
}

let going: Promise<void> | null = null;

function follow(): Promise<void> {
  return going ??= goAhead().finally(() => { going = null; });
}

async function goAhead(): Promise<void> {
  while (ahead()) {
    if (!await quickSearchMayMove()) return;
    // The person may have gone on meanwhile, or back.
    const to = ahead();
    if (!to) {
      quickSearchMoved(true);
      return;
    }
    went = to.place;
    if (to.server || (to.account && !await goesOnAs(to.place))) {
      startQuickSearchAnew();
      return;
    }
    if (to.account) continue;
    if (!goTo) asksFor(to.place.workspace);
    else if (!await goTo(to.place.workspace)) quickSearchMoved(true);
  }
}

// Another account signed in here on the page's server: the page draws anew as that one, in the workspace asked for.
async function goesOnAs({ user, workspace }: PlaceInUse): Promise<boolean> {
  if (!otherSessions().some((other) => other.user.id === user)) return false;
  asksFor(workspace);
  workspaceHere = "";
  quickSearchOpensAgain();
  return await switchToOtherSession(user, true);
}

/**
 * Has the window's page start over once its account is signed out in another
 * window of the app. It held on to that sign-in till the server refused it,
 * which it learned as its search opened: at the next press, however much
 * later, the titles of the pages of who had left stood there for a moment. A
 * press meanwhile waits for what the page finds then: another account's
 * search, or none. Returns the way to stop.
 */
export function followQuickSearchSignOut({ user }: Session): (() => void) | undefined {
  if (!isQuickSearchWindow()) return undefined;
  const profile = activeProfileId();
  return followKeptSignIn(profile, () => {
    void changeKeptSignIn(profile, () => undefined).then(async (now) => {
      const kept = sessionFromStored(now);
      if (now === undefined || [kept, ...otherSessionsIn(kept)].some((held) => held?.user.id === user.id)) return;
      await quickSearchMayMove();
      startQuickSearchAnew();
    }, () => undefined);
  });
}

/** The workspace the window's search is in, and `go`, which takes it to another and says whether there is one such. */
export function useQuickSearchWorkspace(workspaceId: string | null, go: (workspaceId: string) => Promise<boolean>): void {
  const latest = useRef(go);
  latest.current = go;
  useEffect(() => {
    if (!isQuickSearchWindow()) return;
    goTo = (workspace) => latest.current(workspace);
    return () => { goTo = null; };
  }, []);
  useEffect(() => {
    if (!isQuickSearchWindow() || !workspaceId) return;
    const moved = workspaceHere !== "" && workspaceHere !== workspaceId;
    workspaceHere = workspaceId;
    if (moved) quickSearchMoved();
  }, [workspaceId]);
}
