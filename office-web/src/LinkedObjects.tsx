// Tools › Linked objects, as the original's side sheet: the charts the file
// keeps linked to a spreadsheet of the drive (chartLinks.ts), each by its
// spreadsheet's name, with Update where the spreadsheet has changed since,
// and Update all at the foot; pressed, a chart is picked in the file. A chart
// taken out of the file, or whose spreadsheet is gone, isn't listed.
import { useCallback, useEffect, useState } from "react";
import { ChartIcon, CloseIcon, LinkIcon, RefreshIcon } from "@leafen/shared-web/icons";
import { chartThere, linksOf, pickChart, refill, sourceOf, unlink, type Linked, type Source } from "./chartLinks";
import { t } from "./i18n";
import "./linked-objects.css";

type Engine = (command: string, params?: object) => Promise<unknown>;
type Row = { link: Linked; source: Source };
const guide = "https://github.com/leafen-org/leafen/blob/main/docs/guide/office.md#the-editor";

export function LinkedObjects({ engine, fileId, ran, onClose }: { engine: Engine; fileId: string; ran: () => void; onClose: () => void }) {
  const [rows, setRows] = useState<Row[] | null>(null);
  const [busy, setBusy] = useState(false);
  const read = useCallback(async () => {
    const links = await linksOf(fileId).catch(() => []);
    const found: Row[] = [];
    for (const link of links) {
      const source = await sourceOf(link.sheet);
      // A chart no longer in the file is let go of, as the original's list loses it.
      const there = !source.gone && (await chartThere(engine, link, links).catch(() => false));
      if (there) found.push({ link, source });
      else if (!source.gone) void unlink(fileId, link.key).catch(() => undefined);
    }
    setRows(found);
  }, [engine, fileId]);
  useEffect(() => void read(), [read]);
  const stale = (rows ?? []).filter(({ link, source }) => source.version && source.version !== link.seen);
  const update = async (which: Row[]) => {
    setBusy(true);
    // Each finds its chart among the others' as they are by then.
    let links = (rows ?? []).map(({ link }) => link);
    for (const { link } of which) {
      const now = await refill(engine, fileId, link, links).catch(() => null);
      if (now) links = links.map((one) => (one.key === now.key ? now : one));
    }
    ran();
    setBusy(false);
    await read();
  };
  const pick = (link: Linked) => void pickChart(engine, link, (rows ?? []).map((row) => row.link)).then(ran, () => undefined);
  return (
    <aside className="comments sheet-panel linked-objects" aria-label={t("linked.title")}>
      <div className="comments-head">
        <LinkIcon size={20} />
        <h2>{t("linked.title")}</h2>
        <button className="round small" aria-label={t("linked.refresh")} title={t("linked.refresh")} onClick={() => (setRows(null), void read())}><RefreshIcon /></button>
        <button className="round small" aria-label={t("theme.closeSheet")} title={t("theme.closeSheet")} onClick={onClose}><CloseIcon /></button>
      </div>
      {rows && !rows.length ? (
        <div className="linked-none">
          <h3>{t("linked.noneTitle")}</h3>
          <p>{t("linked.none")}</p>
          <a href={guide} target="_blank" rel="noreferrer noopener">{t("settings.learnMore")}</a>
        </div>
      ) : (
        <div className="linked-list">
          {(rows ?? []).map((row) => (
            <div key={row.link.key} className="linked-card" role="button" tabIndex={0}
              onClick={() => pick(row.link)} onKeyDown={(event) => event.key === "Enter" && pick(row.link)}>
              <ChartIcon size={20} />
              <span className="linked-words"><strong>{row.source.name}</strong><small>{t("linked.kind")}</small></span>
              {stale.includes(row) && (
                <button type="button" className="pill text" aria-label={t("linked.updateChart")} disabled={busy}
                  onClick={(event) => (event.stopPropagation(), void update([row]))}>{t("linked.update")}</button>
              )}
            </div>
          ))}
        </div>
      )}
      {stale.length > 0 && (
        <div className="linked-foot">
          <small>{t("linked.updates", { n: stale.length })}</small>
          <button type="button" className="pill primary" disabled={busy} onClick={() => void update(stale)}>{t("linked.updateAll")}</button>
        </div>
      )}
    </aside>
  );
}
