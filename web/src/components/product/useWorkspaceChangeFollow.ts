import { useEffect, useRef } from "react";
import { api } from "@/api";
import { LeafenApiError } from "@/apiTransport";
import type { Bootstrap, Session } from "@/types";
import { announceAccessChange, onWorkspaceChangeCheck } from "@/lib/workspaceChangeCheck";
import { readPathsAgainThrough } from "@/lib/usePagePathsAbove";
import { announceNoticeArrival } from "@/lib/noticeArrivals";
import { announceServerSettingsChanged } from "@/lib/serverSettingsEvents";
import { announceWorkspacesChanged } from "@/lib/workspacesChangedEvents";
import { announceServerStandingChanged } from "@/lib/serverStandingEvents";
import { refreshRuntimeConfig } from "@/lib/runtimeConfigService";
import { announceAccountPreferencesChanged } from "@/lib/accountPreferencesEvents";
import { announcePageSharingChanged } from "@/lib/pageSharingEvents";
import { announcePeopleChange } from "@/lib/peopleProfiles";
import { announceMcpConnectionsChanged } from "@/lib/mcpTokens";
import { announceAppsChanged, announceAppsMayHaveChanged } from "@/lib/appsChangedEvents";
import { readKeptAppsAgain } from "@/components/serviceChooser/installedServiceApps";
import { afterOwnWrites } from "@/lib/ownWritesInFlight";
import { followListToken, listToken, unfollowListToken } from "@/lib/workspaceListToken";
import { changeSocketOpener, changeSocketSaid, saysMissed } from "@/lib/changeSocketOpening";
import { askServer } from "@/lib/serverAnswers";
import { isLeavingWorkspace } from "@/lib/workspaceLeaving";
import { readSidebarLayoutAgain } from "@/components/sidebar/useSidebarLayout";
import { rested } from "../../../../shared-web/src/comingBack";
import { holdOpenOnServer } from "../../../../shared-web/src/openOnServer";
import { announceGraphsChanged, graphsDrawnBeside, onGraphsDrawnBesideChange } from "@/lib/sidebarGraphFollow";
import { SOCKET_LOGGED_OUT } from "@/lib/roomParams";
import { workspaceChangeDecisions, workspaceChangeReasons } from "@/workspaceMembershipWire.generated";

// How often the app asks, while it is in view, whether the workspace changed.
const WORKSPACE_CHANGE_CHECK_MS = 10_000;

// The server's settings changed elsewhere: an administrator's open settings
// read again, and so do the server's public settings every screen draws from
// (subscribeRuntimeConfig) — the sidebar's outside address card goes once an
// agent turned the address on, not at the next reload.
function serverSettingsChanged(missed = false) {
  announceServerSettingsChanged(missed);
  void refreshRuntimeConfig().catch(() => undefined);
}
// What the open screens follow by the socket and otherwise read only as they
// open: one change made while no socket listened — before the first opened,
// while the screen was hidden, while one was closed — is said to each as one,
// where the server can't say itself what was missed (lib/changeSocketOpening.ts),
// and each reads again what it shows: an administrator's open settings and
// the server's public ones, an open share window, the person's own language
// and display preferences (lib/accountPreferencesEvents.ts), their MCP
// connections and their apps, and whether the server takes changes (2026-12-12:
// what changed between the screen's first reads and its first socket stayed
// unseen until the screen was hidden and shown again — an app removed and
// installed again, among them).
function announceChangesMissed() {
  serverSettingsChanged(true);
  announcePageSharingChanged();
  announceAccountPreferencesChanged();
  announceMcpConnectionsChanged();
  announceAppsMayHaveChanged();
  announceServerStandingChanged();
}
// What the socket tells of in part alone is read again at every return, where
// a screen shows it: the server's public settings, which hold more than its
// settings (the services answering now, a company's sign-in), an open settings
// section's lists (accounts that signed up, how a backup went), an open
// People list, whose people's names it doesn't tell of, and an open list of MCP
// connections, one made or ended.
function readWhatIsNotTold(workspaceId: string) {
  announceServerSettingsChanged(true, true);
  announcePeopleChange(workspaceId);
  announceMcpConnectionsChanged();
  // The look at whether the server moved (ServerMovedNotice.tsx) asks for them as the tab comes back too: one read.
  void refreshRuntimeConfig(200).catch(() => undefined);
}
// Told what changed at every return, a screen reads all it follows again now
// and then all the same, as it returns.
const WHOLE_READ_EVERY_MS = 15 * 60_000;
// A closed socket is opened again after a pause twice as long each time, up
// to half a minute, so a server going away isn't asked without end; one that
// stayed open a while starts again from a second.
const SOCKET_RETRY_FIRST_MS = 1_000;
const SOCKET_RETRY_MAX_MS = 30_000;

