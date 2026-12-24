// The rail's "에이전트 및 도구" tab: in the sidebar's place its list — the
// workflows and those edited lately — and beside it the workflows there are,
// templates to begin with and those one manages; or one open in its builder, or
// what it did (RunLog.tsx).
import { lazy, Suspense, useEffect, useState, type ReactNode } from "react";

import { callMethod } from "../api";
import { useMakesWorkflows } from "../guest";
import * as I from "../icons";
import type { Offers } from "../kit/useOffers";
import { broadcast, useLive } from "../liveBus";
import { ScreenBoundary } from "../ScreenBoundary";
import { Under } from "../Under";
import { useRead } from "../useRead";
import type { Place } from "../sidebar";
import type { Word, Words } from "../words";
import type { Workflow } from "./model";
import { WorkflowCards } from "./WorkflowList";
import { WorkflowMark } from "./WorkflowMark";
import { WorkflowsMore } from "./WorkflowsMore";

const Builder = lazy(() => import("./Builder").then((module) => ({ default: module.Builder })));
const Templates = lazy(() => import("./Templates"));
const AppsPage = lazy(() => import("../apps/AppsPage"));
const AgentsPage = lazy(() => import("./AgentsPage"));
const RunLog = lazy(() => import("./RunLog").then((module) => ({ default: module.RunLog })));

export async function readWorkflows() {
  const answer = await callMethod("workflows.list");
  return answer.ok ? { items: answer.workflows as Workflow[], next: "" } : { why: answer.error };
}

// What builds a workflow, offered only to who builds them (guest.ts) — the
// tab is drawn outside the people it would ask.
function Making({ children }: { children: ReactNode }) {
  return useMakesWorkflows() ? children : null;
}

type Tab = "all" | "templates" | "mine";
const TABS: [Tab, Word][] = [["all", "all"], ["templates", "wfTemplates"], ["mine", "wfManaged"]];

