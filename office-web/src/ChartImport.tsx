// Insert › Chart › From spreadsheet's second window, as the original's Import
// chart: the spreadsheet chosen, its charts to choose one of, whether the one
// put in stays linked to the spreadsheet, and Back to choose another.
import { useEffect, useState } from "react";
import { ChartPicture } from "./ChartPicture";
import { t } from "./i18n";
import { chartsOf, type SheetChart } from "./sheetCharts";
import "./chart-import.css";

export function ChartImport({ name, bytes, onBack, onClose, onImport }: {
  name: string;
  bytes: Uint8Array;
  onBack: () => void;
  onClose: () => void;
  onImport: (chart: SheetChart, at: number, linked: boolean) => void;
}) {
  const [charts, setCharts] = useState<SheetChart[] | null>(null);
  const [chosen, setChosen] = useState<number | null>(null);
  const [linked, setLinked] = useState(true);
  useEffect(() => void chartsOf(bytes).then(setCharts, () => setCharts([])), [bytes]);
  return (
    <div className="scrim">
      <div className="dialog chart-import" role="dialog" aria-modal="true" aria-labelledby="chart-import-title" onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}>
        <h2 id="chart-import-title">{t("chartImport.title")}</h2>
        <p className="chart-import-file"><SheetMark /> {name}</p>
        {charts === null ? <div className="chart-import-loading" role="progressbar" aria-label={t("chartImport.loading")} />
          : !charts.length ? <p className="chart-import-none">{t("chartImport.none")}</p>
          : (
            <div className="chart-import-list">
              {charts.map((chart, at) => (
                <button key={at} type="button" role="checkbox" aria-checked={chosen === at} className="chart-import-tile" onClick={() => setChosen(at)}
                  onDoubleClick={() => onImport(chart, at, linked)}>
                  <ChartPicture chart={chart} />
                  <span>{chart.title}</span>
                </button>
              ))}
            </div>
          )}
        <label className="chart-import-link">
          <input type="checkbox" checked={linked} onChange={(event) => setLinked(event.target.checked)} />
          <span>{t("chartImport.link")}</span>
        </label>
        <div className="chart-import-buttons">
          <button type="button" className="pill text" onClick={onBack}>{t("chartImport.back")}</button>
          <span />
          <button type="button" className="pill text" onClick={onClose}>{t("home.cancel")}</button>
          <button type="button" className="pill primary" disabled={chosen === null || !charts?.[chosen]}
            onClick={() => chosen !== null && charts?.[chosen] && onImport(charts[chosen], chosen, linked)}>{t("chartImport.import")}</button>
        </div>
      </div>
    </div>
  );
}

/** A spreadsheet's mark beside its name, as the original's. */
const SheetMark = () => (
  <svg width="20" height="20" viewBox="0 0 20 20" aria-hidden>
    <rect className="chart-import-sheet" x="2" y="2" width="16" height="16" rx="2" />
    <path className="chart-import-sheet-lines" d="M6 7h8M6 10h8M6 13h8M9 7v7" strokeWidth="1.4" />
  </svg>
);
