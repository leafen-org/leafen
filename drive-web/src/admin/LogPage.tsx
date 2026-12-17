// A page of the console that reads a log, as the original's audit and
// investigation page: which log, the last seven days at first, narrowed by
// its filters, a page at a time, each event opening beside the list, and
// taken out as a CSV file. Nothing here changes a log.
import { useEffect, useState, type ReactNode } from "react";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { downloadCsv } from "./csv";
import { dates, Filters, span, type Filter, type Filtered } from "./Filters";
import { Crumbs, PageFoot } from "./parts";
import { day } from "./RestoreDialog";
import { failed, usePages, type ScreenProps } from "./useAdmin";

/** An event as a log's page shows it: its cells, and all that is kept of it. */
export type LogLine = { id: string; cells: string[]; facts: [name: string, value: string][] };
/** What a log is asked: the days by the person's own clock, whose, and where a page goes on from. */
export type LogAsked = { startTime: string; endTime: string; userKey: string; pageToken: string; most: number };

/** The logs there are, each a page of its own. */
const logs: [path: string, title: MessageKey][] = [["reporting/audit/admin", "admin.log.title"], ["reporting/audit/drive", "admin.driveLog.title"], ["reporting/audit/rules", "dlp.log.title"]];

/** A moment as the original's log writes it: the clock's own time and how far it is from UTC. */
export function stamp(time: string): string {
  const at = new Date(time);
  const two = (value: number) => String(Math.floor(Math.abs(value))).padStart(2, "0");
  const apart = -at.getTimezoneOffset();
  return `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}T${two(at.getHours())}:${two(at.getMinutes())}:${two(at.getSeconds())}${apart < 0 ? "-" : "+"}${two(apart / 60)}:${two(apart % 60)}`;
}

/** The most events one file takes, as the original's export. */
const mostRows = 100_000;

export function LogPage({ path, file, filters, first, heads, wide, read, notify, open }: {
  path: string; file: string; filters: Filter[]; /** What narrows it as it opens. */ first?: Filtered; heads: { label: MessageKey; kind?: "opens" | "actor" }[]; wide?: boolean;
  read: (on: Filtered, asked: LogAsked) => Promise<{ lines: LogLine[]; next?: string }>;
} & Pick<ScreenProps, "notify" | "open">) {
  const [on, setOn] = useState<Filtered>(() => ({ date: dates(day(-7), ""), ...first }));
  const [size, setSize] = useState(50);
  const [busy, setBusy] = useState(false);
  const [shown, setShown] = useState<LogLine | null>(null);
  const title = t(logs.find(([each]) => each === path)![1]);
  const asked = (pageToken: string, most: number): LogAsked => {
    const { from, to } = span(on.date?.value);
    return {
      startTime: from && new Date(`${from}T00:00:00`).toISOString(), endTime: to && new Date(`${to}T23:59:59.999`).toISOString(), userKey: on.actor?.value ?? "all", pageToken, most,
    };
  };
  const pages = usePages<LogLine>(JSON.stringify([on, size]), (pageToken) => read(on, asked(pageToken, size)).then(({ lines, next }) => ({ rows: lines, nextPageToken: next })), notify);
  const take = async () => {
    setBusy(true);
    try {
      const rows: string[][] = [];
      let more = false;
      for (let pageToken = ""; ;) {
        const page = await read(on, asked(pageToken, 1000));
        rows.push(...page.lines.map((line) => line.facts.map(([, value]) => value)));
        if (!page.next) break;
        // Past the most a file takes, the rest is another period's export, and that is said.
        if (rows.length >= mostRows) {
          more = true;
          break;
        }
        pageToken = page.next;
      }
      more ||= rows.length > mostRows;
      if (pages.rows?.length) downloadCsv(file, [pages.rows[0].facts.map(([name]) => name), ...rows.slice(0, mostRows)]);
      if (more) notify(t("admin.log.exportCut", { count: mostRows.toLocaleString() }));
    } catch (error) {
      failed(notify)(error);
    }
    setBusy(false);
  };
  const cell = (line: LogLine, at: number): ReactNode => {
    const value = line.cells[at];
    if (heads[at].kind === "opens") return <button className="ac-link" title={value} onClick={() => setShown(line)}>{value}</button>;
    return heads[at].kind === "actor" && value ? <span className="ac-filter">{value}</span> : value;
  };
  const from = (pages.page - 1) * size;
  return (
    <>
      <Crumbs steps={[{ name: t("admin.nav.reporting") }, { name: title }]} />
      <div className="ac-page">
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <Icon name="search" size={20} />
            <select value={path} aria-label={t("admin.log.source")} onChange={(event) => open(event.target.value)}>
              {logs.map(([each, name]) => <option key={each} value={each}>{t(name)}</option>)}
            </select>
          </header>
          <p className="ac-hint"><Icon name="info" size={18} />{t("admin.log.span")}</p>
          <Filters filters={filters} on={on} change={setOn} notify={notify} />
          <p className="ac-results">
            {Boolean(pages.rows?.length) && t("admin.log.showing", { from: from + 1, to: from + pages.rows!.length })}
            <button className="ac-link" disabled={busy || !pages.rows?.length} onClick={() => void take()}>{t("admin.log.export")}</button>
          </p>
          <div className="ac-wide">
            <table className={`ac-table ac-log${wide ? " wide" : ""}`}>
              <thead><tr>{heads.map((head) => <th key={head.label}>{t(head.label)}</th>)}</tr></thead>
              <tbody>
                {pages.rows?.length === 0 && <tr><td colSpan={heads.length} className="muted">{t("admin.log.none")}</td></tr>}
                {pages.rows?.map((line) => <tr key={line.id}>{heads.map((head, at) => <td key={head.label} className={head.kind}>{cell(line, at)}</td>)}</tr>)}
              </tbody>
            </table>
          </div>
          <PageFoot pages={pages} size={size} setSize={setSize} />
        </section>
      </div>
      {shown && <Event facts={shown.facts} close={() => setShown(null)} />}
    </>
  );
}

/** One event beside the list, all that is kept of it. */
function Event({ facts, close }: { facts: LogLine["facts"]; close: () => void }) {
  useEffect(() => {
    const key = (event: KeyboardEvent) => event.key === "Escape" && close();
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, []);
  return (
    <div className="scrim ac-beside" onMouseDown={(event) => event.target === event.currentTarget && close()}>
      <aside role="dialog" aria-modal="true" aria-label={t("admin.log.details")}>
        <header><button autoFocus className="icon-button small" aria-label={t("admin.close")} onClick={close}><Icon name="close" size={20} /></button><h2>{t("admin.log.details")}</h2></header>
        <dl>{facts.filter(([, value]) => value).map(([name, value]) => <div key={name}><dt>{name}</dt><dd>{value}</dd></div>)}</dl>
      </aside>
    </div>
  );
}