export function useWorkflowsTab(o: {
  t: Words;
  language: string;
  // Everyone who may be picked, and what anyone is called.
  people: { id: string; name: string }[];
  names: Record<string, string>;
  channels: { id: string; name: string }[];
  // The channels a workflow's steps may name: one's own of every workspace,
  // a name two go by with the workspace's after it.
  picks: { id: string; name: string; placeName?: string }[];
  say: (text: string) => void;
  offers: Offers;
  // The workspace's name — its organization's, where the reader is in more than one of it —, as the list says none of its workflows are made yet.
  place: string;
  // Goes to the conversation with an app.
  onTalk: (bot: string, name: string) => void;
  // The reader, and the workspace's ID, for the ⋮'s way to its workflow
  // permissions.
  me: string;
  team: string;
  // The reader's workspaces, where an app may be made.
  places: Place[];
}) {
  const { t } = o;
  const [on, setOn] = useState(false);
  // The workflow in its builder, "" for the list; "apps" for the apps, or
  // the one being set up; "agents" for the apps one talks with.
  const [open, setOpenID] = useState("");
  const setOpen = (id: string) => (setLogOf(""), setOpenID(id));
  const [tab, setTab] = useState<Tab>("all");
  const [find, setFind] = useState("");
  // The workflow whose log is shown in its place.
  const [logOf, setLogOf] = useState("");
  const inApps = open === "apps" || open.startsWith("A");
  const [menu, setMenu] = useState(false);
  // "+" makes a workflow and, where an agent works in code channels, a code channel too.
  const codes = o.offers.apps.some((app) => app.is_installed && app.code_channels && app.bot_user);
  const [adding, setAdding] = useState(false);
  const read = useRead<Workflow>(on ? "workflows" : "", readWorkflows);
  useLive((event) => {
    if (on && event.type === "workflows_changed") read.reload();
  });
  // One just made is among those edited lately as it opens, and a name changed in the builder shows as it is left.
  useEffect(() => {
    if (on && read.known && (!open || (open.startsWith("W") && !read.items.some((one) => one.id === open)))) read.reload();
  }, [open]);
  const wanted = find.trim().toLowerCase();
  const recent = read.items.filter((one) => one.can_manage && one.title.toLowerCase().includes(wanted)).sort((a, b) => b.updated - a.updated).slice(0, 20);
  const make = async () => {
    const { makeWorkflow } = await import("./Builder");
    const id = await makeWorkflow(t("wfUntitled"));
    if (id) setOpen(id);
  };
  const list = on ? (
    <div className="m-dms">
      <div className="m-dms-head">
        <h1>{t("agentsAndTools")}</h1>
        {codes ? (
          <span className="m-menu-holder">
            <button type="button" className="m-icon-button" aria-label={t("codeNew")} title={t("codeNew")} aria-haspopup="menu" aria-expanded={adding} onClick={() => setAdding(!adding)}><I.Plus size={18} /></button>
            {adding && (
              <Under label={t("codeNew")} role="menu" onClose={() => setAdding(false)}>
                <button type="button" role="menuitem" onClick={() => (setAdding(false), broadcast({ type: "open_code_new" }))}><I.Code size={18} /><span>{t("codeChannelMake")}</span></button>
                <Making><button type="button" role="menuitem" onClick={() => (setAdding(false), void make())}><I.Workflow size={18} /><span>{t("wfNew")}</span></button></Making>
              </Under>
            )}
          </span>
        ) : (
          <Making><button type="button" className="m-icon-button" aria-label={t("wfNew")} title={t("wfNew")} onClick={() => void make()}><I.Plus size={18} /></button></Making>
        )}
      </div>
      <label className="m-dms-find">
        <I.Filter size={14} />
        <input value={find} placeholder={t("wfFilterRecent")} onChange={(event) => setFind(event.target.value)} />
      </label>
      <div className="m-files-nav" role="list">
        <button type="button" role="listitem" data-leads aria-current={open === "agents"} onClick={() => setOpen("agents")}><I.Robot size={16} />{t("wfAllAgents")}</button>
        <button type="button" role="listitem" data-leads aria-current={!open} onClick={() => setOpen("")}><I.Workflow size={16} />{t("wfWorkflows")}</button>
        <button type="button" role="listitem" data-leads aria-current={inApps} onClick={() => setOpen("apps")}><I.Apps size={16} />{t("apps")}</button>
      </div>
      {recent.length > 0 && <h2 className="m-wf-recent">{t("wfEditedLately")}</h2>}
      <div className="m-files-nav" role="list">
        {recent.map((one) => (
          <button key={one.id} type="button" role="listitem" data-leads aria-current={open === one.id} onClick={() => setOpen(one.id)}>
            <WorkflowMark workflow={one} size={20} />
            <span className="m-files-nav-name">{one.title}</span>
          </button>
        ))}
      </div>
    </div>
  ) : undefined;
  const shared = { t, language: o.language, people: o.people, names: o.names, channels: o.channels, say: o.say };
  // What is open says it couldn't be drawn in its place, the tab's others there to go to (the templates under
  // the list's tabs); a run's log over the screen.
  const page = on ? (
    <>
      <ScreenBoundary t={t} of={open}>
        <Suspense fallback={<div className="m-page" aria-busy="true" />}>
          {open === "agents" ? (
            <AgentsPage t={t} offers={o.offers} onFind={() => setOpen("apps")} onTalk={(bot, name) => (setOn(false), o.onTalk(bot, name))} />
          ) : inApps ? (
            <AppsPage t={t} language={o.language} offers={o.offers} people={o.people} channels={o.channels} open={open === "apps" ? "" : open}
              places={o.places} team={o.team} place={o.place}
              say={o.say} onOpen={(id) => setOpen(id || "apps")} onTalk={(bot, name) => (setOn(false), o.onTalk(bot, name))} />
          ) : logOf ? (
            <RunLog key={logOf} t={t} language={o.language} id={logOf} names={o.names} onClose={() => setLogOf("")} />
          ) : open ? (
            <Builder key={open} {...shared} channels={o.picks} id={open} onClose={() => setOpen("")} onOpen={setOpen} onLog={() => setLogOf(open)} />
          ) : (
            <div className="m-page m-wf-page">
              <div className="m-page-head m-wf-list-head">
                <h1>{t("wfWorkflows")}</h1>
                <Making><span className="m-menu-holder">
                  <button type="button" className="m-green" aria-expanded={menu} onClick={() => setMenu(!menu)}><I.Plus size={14} /> {t("wfNewItem")}</button>
                  {menu && (
                    <Under label={t("wfNewItem")} onClose={() => setMenu(false)}>
                      <div role="menu">
                        <button type="button" role="menuitem" onClick={() => (setMenu(false), void make())}><I.Workflow size={16} /><span>{t("wfBuild")}</span></button>
                        <button type="button" role="menuitem" onClick={() => (setMenu(false), setTab("templates"))}><I.Apps size={16} /><span>{t("wfFromTemplate")}</span></button>
                      </div>
                    </Under>
                  )}
                </span></Making>
                <WorkflowsMore t={t} me={o.me} team={o.team} />
              </div>
              <div className="m-tabs" role="tablist">
                {TABS.map(([one, word]) => {
                  const button = <button key={one} type="button" role="tab" aria-selected={tab === one} onClick={() => setTab(one)}>{t(word)}</button>;
                  return one === "templates" ? <Making key={one}>{button}</Making> : button;
                })}
              </div>
              {tab === "templates"
                ? <ScreenBoundary t={t}><Templates {...shared} channels={o.picks} onMade={setOpen} onManage={() => setTab("mine")} /></ScreenBoundary>
                : <WorkflowCards key={tab} {...shared} channels={o.picks} read={read} mine={tab === "mine"} place={o.place} onOpen={setOpen} onLog={setLogOf} onNew={() => void make()}
                  onTemplates={() => setTab("templates")} onManage={() => setTab("mine")} />}
            </div>
          )}
        </Suspense>
      </ScreenBoundary>
    </>
  ) : undefined;
  return {
    on,
    open,
    list,
    page,
    show: (id = "", log = false) => (setOn(true), setOpenID(id), setLogOf(log ? id : "")),
    hide: () => setOn(false),
  };
}
