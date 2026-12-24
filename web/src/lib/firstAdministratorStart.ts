import { cacheLanguagePreference, resolvedLanguageForPreference } from "@/i18n";
import { loadSessionWithChooser } from "@/components/auth/authenticatedModules";
import { saveSession } from "@/lib/authSessionStore";
import { markFreshAccount } from "@/lib/freshAccount";
import { languageChosenAhead } from "@/lib/firstRunLanguage";
import { firstRunStepsLeft } from "@/lib/firstRunSteps";
import { newId } from "@/lib/ids";
import { prepareInitialWorkspace } from "@/lib/initialWorkspaceSetup";
import { knownServerAliases } from "@/lib/knownServerAliases";
import { pageHref } from "@/lib/navigation";
import { chooserAtRoot, landsOnChooser, PAGES_PATH } from "@/lib/pagesEntrance";
import { replaceRoute, routeInfoFromPath } from "@/lib/router";
import { refreshRuntimeConfig } from "@/lib/runtimeConfigService";
import type { Session } from "@/types";

/** Where an account's first language went: its welcome page, or the empty workspace list when none was made. */
export type SettledLanguage = { page: string | null; restricted: boolean; joinable: boolean };

/** A first administrator as the claim answers: with the page their first workspace opens on, when the claim made it. */
export type ClaimedSession = Session & { firstPage?: string };

// This tab's latest claim, by which the server tells its own setup from one
// done elsewhere (internal/app/setup_claims.go, lib/agentStartRequest.ts).
let latestClaim = "";
// Whether it named servers this device knows, whose aliases the server may have taken another than.
let namedKnownServers = false;

/** The claim this tab sent last, or none. */
export function ownClaim(): string {
  return latestClaim;
}

/**
 * The first setup's claim: the language chosen on its first screen, or the
 * one carried to it from the person adding it (lib/firstRunLanguage.ts
 * languageChosenAhead), a new id the setup screen's asks name it by, and the
 * aliases of the other servers this device knows, which the server's own
 * isn't to be one of (lib/knownServerAliases.ts).
 */
export function claimInput(): { language?: string; requestId: string; knownServerAliases?: string[] } {
  const language = languageChosenAhead();
  const known = knownServerAliases();
  latestClaim = newId();
  namedKnownServers = known.length > 0;
  return { ...(language ? { language } : {}), requestId: latestClaim, ...(known.length ? { knownServerAliases: known } : {}) };
}

/**
 * A first administrator made here goes on as the screen hands them on
 * (`accept`). Made with the language chosen ahead (claimInput), which the
 * server gave the account as it made it, their first workspace is made in
 * it while the setup screen stays busy, and the account goes on as its
 * language step's "계속" would: neither that step nor a loading screen
 * comes between the name and the next step (the first run goes from one
 * step's busy button to the next). Otherwise — made by an agent's
 * conversation, or the workspace not made — the account's steps take the
 * language (AuthenticatedAccountGates, lib/freshAccount.ts). One set up in
 * another tab (not `here`) is read as that tab left it. The page opens only
 * once `accept` kept the sign-in: a page with no sign-in behind it is the
 * sign-in screen.
 */
export async function startFirstAdministrator(claimedSession: ClaimedSession, here: boolean, claimed: boolean,
  accept: (session: Session) => Promise<boolean>): Promise<void> {
  const { firstPage, ...session } = claimedSession;
  // The claim's sign-in is kept the moment it answers, before the screen goes
  // on: whatever comes between — a reload, the window closed — leaves the first
  // administrator signed in (their account has only a name, no other way in).
  if (claimed) await saveSession(session).catch(() => false);
  // The server's alias read before the claim may be one it took another than: the screens read the one it keeps.
  if (claimed && namedKnownServers) void refreshRuntimeConfig();
  const language = here ? languageChosenAhead() : "";
  const settled = claimed && language ? await settleLanguage(session, language, firstPage ?? "") : null;
  if (here && !settled) markFreshAccount(session.user.id, language);
  if (await accept(session) && settled) openSettled(settled, true);
}

async function settleLanguage(session: Session, preference: string, firstPage: string): Promise<SettledLanguage | null> {
  try {
    // The product's code comes meanwhile, and the service chooser's that a
    // browser's setup lands on, with the first run's steps left: the next
    // step opens on them at once, with no loading screen and no bare chooser
    // between the name and it. The
    // claim made the first workspace where it could (its first page); the
    // screen makes it otherwise ("follow the device" is resolved here).
    const [initial] = await Promise.all([firstPage ? { page: firstPage, restricted: false, joinable: false } : prepareInitialWorkspace({
      session, language: resolvedLanguageForPreference(preference), requestId: newId(),
      signal: new AbortController().signal, isCurrent: () => true,
    }).then((made) => ({ page: made.page?.id ?? null, restricted: made.restricted, joinable: made.joinable })),
    loadSessionWithChooser().then((module) => module.preloadAuthenticatedProduct()).catch(() => undefined),
    firstRunStepsLeft(session).catch(() => undefined)]);
    if (!cacheLanguagePreference(session.user.id, preference)) return null;
    return initial;
  } catch {
    return null;
  }
}

/**
 * Opens where the account's first language went — for an account that came
 * by no address of its own (the root, the pages' start, Home, a sign-in or
 * sign-up step's). One that came by a link — a page, an app, settings, an
 * invite link's page to be answered (components/join) — stays to open as it
 * asked: its welcome page took the place of an app's or a page's own notice,
 * which showed only when the link was opened again (2026-12-09). A browser,
 * and the Mac or Windows app's window, lands on the service chooser after
 * the server's first setup (`firstSetup`) wherever that began, and otherwise
 * when it came by the root or a sign-in step's address (lib/pagesEntrance.ts
 * landsOnChooser): the welcome page is where its "페이지" card opens, when
 * the person presses it — the pages' start page, which is the first page they
 * made (useStartPage). Any other tab at the pages' own start (their entrance,
 * Home) opens it, as a phone's app, with no chooser, does.
 */
export function openSettled(settled: SettledLanguage, firstSetup = false): void {
  const { pathname } = window.location;
  const asked = routeInfoFromPath(pathname).kind;
  if (asked !== "home" && asked !== "unknown") return;
  if (firstSetup ? chooserAtRoot() : landsOnChooser(pathname)) replaceRoute("/");
  else if (settled.page) replaceRoute(pageHref(settled.page));
  else if (settled.restricted || settled.joinable) replaceRoute(PAGES_PATH);
}
