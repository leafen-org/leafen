// A file's activity dashboard, as the original's editors show it over the
// file: its tabs down a panel at the start — who viewed it and when last, how
// many did each day, how its comments came, how its sharing changed, and
// whether the person's own views show — and a file no one else has yet says
// so in each, with Share. One who may not edit the file has the last alone.
import { useEffect, useState } from "react";
import type { DriveFile } from "../driveTypes";
import { ActivityTab } from "../files/ActivityTab";
import { useActions } from "../files/actions";
import { formatWhen, initials } from "../format";
import { Icon, type IconName } from "../icons";
import { language, t, type MessageKey } from "../i18n";
import { useOrganization } from "../share/GeneralAccess";
import { useEmailFile } from "../share/quickShare";
import { useDialogKeyboard } from "../dialogs/dialogKeyboard";
import { guideUrl } from "../shell/guide";
import { useDrive } from "../state";
import { dashboardApi, type ViewHistory } from "./dashboardApi";
import { Bars, RangeLine, topOf, type Day as Shown } from "./Trend";
import "./dashboard.css";

const tabs = {
  viewers: ["dashboard.viewers", "people"], trend: ["dashboard.viewerTrend", "trend"], comments: ["dashboard.commentTrend", "comment"],
  sharing: ["dashboard.sharing", "shareHistory"], privacy: ["dashboard.privacy", "settings"],
} satisfies Record<string, [MessageKey, IconName]>;
type Tab = keyof typeof tabs;
const all = Object.keys(tabs) as Tab[];

/** The days a trend shows, as the original's: the last week and today. */
const WEEK = 7;

