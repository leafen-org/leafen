// Looking after the workspace, as Slack's admin pages: its parts at the
// left, the one open beside them.
import { lazy, Suspense, useEffect, type ReactNode } from "react";

import { broadcast } from "../liveBus";
import type { Choice } from "../PeoplePicker";
import * as I from "../icons";
import { ScreenBoundary } from "../ScreenBoundary";
import type { Words } from "../words";
import { pagesOf } from "./adminCalls";
import { GROUPS, ORG_PARTS, partWord, type AdminPart } from "./parts";

const Workspaces = lazy(() => import("./Workspaces"));
const Members = lazy(() => import("./Members"));
const Groups = lazy(() => import("./Groups"));
const Invitations = lazy(() => import("./Invitations"));
const Rules = lazy(() => import("./Rules"));
const Channels = lazy(() => import("./Channels"));
const Customize = lazy(() => import("./Customize"));
const Apps = lazy(() => import("./Apps"));
const Dlp = lazy(() => import("./Dlp"));
const Barriers = lazy(() => import("./Barriers"));
const Holds = lazy(() => import("./Holds"));
const SlackPage = lazy(() => import("./SlackPage"));
const ImportPage = lazy(() => import("./ImportPage"));
const ExportPage = lazy(() => import("./ExportPage"));
const Logs = lazy(() => import("./Logs"));
const ProfileFields = lazy(() => import("./ProfileFields"));
const About = lazy(() => import("./About"));
const AnalyticsOverview = lazy(() => import("./Analytics"));
const Security = lazy(() => import("./Security"));
const AccessLogs = lazy(() => import("./AccessLogs"));
const DeleteWorkspace = lazy(() => import("./DeleteWorkspace"));
const Connections = lazy(() => import("./Connections"));
const AccountTypes = lazy(() => import("./AccountTypes"));
const AnalyticsMembers = lazy(() => import("./AnalyticsTables").then((module) => ({ default: module.AnalyticsMembers })));
const AnalyticsChannels = lazy(() => import("./AnalyticsTables").then((module) => ({ default: module.AnalyticsChannels })));

export type { AdminPart };

export type AdminShared = {
  t: Words;
  language: string;
  workspace: string;
  // The workspace these pages are of, by its ID: what they list is asked of it.
  place: string;
  me: string;
  names: Record<string, string>;
  people: Choice[];
  channels: Choice[];
  say: (text: string) => void;
  onPart: (part: AdminPart) => void;
  // Opens a channel, leaving these pages.
  onChannel: (id: string) => void;
};

// What one who doesn't look after the workspace sees of these pages: its
// analytics, but each member's. Any other part, opened by its address, says
// it is the administrators' under its own title, as the tab names it.
const MEMBERS_SEE: AdminPart[] = ["analytics", "analyticsChannels"];

export function AdminPage(props: AdminShared & { heading: string; admin: boolean; part: AdminPart; onClose: () => void; onApps: () => void }) {
  const { t } = props;
  const part = props.part;
  // What its parts ask is of the workspace they are of, the organization's of all of it.
  pagesOf(ORG_PARTS.includes(part) ? "" : props.place);
  useEffect(() => () => pagesOf(""), []);
  const theirs = props.admin || MEMBERS_SEE.includes(part);
  const groups = props.admin ? GROUPS : GROUPS.flatMap(([label, parts]) => {
    const seen = parts.filter(([id]) => MEMBERS_SEE.includes(id));
    return seen.length ? [[label, seen] as (typeof GROUPS)[number]] : [];
  });
  const shown: Record<AdminPart, ReactNode> = {
    workspaces: <Workspaces {...props} />,
    members: <Members {...props} />,
    groups: <Groups {...props} />,
    invites: <Invitations {...props} />,
    profiles: <ProfileFields {...props} />,
    rules: <Rules {...props} />,
    about: <About {...props} />,
    channels: <Channels {...props} />,
    apps: <Apps {...props} />,
    customize: <Customize {...props} />,
    holds: <Holds {...props} />,
    dlp: <Dlp {...props} />,
    barriers: <Barriers {...props} />,
    slack: <SlackPage {...props} />,
    import: <ImportPage {...props} />,
    export: <ExportPage {...props} />,
    logs: <Logs {...props} />,
    analytics: <AnalyticsOverview {...props} />,
    analyticsMembers: <AnalyticsMembers {...props} />,
    analyticsChannels: <AnalyticsChannels {...props} />,
    security: <Security {...props} />,
    accessLogs: <AccessLogs {...props} />,
    deleteWorkspace: <DeleteWorkspace {...props} />,
    connections: <Connections {...props} />,
    accountTypes: <AccountTypes {...props} />,
  };
  return (
    <div className="m-admin">
      <nav className="m-admin-nav" aria-label={t("adminTitle")}>
        <button type="button" className="m-admin-back" onClick={props.onClose}><I.ArrowLeft size={16} /> {t("adminBack")}</button>
        <strong className="m-admin-name">{props.heading}</strong>
        {groups.map(([label, parts]) => (
          <div key={label} role="group" aria-label={t(label)}>
            <h2>{t(label)}</h2>
            {parts.map(([id, word]) => <button key={id} type="button" aria-current={part === id ? "page" : undefined} onClick={() => props.onPart(id)}>{t(word)}</button>)}
          </div>
        ))}
        {props.admin && (
          <div role="group" aria-label={t("adminTools")}>
            <h2>{t("adminTools")}</h2>
            <button type="button" onClick={() => broadcast({ type: "add_emoji" })}>{t("catOwn")}</button>
            <button type="button" onClick={props.onApps}>{t("adminApps")}</button>
          </div>
        )}
      </nav>
      <div className="m-admin-part">
        {theirs ? (
          // A part that can't be drawn says so beside the list of parts, the others there to go to.
          <ScreenBoundary t={t} of={part}>
            <Suspense fallback={<div aria-busy="true" />}>{shown[part]}</Suspense>
          </ScreenBoundary>
        ) : (
          <>
            <AdminHead title={t(partWord(part))} />
            <p className="m-empty" role="status">{t("why_not_an_admin")}</p>
          </>
        )}
      </div>
    </div>
  );
}

/** A part's head: its title, and what it has at the right. */
export function AdminHead({ title, help, children }: { title: string; help?: string; children?: ReactNode }) {
  return (
    <header className="m-admin-head">
      <div>
        <h1>{title}</h1>
        {help && <p className="m-dim">{help}</p>}
      </div>
      {children}
    </header>
  );
}
