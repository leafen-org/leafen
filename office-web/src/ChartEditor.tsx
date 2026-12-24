// The chart editor, a side sheet for the chart chosen in a spreadsheet: Setup has its kind, how its series stand on
// each other, the cells it is drawn from, its labels and its series; Customize its titles, its series' colours, its
// legend and its lines, a part opened at a time. Each choice is put in the chart as it is made, one step of the undo
// list. It follows the chart chosen, and closes as none is.
import { useCallback, useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { CaretDownIcon, CaretRightIcon, CloseIcon } from "@leafen/shared-web/icons";
import { t, type MessageKey } from "./i18n";
import { ChartMark } from "./menus/chartMarks";
import { ToolMark } from "./menus/icons";
import { chartHere, chartKinds, kindOfChart, namesOf, onAxes, plain, rangeOfChart, stacking, type ChartKind, type ChartTold } from "./menus/sheetCharts";
import type { Control } from "./engineCalls";
import { Choice, ColourField, Opens, PanelHead, PartTabs, RangeField } from "./PanelParts";
import { saidOf } from "./refusals";
import "./sheet-panels.css";
import "./chart-editor.css";

type Engine = (command: string, params?: object) => Promise<unknown>;
type Seen = { chart: ChartTold; sheet: string; names: string[] };

export function ChartEditor({ control, engine, one, seen, ran, onClose }: {
  /** The editor's own engine: which chart is chosen in it. */
  control: Control & { uiInspect?: () => Promise<unknown> };
  engine: Engine;
  /** The engine for one thing done, undone at once (oneUndo.ts). */
  one: () => Engine;
  seen?: unknown; ran: () => void; onClose: () => void;
}) {
  const [now, setNow] = useState<Seen | null>(null);
  const [tab, setTab] = useState<"setup" | "customize">("setup");
  const [failed, setFailed] = useState("");
  const line = useRef<Promise<unknown>>(Promise.resolve());
  const closing = useRef(onClose);
  closing.current = onClose;
  const soon = useCallback((work: () => Promise<unknown>) => {
    line.current = line.current.then(work).catch((error: unknown) => setFailed(saidOf(error)));
  }, []);
  const read = useCallback(async () => {
    const { selectedChart } = ((await control.uiInspect?.()) ?? {}) as { selectedChart?: number | null };
    const here = typeof selectedChart === "number" ? await chartHere(engine, selectedChart) : null;
    if (!here) return closing.current();
    setNow({ ...here, names: await namesOf(engine, here.chart) });
  }, [control, engine]);
  useEffect(() => soon(read), [read, seen, soon]);
  const put = (...calls: [command: string, params: object][]) => soon(async () => {
    if (!now) return;
    setFailed("");
    const ask = one();
    try {
      for (const [command, params] of calls) await ask(command, { chart: now.chart.id, ...params });
    } finally {
      ran();
      await read();
    }
  });
  const chosen = async () => ((await engine("document.inspect")) as { selection: string }).selection;
  return (
    <aside className="comments sheet-panel chart-editor" aria-label={t("chart.editor")} onKeyDown={(event: KeyboardEvent) => event.key === "Escape" && !event.defaultPrevented && onClose()}>
      <PanelHead icon={<ToolMark name="chart" />} title={t("chart.editor")} onClose={onClose} />
      <PartTabs label={t("chart.editor")} now={tab} tabs={[["setup", t("chart.setup")], ["customize", t("chart.customize")]]} onChoose={setTab} />
      {failed && <p className="compare-failed" role="alert">{failed}</p>}
      {now && (tab === "setup" ? <Setup {...now} put={put} chosen={chosen} /> : <Customize {...now} put={put} />)}
    </aside>
  );
}

type Part = Seen & { put: (...calls: [command: string, params: object][]) => void };
/** What makes a chart a kind: its type, and its lines in curves or straight where they are lines. */
const asKind = (kind: ChartKind, was: ChartKind): [string, object][] => [
  ["chart.set", { type: kind.type, ...(kind.subtype ? { subtype: kind.subtype } : {}) }],
  ...(kind.smooth || was.smooth ? [["chart.addElement", { element: "smooth", on: Boolean(kind.smooth) }] as [string, object]] : []),
];

function Setup({ chart, sheet, names, put, chosen }: Part & { chosen: () => Promise<string> }) {
  const kind = kindOfChart(chart);
  const stacks = stacking(kind);
  const { parts } = chart;
  const labels = parts?.categories ? plain(parts.categories, sheet) : "";
  const across = onAxes(kind);
  return (
    <>
      <div className="part-field">
        <span>{t("chart.type")}</span>
        <Opens className="part-wide chart-kind" label={t("chart.typeNow", { kind: t(kind.label) })} face={<><ChartMark kind={kind.key} size={20} /><span>{t(kind.label)}</span></>}>
          {(close) => (
            <div className="chart-kinds">
              {chartKinds.map(({ label, kinds }) => (
                <section key={label} aria-label={t(label)}>
                  <h3>{t(label)}</h3>
                  <div>
                    {kinds.filter((each) => parts || !each.smooth).map((each) => (
                      <button key={each.key} type="button" aria-label={t(each.label)} title={t(each.label)} aria-pressed={each.key === kind.key}
                        onClick={() => (close(), each.key !== kind.key && put(...asKind(each, kind)))}><ChartMark kind={each.key} size={48} /></button>
                    ))}
                  </div>
                </section>
              ))}
            </div>
          )}
        </Opens>
      </div>
      {stacks.length > 0 && (
        <Choice label={t("chart.stacking")} value={kind.key} choices={stacks.map((each, at): [string, string] => [each.key, t((["chart.stackNone", "chart.stackPlain", "chart.stackFull"] as const)[at])])}
          onChoose={(key) => put(...asKind(stacks.find((each) => each.key === key)!, kind))} />
      )}
      {parts && (
        <>
          <RangeField label={t("chart.data")} value={rangeOfChart(chart, sheet)} chosen={chosen} onKeep={(range) => range && put(["chart.selectData", { range, byRows: parts.byRows }])} />
          <RangeField label={t(across ? "chart.xAxis" : "chart.labels")} value={labels} chosen={chosen} onKeep={(categories) => put(["chart.selectData", { categories }])} />
          <div className="part-field">
            <span>{t(across ? "chart.series" : "chart.values")}</span>
            <ul className="chart-series">
              {names.map((name, at) => (
                <li key={at}>
                  <i style={{ background: parts.series[at]?.color ?? undefined }} /><span>{name}</span>
                  <button type="button" className="round small" disabled={names.length < 2} aria-label={t("chart.removeSeries", { name })} title={t("chart.removeSeries", { name })}
                    onClick={() => put(["chart.selectData", { removeSeries: [at] }])}><CloseIcon size={16} /></button>
                </li>
              ))}
            </ul>
          </div>
          <label className="part-check"><input type="checkbox" checked={parts.byRows} disabled={!parts.source} onChange={() => put(["chart.switchRowColumn", {}])} />{t("chart.switch")}</label>
        </>
      )}
    </>
  );
}

function Customize({ chart, names, put }: Part) {
  const kind = kindOfChart(chart);
  const { parts } = chart;
  const [open, setOpen] = useState<string | null>(null);
  const [titled, setTitled] = useState<"title" | "xTitle" | "yTitle">("title");
  const [picked, setPicked] = useState(0);
  const series = Math.min(picked, Math.max(0, names.length - 1));
  const across = onAxes(kind);
  const title = across ? titled : "title";
  const words: Record<typeof titled, string> = { title: chart.title ?? "", xTitle: parts?.xTitle ?? "", yTitle: parts?.yTitle ?? "" };
  const check = (label: MessageKey, on: boolean, act: (on: boolean) => void) => <label className="part-check"><input type="checkbox" checked={on} onChange={(event) => act(event.target.checked)} />{t(label)}</label>;
  const tabled = ["column", "bar", "line", "area", "combo"].includes(kind.type);
  const trended = ["column", "bar", "line", "area", "scatter", "bubble"].includes(kind.type) && !["stacked", "stacked100"].includes(kind.subtype ?? "");
  const holes = [...new Set([25, 50, 75, parts?.holeSize ?? 75])].sort((one, other) => one - other);
  const folds: [string, MessageKey, ReactNode][] = [
    ["style", "chart.style", (parts || tabled) && (
      <>
        {parts && check("chart.dataLabels", parts.dataLabels, (dataLabels) => put(["chart.set", { dataLabels }]))}
        {tabled && check("chart.dataTable", Boolean(chart.dataTable), (dataTable) => put(["chart.set", { dataTable }]))}
        {parts && kind.key === "doughnut" && (
          <Choice label={t("chart.hole")} value={String(parts.holeSize)} choices={holes.map((size): [string, string] => [String(size), `${size}%`])}
            onChoose={(size) => put(["chart.set", { holeSize: Number(size) }])} />
        )}
      </>
    )],
    ["titles", "chart.titles", (
      <>
        {across && parts && <Choice hidden label={t("chart.whichTitle")} value={title} choices={[["title", t("chart.title")], ["xTitle", t("chart.xTitle")], ["yTitle", t("chart.yTitle")]]} onChoose={setTitled} />}
        <Words key={title} label={t("chart.titleWords")} value={words[title]} onKeep={(said) => put(["chart.set", { [title]: said || null }])} />
      </>
    )],
    ["series", "chart.series", parts && names.length > 0 && (
      <>
        <Choice hidden label={t("chart.whichSeries")} value={String(series)} choices={names.map((name, at): [string, string] => [String(at), name])} onChoose={(at) => setPicked(Number(at))} />
        <div className="part-field part-row"><span>{t("chart.seriesColour")}</span>
          <ColourField label={t("chart.seriesColour")} none="colour.reset" colour={parts.series[series]?.color?.slice(1) ?? null} onPick={(colour) => put(["chart.formatSelection", { series, ...(colour ? { color: `#${colour}` } : {}) }])} /></div>
        {trended && check("chart.trendline", Boolean(parts.series[series]?.trendlines), (on) => put(["chart.addElement", { element: "trendline", series, on }]))}
      </>
    )],
    ["legend", "chart.legend", parts && (
      <Choice label={t("chart.place")} value={parts.legend} choices={(["none", "top", "bottom", "left", "right"] as const).map((place): [string, string] => [place, t(`chart.legend_${place}`)])} onChoose={(legend) => put(["chart.set", { legend }])} />
    )],
    ["lines", "chart.lines", parts && across && check("chart.gridlines", parts.gridlines, (gridlines) => put(["chart.set", { gridlines }]))],
  ];
  return (
    <div className="chart-folds">
      {folds.filter(([, , inside]) => inside).map(([key, label, inside]) => (
        <section key={key}>
          <button type="button" aria-expanded={open === key} onClick={() => setOpen(open === key ? null : key)}>{open === key ? <CaretDownIcon size={18} /> : <CaretRightIcon size={18} />}{t(label)}</button>
          {open === key && <div>{inside}</div>}
        </section>
      ))}
    </div>
  );
}

/** Words kept as Enter is pressed or the box is left. */
function Words({ label, value, onKeep }: { label: string; value: string; onKeep: (said: string) => void }) {
  const [typed, setTyped] = useState(value);
  useEffect(() => setTyped(value), [value]);
  const keep = () => typed !== value && onKeep(typed);
  return (
    <label className="part-field"><span>{label}</span>
      <input value={typed} autoComplete="off" onChange={(event) => setTyped(event.target.value)} onBlur={keep} onKeyDown={(event) => event.key === "Enter" && !event.nativeEvent.isComposing && keep()} />
    </label>
  );
}