/**
 * The page list follows the changes other people and other sessions make: while the app is in view, and whenever it comes
 * back into view, it asks whether the workspace changed since its list was
 * read, and reads the list again when it did or is no longer open to them.
 * A member's screen in view keeps a socket open to the server, which says
 * when another person's page change or sharing change came, read then within
 * about a second; meanwhile the
 * ten-second check rests. The socket also says when a notice came for the
 * person, whose inbox then reads it at once, whatever page is open, when the
 * workspace's People changed, which an open People list then reads again,
 * when their sidebar layout changed on another screen or device or by an
 * agent, which the sidebar then reads again (sidebar/useSidebarLayout.ts),
 * as it does when the screen comes back into view, and when a workspace of
 * theirs was renamed or given another icon, whose name the sidebar head and
 * workspace menu then show, when the server's
 * settings changed elsewhere, which an administrator's open settings then
 * read again (lib/serverSettingsEvents.ts), when the server's apps or who may
 * use them changed, which the open app lists and app places then read again
 * (lib/appsChangedEvents.ts), when the person's own language
 * or display preferences changed elsewhere, which their screen then takes
 * (lib/accountPreferencesEvents.ts), when their MCP connections' settings
 * changed elsewhere — by their agent, say — which an open token page then
 * reads again (lib/mcpTokens.ts), when a page's sharing there
 * changed elsewhere, which an open share window then reads again and the
 * check asks whether the person's own access moved with it
 * (lib/pageSharingEvents.ts), and when a page
 * whose content the sidebar draws changed (a database view section's rows,
 * lib/sidebarGraphFollow.ts), which it is told of as the socket opens and as
 * they change, and which is then read again; a guest's says those,
 * and that its own pages changed — a page shared with the guest or taken
 * back, within about a second (workspace_change_socket.go), the rest as its
 * ten-second check would. It is a socket rather than a waiting request
 * because a browser keeps six requests to a plain-HTTP server, which six
 * tabs' waits used up. An open page whose connection the server closed
 * asks at once: a lowered or removed access shows within about a second.
 * The check says which page changes the list holds, and takes the pages
 * changed since in place of the whole list read again, when they say what
 * changed (useAuthenticatedBootstrap.ts takePageChanges).
 */
