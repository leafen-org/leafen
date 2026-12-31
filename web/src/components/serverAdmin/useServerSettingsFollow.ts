import { useEffect } from "react";
import { announceAccountPreferencesChanged } from "@/lib/accountPreferencesEvents";
import { announceAppsChanged, hearAppsOnServer } from "@/lib/appsChangedEvents";
import { refreshRuntimeConfig } from "@/lib/runtimeConfigService";
import { changeSocketOpener, changeSocketSaid, saysMissed } from "@/lib/changeSocketOpening";
import { askServerHistory } from "@/lib/dataEpoch";
import { awaitsRestoredServer } from "@/lib/restoredPlace";
import { SOCKET_LOGGED_OUT } from "@/lib/roomParams";
import { askServer } from "@/lib/serverAnswers";
import { announceServerSettingsChanged } from "@/lib/serverSettingsEvents";
import type { Session } from "@/types";
import { holdOpenOnServer } from "../../../../shared-web/src/openOnServer";

// A closed socket opens again after a pause twice as long each time, up to
// half a minute; one that stayed open a while starts again from a second.
const SOCKET_RETRY_FIRST_MS = 1_000;
const SOCKET_RETRY_MAX_MS = 30_000;

/**
 * The server management page follows the server's settings changed elsewhere
 * — an agent, another tab or device, the command line, remote access coming
 * up or going down by itself — as the pages do: the administrator's change
 * socket on a workspace of theirs says so (server_settings_follow.go), and
 * the page's sections read again (lib/serverSettingsEvents.ts). Opened or
 * back in view it asks for what it missed meanwhile — the server, where it
 * agrees, says itself what changed since the page last heard
 * (lib/changeSocketOpening.ts), and only that is read again, with the open
 * section's lists, which the socket doesn't tell of whole. Without a workspace,
 * what shows is read again when the page comes back into view, and the
 * page holds the socket every other signed-in screen holds instead
 * (openOnServer.ts), which the server counts the person having it open by.
 */
export function useServerSettingsFollow(session: Session, workspaceId: string | null | undefined) {
  // Held once the administrator is known to have no workspace (null), not while that is read (undefined),
  // with the apps changed anywhere heard there (lib/appsChangedEvents.ts).
  useEffect(() => (workspaceId === null ? holdOpenOnServer() : undefined), [workspaceId]);
  useEffect(() => (workspaceId === null ? hearAppsOnServer() : undefined), [workspaceId]);
  useEffect(() => {
    let stopped = false;
    let socket: WebSocket | null = null;
    let retryDelay = SOCKET_RETRY_FIRST_MS;
    let retryTimer = 0;
    let listenedBefore = false;
    // No page is read here, which would tell that the server's data was replaced (lib/dataEpoch.ts).
    const askHistory = () => { if (!awaitsRestoredServer()) askServerHistory(session.user.id); };
    askHistory();
    const openSocket = workspaceId ? changeSocketOpener(session, workspaceId) : null;
    // `told`: the server says itself what changed of what the socket tells of.
    const missed = (told = false) => {
      announceServerSettingsChanged(true, told);
      askHistory();
      void refreshRuntimeConfig().catch(() => undefined);
    };
    const listen = () => {
      if (!openSocket || socket || stopped || document.visibilityState !== "visible") return;
      const opened = openSocket();
      socket = opened;
      let openedAt = 0;
      opened.onopen = () => {
        openedAt = Date.now();
        if (listenedBefore || !saysMissed(opened)) missed(saysMissed(opened));
        listenedBefore = true;
      };
      opened.onmessage = (message) => {
        const said = changeSocketSaid(message.data);
        if (said.missed) missed();
        if (said.server) {
          announceServerSettingsChanged();
          void refreshRuntimeConfig().catch(() => undefined);
        }
        if (said.apps) announceAppsChanged();
        // The administrator's own preferences: the newer version they saw in Updates on another screen.
        if (said.account) announceAccountPreferencesChanged();
      };
      opened.onclose = (event) => {
        if (socket !== opened) return;
        socket = null;
        if (stopped) return;
        // Its sign-in ended: the page reads what it shows again, finds it and shows the sign-in screen;
        // the socket isn't opened again until the page is shown anew.
        if (event.code === SOCKET_LOGGED_OUT) {
          missed();
          return;
        }
        askServer();
        const wait = openedAt && Date.now() - openedAt > SOCKET_RETRY_MAX_MS ? SOCKET_RETRY_FIRST_MS : retryDelay;
        retryDelay = Math.min(wait * 2, SOCKET_RETRY_MAX_MS);
        retryTimer = window.setTimeout(listen, wait);
      };
    };
    let leftView = false;
    const onInView = () => {
      if (document.visibilityState !== "visible") {
        // A hidden page holds no socket.
        leftView = true;
        const closing = socket;
        socket = null;
        closing?.close();
        return;
      }
      if (!leftView) return;
      leftView = false;
      if (!workspaceId) missed();
      window.clearTimeout(retryTimer);
      retryDelay = SOCKET_RETRY_FIRST_MS;
      listen();
    };
    document.addEventListener("visibilitychange", onInView);
    listen();
    return () => {
      stopped = true;
      window.clearTimeout(retryTimer);
      document.removeEventListener("visibilitychange", onInView);
      const closing = socket;
      socket = null;
      closing?.close();
    };
  }, [session, workspaceId]);
}
