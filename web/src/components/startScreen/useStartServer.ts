import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { refreshActiveProfileList } from "@/lib/activeProfileMemory";
import { desktopFirstRun, type FirstRunState } from "@/lib/desktopFirstRun";
import { useModalOverPage } from "@/lib/offlineNoticeRoom";
import { useOfflineMarkHost } from "@/lib/offlinePill";
import { mayStartOwnSpace } from "@/lib/ownSpaceHere";
import {
  activeProfileId, listProfiles, LOCAL_PROFILE_ID, noteServerName, reachedAt, subscribeProfiles, type ServerProfile,
} from "@/lib/profileRegistry";
import { namedWorkspaces } from "@/lib/profileWorkspaceNames";
import { fetchRuntimeConfig, subscribeRuntimeConfig } from "@/lib/runtimeConfigService";
import { noteServerAnswered, onServerAnswersAgain, onServerAway, serverAway, serverHealthNow } from "@/lib/serverAnswers";
import { serverAccountName, type ServerNaming } from "@/lib/serverName";
import { hasPublishedAddress, linkOrigin, serverIdentity, serverOrigin, unreachedPublishedAddress } from "@/lib/serverOrigin";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { refreshServerLists } from "@/lib/switcherLists";
import type { Session } from "@/types";
import { readList } from "../../../../shared-web/src/offlineKept";

function hostOf(origin: string): string {
  try {
    return new URL(origin).host;
  } catch {
    return origin;
  }
}

export type StartServer = {
  /** What the foot of the start screen calls the server it is on. */
  name: string;
  /** The whole line on it: that it is connected, this computer itself, or not answering. */
  text: string;
  away: boolean;
  /** This computer serves, in its app's window. */
  own: boolean;
  active: string;
  /** Every server the person is signed in to here, with its workspaces, the active one among them. */
  choices: { id: string; name: string }[];
  /** A space of the person's own may be started on this computer, beside a company's server. */
  ownSpace: boolean;
};

/**
 * The server the start screen is on, for its foot (StartBar.tsx): in
 * the app's window, this computer serving — with the address other devices
 * open it at, once it has one, or that only this computer opens it; else the
 * server the window or the browser is signed in to, by the name the choice
 * gives it (serverAccountName); and when the server doesn't answer, that it
 * doesn't. Signed in to more than one server (the app's own and a company's,
 * or a browser's accounts on other servers), each is named as settings'
 * server accounts name it — the person's own name for it, else the server's
 * name or alias, else its host — with its workspaces beside it, as a
 * server's own name (a plant's, a host's) may not say whose it is: the other
 * servers' lists are read as the screen opens and as it comes back into
 * view (refreshServerLists), and so is this account's, whole, with its own
 * sign-in (refreshActiveProfileList).
 */