export function useWorkspaceChangeFollow(
  session: Session,
  /** The workspace followed; null once the person is known to have none, undefined while that isn't known yet. */
  workspaceId: string | null | undefined,
  refreshToken: string | undefined,
  refresh: () => Promise<unknown>,
  follow?: ListFollow,
) {
  const latest = useRef({ refreshToken, refresh, follow });
  latest.current = { refreshToken, refresh, follow };
  // The server counts the person as having it open by this socket; with no
  // workspace to follow, the pages hold the one every other signed-in screen
  // holds instead (openOnServer.ts) — once the person is known to have none:
  // held while the list was still read, it was opened at every page's start
  // and closed a moment later as the workspace came, the browser saying in
  // its console, now and then, that it closed before it had opened.
  useEffect(() => (workspaceId === null ? holdOpenOnServer() : undefined), [workspaceId]);
  // A list read again is the one followed (lib/workspaceListToken.ts).
  useEffect(() => {
    if (!workspaceId) return;
    followListToken(workspaceId, refreshToken);
    return () => unfollowListToken(workspaceId);
  }, [refreshToken, workspaceId]);
  useEffect(() => {
    if (!workspaceId) return;
    let stopped = false;
    let checking = false;
    // Asked while a check goes on: once it ends it asks once more, for what
    // changed after its question went (2026-11-14: a change said while the
    // check waited for this tab's writes, or while it asked, was dropped,
    // and the socket said nothing more).
    let askAgain = false;
    // When the list has to be read whole, a page made elsewhere shows before
    // it: the pages made since the newest one listed are read at once, one
    // read at a time, again after it for what was said meanwhile
    // (useAuthenticatedBootstrap.ts readNewPages); the whole read follows
    let readingNew = false;
    let readNewAgain = false;
    const readNew = async () => {
      if (stopped || document.visibilityState !== "visible" || !latest.current.follow) return;
      if (readingNew) {
        readNewAgain = true;
        return;
      }
      readingNew = true;
      readNewAgain = false;
      try {
        await afterOwnWrites();
        if (!stopped) await latest.current.follow?.readNewPages(workspaceId);
      } catch {
        // The whole read the check makes follows anyway.
      } finally {
        readingNew = false;
        if (readNewAgain && !stopped) void readNew();
      }
    };
    // What the socket would have said while none listened — since the list
    // shown was read (a 47,000-page list's first part, seconds before it is
    // shown), while the screen was hidden, or while a socket was closed — is
    // asked once, the first socket's opening as any other's: the check asks
    // what changed of the page list, and the server, told how far the screen
    // has heard, says what else did (toldBySocket), which alone is read
    // again: 2026-12-22, every start read the server's settings, the
    // account's state and preferences and the sidebar layout twice; and
    // 2026-12-23, every return to the tab read about ten things again, though
    // nothing had changed. What it doesn't tell of whole is read
    // (readWhatIsNotTold). Where it can't say, all is read again — People, the
    // sidebar layout, the workspaces, what the open screens follow
    // (announceChangesMissed) and, after a socket that listened, the pages
    // the sidebar draws, which as the first opens are being read anyway —,
    // as any list the person comes back to is, not more than once in a while
    // (comingBack.ts). The apps the start screen is drawn with first, kept from
    // before this screen started, are read again with them and as the first
    // opens: forgotten as each page opened, they came late on every way back to it.
    let listenedBefore = false;
    let readWhole = performance.now();
    const all = rested(() => {
      readWhole = performance.now();
      announcePeopleChange(workspaceId);
      readSidebarLayoutAgain(session, workspaceId);
      readWorkspaces();
      announceChangesMissed();
      void readKeptAppsAgain(session);
      if (listenedBefore) announceGraphsChanged(graphsDrawnBeside());
    });
    const untold = rested(() => readWhatIsNotTold(workspaceId));
    const askMissed = (toldBySocket = false) => {
      void check();
      if (!toldBySocket || all.owed() || performance.now() - readWhole > WHOLE_READ_EVERY_MS) all.ask();
      else if (listenedBefore) untold.ask();
      else void readKeptAppsAgain(session);
      listenedBefore = true;
    };
    // A workspace renamed or given another icon by its owner shows in the
    // sidebar head and workspace menu without a reload (workspace_look_follow.go), as does where its move
    // to another server stands, which an open settings part reads whole (lib/workspacesChangedEvents.ts).
    const readWorkspaces = () => {
      if (stopped || document.visibilityState !== "visible") return;
      announceWorkspacesChanged();
      void latest.current.follow?.readWorkspaces().catch(() => undefined);
    };
    // The socket is open, so the ten-second check needn't ask.
    const openSocket = changeSocketOpener(session, workspaceId);
    let socket: WebSocket | null = null;
    let listening = false;
    // The socket is told which pages the sidebar draws, as it opens and as they change.
    const tellDrawn = () => {
      if (listening && socket?.readyState === WebSocket.OPEN) socket.send(JSON.stringify({ graphs: graphsDrawnBeside() }));
    };
    let retryDelay = SOCKET_RETRY_FIRST_MS;
    let retryAt = 0;
    // The socket was closed for a sign-in that ended: the check finds it and shows the sign-in screen,
    // and no socket opens again unless the check is answered after all.
    let loggedOut = false;
    const check = async () => {
      // A workspace this tab is deleting isn't asked about (lib/workspaceLeaving.ts).
      if (stopped || document.visibilityState !== "visible" || isLeavingWorkspace(workspaceId)) return;
      if (checking) {
        askAgain = true;
        return;
      }
      checking = true;
      askAgain = false;
      let accessMoved = false;
      try {
        // Not before this tab's own changes on their way have landed: read
        // sooner, the list would show them undone (lib/ownWritesInFlight.ts);
        // and one landed with the list it now shows answers with that list's
        // token, which finds nothing new (lib/workspaceListToken.ts).
        await afterOwnWrites();
        const token = listToken(workspaceId) ?? latest.current.refreshToken;
        if (stopped || !token) return;
        const since = latest.current.follow?.pageChangeSeq();
        const result = await api.probeWorkspaceChange(session, workspaceId, token, since ? { pagesChangedSince: since } : {});
        if (stopped) return;
        loggedOut = false;
        // Beyond content, what the person may do may have changed.
        accessMoved = result.decision === workspaceChangeDecisions.bootstrapRequired && result.reason !== workspaceChangeReasons.contentChanged;
        // The pages changed since the list, when the server could say.
        const caughtUp = result.changes && latest.current.follow
          ? await latest.current.follow.takePageChanges(workspaceId, result.changes, result.workspaceRefreshToken)
          : false;
        if (!stopped && result.decision === workspaceChangeDecisions.bootstrapRequired) {
          if (!caughtUp) {
            if (result.reason === workspaceChangeReasons.contentChanged) void readNew();
            await latest.current.refresh();
            // Read whole, the list says no change apart: every path read above a shown page is read again.
            readPathsAgainThrough(null);
          }
          // The open page is read again, and an open People list, whose members are who may.
          if (accessMoved) {
            announceAccessChange();
            announcePeopleChange(workspaceId);
          }
        }
      } catch (cause) {
        // A workspace no longer open to the person, such as a guest's last
        // shared page taken back, is read again: what they had open goes.
        // So is a sign-in that ended elsewhere (an administrator's "로그아웃",
        // 2026-11-05: the open screen stayed until reloaded): reading again
        // finds it ended and shows the sign-in screen.
        // Anything else is asked again at the next check; the access that moved is said all the same, though the list
        // couldn't be read, as it isn't while this device's copies stand (lib/readsKeptHere.ts).
        const gone = cause instanceof LeafenApiError && (cause.status === 404 || cause.status === 401);
        if (!stopped && gone) await latest.current.refresh().catch(() => undefined);
        if (!stopped && (gone || accessMoved)) announceAccessChange();
      } finally {
        checking = false;
        if (askAgain && !stopped) void check();
      }
    };
    const listen = () => {
      if (socket || stopped || loggedOut || document.visibilityState !== "visible" || Date.now() < retryAt || isLeavingWorkspace(workspaceId)) return;
      const opened = openSocket();
      socket = opened;
      let openedAt = 0;
      opened.onopen = () => {
        openedAt = Date.now();
        listening = true;
        tellDrawn();
        // It says what changes from its first wait on (workspace_change_socket.go), and what
        // changed before too where the server agreed to (lib/changeSocketOpening.ts).
        askMissed(saysMissed(opened));
      };
      opened.onmessage = (message) => {
        const said = changeSocketSaid(message.data);
        // The server couldn't tell what changed before the socket opened: all is read again.
        if (said.missed) all.ask();
        if (Array.isArray(said.graphs)) announceGraphsChanged(said.graphs);
        if (said.notified) announceNoticeArrival(workspaceId);
        if (said.people) announcePeopleChange(workspaceId);
        if (said.workspaces) readWorkspaces();
        if (said.server) serverSettingsChanged();
        // An app given, taken back, installed or removed elsewhere: the open app lists and app places read again.
        if (said.apps) announceAppsChanged();
        // The server paused, went on or found its data moved: the band reads it at once.
        if (said.standing) announceServerStandingChanged();
        if (said.account) announceAccountPreferencesChanged();
        // An MCP token's settings changed elsewhere: its open page reads them (DeveloperMcpTokenPage.tsx).
        if (said.connections) announceMcpConnectionsChanged();
        if (said.sharing) announcePageSharingChanged();
        if (typeof said.layout === "number") readSidebarLayoutAgain(session, workspaceId, said.layout);
        if (said.changed || said.sharing) void check();
      };
      opened.onclose = (event) => {
        if (socket !== opened) return;
        socket = null;
        listening = false;
        if (stopped) return;
        if (event.code === SOCKET_LOGGED_OUT) {
          loggedOut = true;
          void check();
          return;
        }
        // Closed by the server's side, or never opened: whether it answers
        // is asked at once, so a server gone shows before anything is written.
        askServer();
        // Meanwhile the ten-second check asks, and the socket opens again later.
        const wait = openedAt && Date.now() - openedAt > SOCKET_RETRY_MAX_MS ? SOCKET_RETRY_FIRST_MS : retryDelay;
        retryDelay = Math.min(wait * 2, SOCKET_RETRY_MAX_MS);
        retryAt = Date.now() + wait;
        window.setTimeout(listen, wait);
      };
    };
    const close = () => {
      const closing = socket;
      socket = null;
      listening = false;
      closing?.close();
    };
    // Without an open socket (none yet, or none opens), the screen asks
    // every ten seconds, reads the sidebar layout again and tries the
    // socket again.
    const timer = window.setInterval(() => {
      if (listening) return;
      void check();
      if (document.visibilityState === "visible") readSidebarLayoutAgain(session, workspaceId);
      listen();
    }, WORKSPACE_CHANGE_CHECK_MS);
    let leftView = false;
    const onInView = () => {
      if (document.visibilityState !== "visible") {
        // A hidden screen holds no socket.
        leftView = true;
        close();
        return;
      }
      // Back in view, it asks once what changed meanwhile and waits again,
      // though a window shown and focused says so twice. A window only
      // brought to the front (resized, or moved to from another) stayed in
      // view, where the waiting or ten-second check followed all along.
      if (!leftView) return;
      leftView = false;
      retryAt = 0;
      loggedOut = false;
      // A socket still open, heard all along, asks now; one opening asks as it opens.
      if (listening) askMissed(true);
      listen();
    };
    // A hidden tab asks when it is back in view (above).
    const stopAsked = onWorkspaceChangeCheck(() => void check());
    const stopDrawn = onGraphsDrawnBesideChange(tellDrawn);
    document.addEventListener("visibilitychange", onInView);
    window.addEventListener("focus", onInView);
    listen();
    return () => {
      stopped = true;
      close();
      all.stop();
      untold.stop();
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", onInView);
      window.removeEventListener("focus", onInView);
      stopAsked();
      stopDrawn();
    };
  }, [session, workspaceId]);
}

/** What the change check follows the page list by (useAuthenticatedBootstrap.ts listFollow). */
export type ListFollow = {
  /** The page list change the list holds changes from. */
  pageChangeSeq(): number | undefined;
  /** Reads the pages made since the newest one listed, ahead of a whole read. */
  readNewPages(workspaceId: string): Promise<unknown>;
  /** Takes the pages changed since the list over it, with the workspace's token then; false when the list has to be read whole. */
  takePageChanges(workspaceId: string, changes: Bootstrap, token: string): Promise<boolean>;
  /** Reads the person's workspaces again — their names, icons, places — over the ones listed. */
  readWorkspaces(): Promise<unknown>;
};
