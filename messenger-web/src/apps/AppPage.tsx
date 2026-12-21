// An app as whoever looks after it sets it up, as Slack's app settings: a
// list of pages at the left — its settings (Basic Information,
// Collaborators, Socket Mode, Install App) and its features (App Home,
// Agents, Work Object Previews, Workflow Steps, Org Level Apps, Incoming Webhooks, Interactivity &
// Shortcuts, Slash Commands, OAuth & Permissions, Event Subscriptions, App
// Manifest) — and the page chosen. Every page changes the app through its
// manifest or the methods its tokens and secrets have.
import { useCallback, useEffect, useState, type ReactNode } from "react";

import { callMethod } from "../api";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { useLive } from "../liveBus";
import type { Choice } from "../PeoplePicker";
import { Avatar } from "../ui";
import type { Word, Words } from "../words";
import type { OwnApp } from "./model";
import { Agents, WorkObjects } from "./settings/Agents";
import { Basics, Collaborators } from "./settings/Basics";
import { AppHome, Commands, Steps } from "./settings/Features";
import { Install, OrgLevel, SocketMode } from "./settings/Install";
import { InteractivityPage } from "./settings/Interactivity";
import { ManifestPage } from "./settings/Manifest";
import { Events, Hooks, Permissions } from "./settings/Oauth";
import type { PageProps } from "./settings/parts";

type Shared = { t: Words; language: string; people: Choice[]; channels: Choice[]; say: (text: string) => void };

type Page = "general" | "collaborators" | "socket" | "install" | "home" | "agents" | "previews" | "steps" | "org" | "hooks" | "interactivity" | "commands" | "oauth" | "events" | "manifest";

/** The pages, in Slack's order, under its two headings. */
const PAGES: [Word, [Page, Word, (props: PageProps) => ReactNode][]][] = [
  ["appSettingsGroup", [
    ["general", "appBasics", Basics],
    ["collaborators", "appLookedAfter", Collaborators],
    ["socket", "appSocketPage", SocketMode],
    ["install", "appInstallPage", Install],
  ]],
  ["appFeaturesGroup", [
    ["home", "appHomePage", AppHome],
    ["agents", "appAgentsPage", Agents],
    ["previews", "appWorkObjects", WorkObjects],
    ["steps", "appSteps", Steps],
    ["org", "appOrgPage", OrgLevel],
    ["hooks", "appHooks", Hooks],
    ["interactivity", "appInteractivityPage", InteractivityPage],
    ["commands", "appCommands", Commands],
    ["oauth", "appOauthPage", Permissions],
    ["events", "appEvents", Events],
    ["manifest", "appManifest", ManifestPage],
  ]],
];

export function AppPage(props: Shared & { id: string; onClose: () => void }) {
  const { t, id } = props;
  const [app, setApp] = useState<OwnApp | null>(null);
  const [why, setWhy] = useState("");
  const [page, setPage] = useState<Page>("general");
  // The tokens and addresses made here, shown this once: kept with the page,
  // whatever is read or drawn again, until it is left.
  const [made, setMade] = useState<Record<string, string>>({});
  const load = useCallback(async () => {
    const answer = await callMethod("apps.info", { app_id: id });
    if (answer.ok) {
      setApp(answer.app as OwnApp);
      setWhy("");
    } else setWhy(answer.error);
  }, [id]);
  useEffect(() => {
    setApp(null);
    setWhy("");
    setMade({});
    setPage("general");
    void load();
  }, [load]);
  useLive((event) => {
    if (event.type === "apps_changed" || event.type === "hello") void load();
  });
  // A read that failed with nothing read yet says why in the page's place;
  // one that failed after leaves what was read, with why and a way to read
  // again.
  // One that isn't there says so, as a page that can't be found: trying again won't find it.
  if (why && !app) return (
    <div className="m-page m-wf-page">
      <p role="alert">{whyWords(t, why)}</p>
      {why === "invalid_app_id"
        ? <button type="button" className="m-outline" onClick={props.onClose}>{t("kitBack")}</button>
        : <button type="button" className="m-outline" onClick={() => void load()}>{t("tryAgain")}</button>}
    </div>
  );
  if (!app) return <div className="m-page m-wf-page" aria-busy="true" />;
  const keep = (answer: Record<string, unknown> | null, names: string[]) => {
    if (answer) setMade((now) => ({ ...now, ...Object.fromEntries(names.flatMap((name) => (answer[name] ? [[name, String(answer[name])]] : []))) }));
  };
  const shown = PAGES.flatMap(([, pages]) => pages).find(([one]) => one === page)!;
  const Shown = shown[2];
  return (
    <div className="m-page m-wf-page">
      <div className="m-page-head">
        <button type="button" className="m-icon-button" aria-label={t("kitBack")} onClick={props.onClose}><I.ArrowLeft size={18} /></button>
        <h1>{app.name}</h1>
      </div>
      {app.manifest ? (
        <div className="m-app-settings">
          <nav className="m-app-nav" aria-label={t("appSettingsNav", { app: app.name })}>
            {PAGES.map(([heading, pages]) => (
              <div key={heading} className="m-app-nav-group">
                <h3>{t(heading)}</h3>
                {pages.map(([one, word]) => (
                  <button key={one} type="button" aria-current={one === page ? "page" : undefined} onClick={() => setPage(one)}>{t(word)}</button>
                ))}
              </div>
            ))}
          </nav>
          <div className="m-app-page">
            <h2 className="m-app-page-title">{t(shown[1])}</h2>
            {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)} <button type="button" className="m-plain m-small" onClick={() => void load()}>{t("tryAgain")}</button></p>}
            <Shown key={`${page}-${app.id}`} {...props} app={app} reload={load} made={made} keep={keep} />
          </div>
        </div>
      ) : (
        <p>{app.description || t("appSaysNothing")}</p>
      )}
    </div>
  );
}

/** An app's picture beside its name, its first letter where it has none. */
export function AppMark({ app, size }: { app: { id: string; name: string; image?: string }; size: number }) {
  return app.image ? <img className="m-avatar" src={app.image} alt="" width={size} height={size} /> : <Avatar name={app.name} size={size} />;
}
