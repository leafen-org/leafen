// An app's own place: its home as it drew it for its reader, its messages,
// and what it is (its Home, Messages and About tabs).
import { useContext, useEffect, useRef, useState, type ReactNode } from "react";

import { callMethod } from "../api";
import type { AppObject } from "../appsWire.generated";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { broadcast, useLive } from "../liveBus";
import type { Words } from "../words";
import { AppConnect } from "./AppConnect";
import { Blocks } from "./Blocks";
import { KitContext } from "./context";
import type { View } from "./model";
import { PeopleContext } from "../usePeople";
import { KitPlaceContext, SCREEN } from "./screen";
import { useKitState } from "./useKitState";

// What it is, its standardized sign-in (AppConnect.tsx) and an agent's
// Messages tab (AgentIntro.tsx).
export type AppInfo = AppObject;
export type AppPlace = "home" | "messages" | "history" | "about";

// The tab asked for from outside its conversation (its card's About), taken as it opens.
let wanted: { app: string; tab: AppPlace } | null = null;
/** Opens an app at a tab: its conversation, opened with this, shows it. */
export function wantAppTab(app: string, tab: AppPlace) {
  wanted = { app, tab };
  broadcast({ type: "app_tab" });
}

/** The app a conversation with a bot is with, and which of its tabs is open:
 * the app named on its bot's profile, or the installed app whose bot it is
 * (a guest knows no bot outside their conversations). It opens at its
 * messages where some wait to be read, else at its home. */
export function useAppPlace(bot: string, waiting = false) {
  const users = useContext(PeopleContext).users;
  const offers = useContext(KitPlaceContext)?.offers;
  const app = (bot && (users[bot]?.profile?.api_app_id || offers?.apps.find((one) => one.bot_user === bot)?.id)) || "";
  const [info, setInfo] = useState<AppInfo | null>(null);
  const [tab, setTab] = useState<AppPlace>("messages");
  // Whether something waited as it opened: read, it stays where it is.
  const waits = useRef(waiting);
  const take = (id: string) => {
    if (wanted?.app !== id) return "";
    const { tab } = wanted;
    wanted = null;
    return tab;
  };
  useLive((event) => {
    const asked = event.type === "app_tab" && info ? take(info.id) : "";
    if (asked) setTab(asked);
  });
  useEffect(() => {
    waits.current = waiting;
    setInfo(null);
    if (!app) return;
    let alive = true;
    void callMethod("apps.info", { app_id: app }).then((answer) => {
      if (!alive || !answer.ok) return;
      const found: AppInfo = answer.app;
      setInfo(found);
      setTab(take(found.id) || (found.home && !found.assistant && !waits.current ? "home" : "messages"));
    });
    return () => {
      alive = false;
    };
  }, [app]);
  return { info, tab: app ? tab : ("messages" as AppPlace), setTab };
}

export function AppTabs({ t, info, tab, onTab }: { t: Words; info: AppInfo; tab: AppPlace; onTab: (tab: AppPlace) => void }) {
  type Tab = [AppPlace, string, typeof I.Home];
  const tabs: Tab[] = [...(info.home ? [["home", t("appHome"), I.Home] as Tab] : []),
    ["messages", t(info.assistant ? "talkNow" : "appMessages"), I.Bubbles], ...(info.assistant ? [["history", t("talkHistory"), I.History] as Tab] : []), ["about", t("appAbout"), I.Info]];
  return (
    <div className="m-kit-tabs" role="tablist" aria-label={info.name} data-view-head="">
      {tabs.map(([id, words, Mark]) => <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => onTab(id)}><Mark size={16} />{words}</button>)}
      {info.user_connections && <span className="m-kit-tabs-end"><AppConnect t={t} app={info.id} /></span>}
    </div>
  );
}

export function AppAbout({ t, info }: { t: Words; info: AppInfo }): ReactNode {
  return (
    <div className="m-kit-about">
      <h2>{info.name}</h2>
      <p>{info.long_description || info.description || <span className="m-dim">{t("appSaysNothing")}</span>}</p>
    </div>
  );
}

export function AppHome({ t, info }: { t: Words; info: AppInfo }) {
  const [view, setView] = useState<View | null>(null);
  const [why, setWhy] = useState("");
  const [read, setRead] = useState(false);
  useEffect(() => {
    let alive = true;
    setView(null);
    setRead(false);
    void callMethod("apps.home.open", { app_id: info.id, tab: "home", screen: SCREEN }).then((answer) => {
      if (!alive) return;
      setRead(true);
      if (!answer.ok) setWhy(answer.error);
      // Drawn anew while it was read, the newer stays.
      else setView((now) => now ?? (answer.view as View | undefined) ?? null);
    });
    return () => {
      alive = false;
    };
  }, [info.id]);
  useLive((event) => {
    const drawn = event.view as View | undefined;
    if (event.type === "view_updated" && drawn?.type === "home" && drawn.app_id === info.id) setView(drawn);
  });
  if (why) return <p className="m-kit-none" role="alert">{whyWords(t, why)}</p>;
  if (!view) return read ? <p className="m-kit-none m-dim">{t("appHomeEmpty", { name: info.name })}</p> : <p className="m-kit-none m-dim" role="status">{t("kitLoading")}</p>;
  return <Drawn key={view.id} view={view} />;
}

function Drawn({ view }: { view: View }) {
  const { kit } = useKitState({ at: { view_id: view.id }, blocks: view.blocks });
  if (!kit) return null;
  return <KitContext.Provider value={kit}><div className="m-kit-home"><Blocks blocks={view.blocks} /></div></KitContext.Provider>;
}