export function useStartServer(session: Session, inApp: boolean): StartServer {
  const { t } = useTranslation("desktopLanding");
  // The app lists its own server too; a browser is on the one its page came
  // from, which it keeps by its address (AccountServerProfiles).
  const listed = useCallback(() => listProfiles().filter((profile) => inApp || profile.id !== LOCAL_PROFILE_ID), [inApp]);
  const [profiles, setProfiles] = useState<ServerProfile[]>(listed);
  useEffect(() => subscribeProfiles(() => setProfiles(listed())), [listed]);
  // The first run's state: whether this computer serves, which it does
  // whether or not the list has it yet, and whether it may start to.
  const [firstRun, setFirstRun] = useState<FirstRunState | null>(null);
  useEffect(() => {
    if (!inApp) return undefined;
    let current = true;
    void desktopFirstRun.state().then((state) => { if (current) setFirstRun(state); }, () => undefined);
    return () => { current = false; };
  }, [inApp]);
  const ownServer = firstRun?.ownServer === true;
  const [away, setAway] = useState(serverAway);
  // This line says when the server doesn't answer, so the connection's notice
  // at the foot needn't say it again — unless a window covers the line.
  const covered = useModalOverPage();
  useOfflineMarkHost(!covered);
  // While it says so, the server is asked again as a page's connection asks
  // it (retryWhenServerMayAnswer's pace), nothing else here asking it: once
  // it answers, the line says so without the window being looked at again.
  useEffect(() => {
    if (!away) return undefined;
    return retryWhenServerMayAnswer(() => {
      void serverHealthNow().then((health) => {
        if (health !== "answers") return;
        noteServerAnswered();
        setAway(false);
      });
    });
  }, [away]);
  // The drive's files kept on this device for the person open without the server, and the line says so.
  const [filesHere, setFilesHere] = useState(false);
  useEffect(() => {
    if (!away) return undefined;
    let current = true;
    void readList().then((list) => { if (current) setFilesHere(list?.owner === session.user.id && list.files.length > 0); });
    return () => { current = false; };
  }, [away, session.user.id]);
  const [naming, setNaming] = useState<ServerNaming>({ name: "", alias: "" });
  const [outside, setOutside] = useState("");
  const active = inApp ? activeProfileId() : serverIdentity();
  useEffect(() => {
    const stopAway = onServerAway(() => setAway(true));
    const stopBack = onServerAnswersAgain(() => setAway(false));
    const take = (config: { serverName: string; serverAlias?: string }) => {
      const said = { name: config.serverName ?? "", alias: config.serverAlias ?? "" };
      setNaming(said);
      // Kept with the server's account, which names it once another is open.
      noteServerName(active, said);
      setOutside(hasPublishedAddress() && !unreachedPublishedAddress() ? linkOrigin() : "");
    };
    void fetchRuntimeConfig().then((result) => {
      take(result.config);
      if (result.unreachable) setAway(true);
    });
    const stopConfig = subscribeRuntimeConfig(take);
    return () => {
      stopAway();
      stopBack();
      stopConfig();
    };
  }, [active]);
  // The other servers' lists — their names, the account's workspaces there —
  // as the screen opens and whenever the window shows it again, at most every
  // 30 seconds (refreshServerLists' own spacing), as settings' server
  // accounts read them.
  useEffect(() => {
    void refreshServerLists();
    const shown = () => { if (document.visibilityState === "visible") void refreshServerLists(); };
    document.addEventListener("visibilitychange", shown);
    window.addEventListener("focus", shown);
    return () => {
      document.removeEventListener("visibilitychange", shown);
      window.removeEventListener("focus", shown);
    };
  }, []);
  // The window's own account's whole list, at the same moments — and once
  // more as the server answers again, a read it missed while away.
  useEffect(() => {
    const controller = new AbortController();
    void refreshActiveProfileList(session, controller.signal, true);
    const shown = () => { if (document.visibilityState === "visible") void refreshActiveProfileList(session, controller.signal); };
    document.addEventListener("visibilitychange", shown);
    window.addEventListener("focus", shown);
    const stopBack = onServerAnswersAgain(() => void refreshActiveProfileList(session, controller.signal, true));
    return () => {
      controller.abort();
      stopBack();
      document.removeEventListener("visibilitychange", shown);
      window.removeEventListener("focus", shown);
    };
  }, [session]);
  // This computer serves only in the app: a browser's own server is the one its page came from.
  const own = inApp && active === LOCAL_PROFILE_ID;
  // A server's name, the same on the line and in the choice (serverAccountName):
  // the window's own server says its name as it reads; another's, as its list last said it.
  const serverNameOf = (profile: ServerProfile) => {
    const here = profile.id === active;
    const kept = { name: profile.serverName ?? "", alias: profile.serverAlias ?? "" };
    return serverAccountName({
      label: profile.label,
      naming: here && (naming.name || naming.alias) ? naming : kept,
      host: hostOf(here ? serverOrigin() : reachedAt(profile)),
    });
  };
  const server = serverNameOf(profiles.find((profile) => profile.id === active) ?? { id: active } as ServerProfile);
  const nameOf = (profile: ServerProfile) => {
    if (inApp && profile.id === LOCAL_PROFILE_ID) return t("status.thisComputer");
    const serverName = serverNameOf(profile);
    const { names, more } = namedWorkspaces(profile.workspaces ?? []);
    if (!names) return serverName;
    return t("status.serverWorkspaces", {
      server: serverName, workspaces: more > 0 ? t("status.moreWorkspaces", { names, count: more }) : names,
    });
  };
  const signedIn = [...profiles];
  for (const id of [active, ...(ownServer ? [LOCAL_PROFILE_ID] : [])]) {
    if (!signedIn.some((profile) => profile.id === id)) signedIn.push({ id } as ServerProfile);
  }
  // A company's server first, nothing served here: this computer's own space too.
  const ownSpace = !own && !profiles.some((profile) => profile.id === LOCAL_PROFILE_ID) && firstRun !== null && !firstRun.phone
    && mayStartOwnSpace(firstRun);
  const text = away
    ? t(own ? "status.ownAway" : filesHere ? "status.serverAwayFiles" : "status.serverAway", { server })
    : own
      ? outside ? t("status.ownOutside", { address: hostOf(outside) }) : t("status.ownHere")
      : t("status.server", { server });
  return { name: own ? t("status.thisComputer") : server, text, away, own, active, ownSpace, choices: signedIn.map((profile) => ({ id: profile.id, name: nameOf(profile) })) };
}