export function Dashboard({ file }: { file: DriveFile }) {
  const { fail, closeDialog } = useDrive();
  const keyboard = useDialogKeyboard();
  const [history, setHistory] = useState<ViewHistory | null>(null);
  const [chosen, setTab] = useState<Tab | null>(null);
  useEffect(() => void dashboardApi.read(file.id).then(setHistory, (error) => (fail(error), closeDialog())), [file.id]);
  useEffect(() => {
    const key = (event: KeyboardEvent) => event.key === "Escape" && closeDialog();
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, [closeDialog]);
  // The window comes at the press, as the original's: till the file's history is read, with the tabs one who may edit
  // it has, the first chosen, and a spinner where the tab's own goes.
  const shown: Tab[] = !history ? (file.capabilities?.canEdit === false ? ["privacy"] : all)
    : history.canSeeDashboard ? [...(history.canSeeViews ? (["viewers", "trend"] as Tab[]) : []), "comments", "sharing", "privacy"] : ["privacy"];
  const tab = chosen && shown.includes(chosen) ? chosen : shown[0];
  return (
    <div className="scrim" onMouseDown={(event) => event.target === event.currentTarget && closeDialog()}>
      <div className="dialog dashboard" aria-label={t("dashboard.title")} {...keyboard}>
        <div className="dashboard-side">
          <h2>{t("dashboard.title")}</h2>
          <div className="dashboard-tabs" role="tablist" aria-orientation="vertical">
            {shown.map((each) => (
              <button key={each} role="tab" aria-selected={tab === each} onClick={() => setTab(each)}>
                <Icon name={tabs[each][1]} size={20} />{t(tabs[each][0])}
              </button>
            ))}
          </div>
        </div>
        <div className="dashboard-body" role="tabpanel" aria-busy={!history || undefined}>
          <button className="icon-button dashboard-close" aria-label={t("dialog.close")} title={t("dialog.close")} onClick={closeDialog}><Icon name="close" size={20} /></button>
          {!history && <span className="dialog-wait" role="progressbar" aria-label={t("app.loading")} />}
          {history && tab === "viewers" && <Viewers file={file} history={history} />}
          {history && tab === "trend" && <ViewerTrend file={file} history={history} />}
          {history && tab === "comments" && <CommentTrend file={file} history={history} />}
          {history && tab === "sharing" && <Sharing file={file} history={history} />}
          {history && tab === "privacy" && <Privacy file={file} history={history} done={setHistory} />}
        </div>
      </div>
    </div>
  );
}

/** What a tab says while the file is the person's alone, and Share. */
function Alone({ file, title, body }: { file: DriveFile; title: MessageKey; body: MessageKey }) {
  const actions = useActions();
  return (
    <div className="dashboard-alone">
      <h3>{t(title)}</h3>
      <p>{t(body)}</p>
      <button className="pill-button" onClick={() => actions.share(file)}><Icon name="lock" size={16} />{t("dashboard.share")}</button>
    </div>
  );
}

/** Whether anyone but the person has the file. */
const alone = (file: DriveFile, history: ViewHistory) => !file.shared && !history.sharedCount;

function Viewers({ file, history }: { file: DriveFile; history: ViewHistory }) {
  const organization = useOrganization();
  const email = useEmailFile();
  const [whom, setWhom] = useState<"shared" | "all">("shared");
  const [picked, setPicked] = useState<string[]>([]);
  if (alone(file, history)) return <Alone file={file} title="dashboard.alone" body="dashboard.aloneBody" />;
  // Latest first, those within the hour together by name, as the original's.
  const people = (history.viewers ?? []).filter((viewer) => (whom === "shared" ? viewer.shared || viewer.user.me : viewer.lastViewTime))
    .map((viewer) => ({ viewer, lately: lately(viewer.lastViewTime) }))
    .sort((a, b) => (a.lately && b.lately ? a.viewer.user.displayName.localeCompare(b.viewer.user.displayName) : (b.viewer.lastViewTime ?? "").localeCompare(a.viewer.lastViewTime ?? "")))
    .map(({ viewer }) => viewer);
  const addressOf = (viewer: (typeof people)[number]) => viewer.user.emailAddress ?? "";
  return (
    <>
      <div className="dashboard-whom" role="tablist">
        <button role="tab" aria-selected={whom === "shared"} onClick={() => setWhom("shared")}>{t("dashboard.sharedWith")}</button>
        <button role="tab" aria-selected={whom === "all"} onClick={() => setWhom("all")}>{t("dashboard.allIn", { organization })}</button>
      </div>
      <table className="dashboard-people">
        <thead>
          <tr>
            <th>{t("dashboard.name")}</th>
            <th>{t("dashboard.lastViewed")} <Icon name="down" size={14} /></th>
            <th>
              <button className="icon-button" aria-label={t("dashboard.emailPicked")} title={t("dashboard.emailPicked")} disabled={!file.shared}
                onClick={() => email(file, picked.length ? picked : undefined)}><Icon name="mail" size={18} /></button>
            </th>
          </tr>
        </thead>
        <tbody>
          {people.map((viewer) => (
            <tr key={viewer.user.permissionId ?? addressOf(viewer) ?? viewer.user.displayName}>
              <td><span className="avatar">{initials(viewer.user.displayName || "?")}</span>{viewer.user.me ? t("dashboard.me", { name: viewer.user.displayName }) : viewer.user.displayName}</td>
              <td>{!viewer.lastViewTime ? t("dashboard.never") : lately(viewer.lastViewTime) ? t("dashboard.withinHour") : formatWhen(viewer.lastViewTime)}</td>
              <td>
                {!viewer.user.me && addressOf(viewer) && (
                  <input type="checkbox" aria-label={t("dashboard.pick", { name: viewer.user.displayName })} checked={picked.includes(addressOf(viewer))}
                    onChange={(event) => setPicked((now) => (event.target.checked ? [...now, addressOf(viewer)] : now.filter((each) => each !== addressOf(viewer))))} />
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {(whom === "all" ? history.viewersCut : history.sharedCut) && (
        <p className="dashboard-foot">{t(whom === "all" ? "dashboard.cutAll" : "dashboard.cutShared", { count: people.length })}</p>
      )}
      <Foot note="dashboard.hiddenNote" />
    </>
  );
}

/** The line under a tab's own, with the way to read more after its words, as the original's. */
function Foot({ note }: { note: MessageKey }) {
  return (
    <p className="dashboard-foot">
      {t(note)} <a href={guideUrl()} target="_blank" rel="noreferrer">{t("share.learnMore")}</a>
    </p>
  );
}

/** Whether a view came within the last hour, which the original says as such. */
const lately = (time?: string) => Boolean(time) && Date.now() - new Date(time!).getTime() < 3_600_000;

type Day = { day: string } & Record<string, number | string | undefined>;

/** The days of the last week and today, each with what came that day. */
function week(days: Day[], parts: string[]): Shown[] {
  const known = new Map(days.map((day) => [day.day, day]));
  const today = new Date();
  return Array.from({ length: WEEK + 1 }, (_, at) => {
    const date = new Date(today.getFullYear(), today.getMonth(), today.getDate() - (WEEK - at));
    const day = known.get(date.toLocaleDateString("sv-SE"));
    return { date, values: parts.map((part) => Number(day?.[part] ?? 0)) };
  });
}

const said = (date: Date, year = false) => date.toLocaleDateString(language(), { ...(year ? { year: "numeric" } : {}), month: "long", day: "numeric" });

function ViewerTrend({ file, history }: { file: DriveFile; history: ViewHistory }) {
  const days = week(history.viewerTrend ?? [], ["viewers"]);
  // The days the bars show, narrowed by the thin line's handles: the whole week till they are moved.
  const [range, setRange] = useState<[number, number]>([0, WEEK]);
  if (alone(file, history)) return <Alone file={file} title="dashboard.alone" body="dashboard.aloneBody" />;
  const since = days[0].date;
  const viewers = history.weekViewers ?? 0;
  const [from, to] = range;
  // As the original's mark beside the sum: it tells of the day the week begins as the document's making.
  const made = t("dashboard.createdOn", { date: said(since, true) });
  return (
    <>
      <h3 className="dashboard-sum">
        {t("dashboard.since", { date: said(since, true), count: viewers })}
        <button className="icon-button dashboard-info" aria-label={made} data-tip={made}><Icon name="info" size={20} /></button>
      </h3>
      <RangeLine days={days} top={topOf(days)} from={from} to={to} onRange={(start, end) => setRange([start, end])} />
      <Bars title={t("dashboard.daily", { from: said(days[from].date, true), to: said(days[to].date, true) })} days={days.slice(from, to + 1)} parts={["dashboard.viewersCount"]} />
      <Foot note="dashboard.trendNote" />
    </>
  );
}

function CommentTrend({ file, history }: { file: DriveFile; history: ViewHistory }) {
  const days = week(history.commentTrend ?? [], ["threads", "replies"]);
  if (!(history.commentTrend ?? []).length && !history.openComments) return <Alone file={file} title="dashboard.noComments" body="dashboard.noCommentsBody" />;
  return (
    <Bars title={t("dashboard.dailyComments")} days={days} parts={["dashboard.threads", "dashboard.replies"]}>
      <p className="muted">{t("dashboard.open", { count: history.openComments ?? 0 })}</p>
    </Bars>
  );
}

function Sharing({ file, history }: { file: DriveFile; history: ViewHistory }) {
  const actions = useActions();
  if (alone(file, history)) return <Alone file={file} title="dashboard.onlyYou" body="dashboard.onlyYouBody" />;
  const count = history.sharedCount ?? 0;
  return (
    <>
      <div className="dashboard-shared">
        <span><Icon name="people" size={20} />{t("dashboard.sharedCount", { count })}</span>
        <button className="text-button" onClick={() => actions.share(file)}>{t("dashboard.manage")}</button>
      </div>
      <div className="dashboard-history"><ActivityTab id={file.id} folder={false} only="permissionChange" /></div>
    </>
  );
}

/** The person's own views, kept as they Save, as the original's. */
function Privacy({ file, history, done }: { file: DriveFile; history: ViewHistory; done: (history: ViewHistory) => void }) {
  const { fail, closeDialog, saveSettings, settings } = useDrive();
  const [everywhere, setEverywhere] = useState(history.you.allowed && history.you.everywhere);
  const [here, setHere] = useState(history.you.allowed && history.you.everywhere && history.you.here);
  const [busy, setBusy] = useState(false);
  const save = async () => {
    setBusy(true);
    try {
      if (everywhere !== history.you.everywhere) await saveSettings({ ...settings, viewHistory: everywhere });
      done(here !== history.you.here ? await dashboardApi.show(file.id, here) : await dashboardApi.read(file.id));
      closeDialog();
    } catch (error) {
      fail(error);
      setBusy(false);
    }
  };
  const row = (title: MessageKey, body: MessageKey, on: boolean, set: (on: boolean) => void, barred: boolean) => (
    <label className="dashboard-switch">
      <span><span>{t(title)}</span><span className="muted">{t(body)}</span></span>
      <input type="checkbox" role="switch" disabled={barred} checked={on} onChange={(event) => set(event.target.checked)} />
    </label>
  );
  // One who may not edit the file is told whose the history is, as the original's red band does, and keeps their own setting of it.
  return (
    <div className="dashboard-privacy">
      {!history.canSeeDashboard && <p className="dashboard-editors-only" role="note">{t("dashboard.editorsOnly")}</p>}
      {!history.you.allowed && <p className="muted">{t("dashboard.organizationOff")}</p>}
      <h3>{t("dashboard.accountSetting")}</h3>
      {row("dashboard.everywhere", "dashboard.everywhereBody", everywhere, setEverywhere, !history.you.allowed)}
      <h3>{t("dashboard.documentSetting")}</h3>
      {row("dashboard.here", "dashboard.hereBody", everywhere && here, setHere, !history.you.allowed || !everywhere)}
      <div className="dialog-actions">
        <button className="text-button" onClick={closeDialog}>{t("dialog.cancel")}</button>
        <button className="pill-button primary" disabled={busy} onClick={() => void save()}>{t("dashboard.save")}</button>
      </div>
    </div>
  );
}
