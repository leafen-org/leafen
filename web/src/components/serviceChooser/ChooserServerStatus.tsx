import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { refreshActiveProfileList } from "@/lib/activeProfileMemory";
import { desktopFirstRun, type FirstRunState } from "@/lib/desktopFirstRun";
import { mayStartOwnSpace } from "@/lib/ownSpaceHere";
import {
  activeProfileId, listProfiles, LOCAL_PROFILE_ID, noteServerName, reachedAt, subscribeProfiles, type ServerProfile,
} from "@/lib/profileRegistry";
import { openProfile } from "@/lib/profileSwitch";
import { namedWorkspaces } from "@/lib/profileWorkspaceNames";
import { fetchRuntimeConfig, subscribeRuntimeConfig } from "@/lib/runtimeConfigService";
import { noteServerAnswered, onServerAnswersAgain, onServerAway, serverAway, serverHealthNow } from "@/lib/serverAnswers";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { useModalOverPage } from "@/lib/offlineNoticeRoom";
import { useOfflineMarkHost } from "@/lib/offlinePill";
import { serverAccountName, type ServerNaming } from "@/lib/serverName";
import { hasPublishedAddress, linkOrigin, serverIdentity, serverOrigin, unreachedPublishedAddress } from "@/lib/serverOrigin";
import { refreshServerLists } from "@/lib/switcherLists";
import type { Session } from "@/types";
import css from "./ServiceChooser.module.css";
import { AddServerLink } from "./AddServerLink";
import { DesktopOwnSpace } from "./DesktopOwnSpace";

function hostOf(origin: string): string {
  try {
    return new URL(origin).host;
  } catch {
    return origin;
  }
}

/**
 * The service chooser's line on its server: in the app's window, this
 * computer serving — with the address other devices open it at, once it has
 * one, or that only this computer opens it; else the server the window or
 * the browser is signed in to, by the name its choice below gives it
 * (serverAccountName); and when the server doesn't answer, that it doesn't.
 * Signed in to more than one server (the app's own and a company's, or a
 * browser's accounts on other servers), the person chooses here which one
 * the chooser opens: it then starts over on that one. Each is named there as
 * settings' server accounts name it — the person's own name for it, else the
 * server's name or alias, else its host — with its workspaces beside it, as a
 * server's own name (a plant's, a host's) may not say whose it is: the other
 * servers' lists are read as the screen opens and as it comes back into
 * view (refreshServerLists), and so is this account's, whole, with its own
 * sign-in (refreshActiveProfileList). Another server is added from here
 * too (AddServerLink); in the app, signed in to a company's server first,
 * with nothing served here, this computer's own space is opened from here as
 * well (DesktopOwnSpace).
 */
export function ChooserServerStatus({ session, inApp }: { session: Session; inApp: boolean }) {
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
  const choices = [...profiles];
  for (const id of [active, ...(ownServer ? [LOCAL_PROFILE_ID] : [])]) {
    if (!choices.some((profile) => profile.id === id)) choices.push({ id } as ServerProfile);
  }
  // A company's server first, nothing served here: this computer's own space too.
  const ownSpace = !own && !profiles.some((profile) => profile.id === LOCAL_PROFILE_ID) && firstRun !== null && !firstRun.phone
    && mayStartOwnSpace(firstRun);
  const text = away
    ? t(own ? "status.ownAway" : "status.serverAway", { server })
    : own
      ? outside ? t("status.ownOutside", { address: hostOf(outside) }) : t("status.ownHere")
      : t("status.server", { server });
  return (
    <div className={css.status} data-desktop-landing-status={away ? "away" : own ? "own" : "server"}>
      <span className={css.dot} data-away={away || undefined} aria-hidden="true" />
      <span role="status">{text}</span>
      {choices.length > 1 ? (
        <select className={css.serverChoice} aria-label={t("status.choose")} value={active}
          onChange={(event) => openProfile(event.target.value, "", "/")} data-desktop-landing-servers>
          {choices.map((profile) => <option key={profile.id} value={profile.id}>{nameOf(profile)}</option>)}
        </select>
      ) : null}
      <AddServerLink />
      {ownSpace ? <DesktopOwnSpace /> : null}
    </div>
  );
}
