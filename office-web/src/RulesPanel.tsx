// Format › Conditional formatting, a side sheet: the sheet's rules, the first to hold first, each by its look, what it
// asks and its cells, moved up and down, changed and taken away; and one being made or changed — a single look over
// what a condition asks, a colour scale, or bars —, drawn in the sheet as it is written. Opened over cells that no rule
// is of, it begins with a new one. What is written is one step of the undo list, however often it is changed before
// Done: each change takes the one before it back. Cancel takes it back too, and leaves the sheet as it was.
import { useCallback, useEffect, useRef, useState, type KeyboardEvent } from "react";
import { PlusIcon, TrashIcon } from "@leafen/shared-web/icons";
import { together, type Call } from "./engineCalls";
import { t, type MessageKey } from "./i18n";
import { numberMarks } from "./menus/localesUnheld";
import { ToolMark } from "./menus/icons";
import { rangeOf } from "./menus/sheetCells";
import {
  alike, conditions, conditionWords, draftOf, fresh, lacking, looks, madeOf, readOf, rulesOf, saidOfRule, scales, shownColour, stopsOf, styleOf, valuesOf,
  type Condition, type Draft, type Look, type PointKind, type Rule, type Stop, type Ways,
} from "./menus/sheetRules";
import type { ToolIcon } from "./menus/types";
import { bookTheme } from "./menus/sheetTheme";
import { wordsRead } from "./menus/wordsRead";
import { Choice, ColourField, keysToPanel, Opens, PanelHead, PartTabs, RangeField } from "./PanelParts";
import { saidOf } from "./refusals";

type Engine = (command: string, params?: object) => Promise<unknown>;
type Sheet = { sheets: { name: string }[]; activeSheet: number; selection: string };
/** What was put in the sheet last for the rule being written: the undo list after it. */
type Put = { history: string };

const points: [PointKind, MessageKey][] = [["num", "rule.pointNumber"], ["percent", "rule.pointPercent"], ["percentile", "rule.pointPercentile"], ["formula", "rule.pointFormula"]];
const marks: [keyof Look & ("bold" | "italic" | "underline" | "strike"), ToolIcon, MessageKey][] = [
  ["bold", "bold", "format.bold"], ["italic", "italic", "format.italic"], ["underline", "underline", "format.underline"], ["strike", "strike", "format.strike"]];
const css = (look: Look) => ({
  color: look.text ? `#${look.text}` : undefined, background: look.fill ? `#${look.fill}` : undefined, fontWeight: look.bold ? 700 : undefined, fontStyle: look.italic ? "italic" : undefined,
  textDecoration: [look.underline && "underline", look.strike && "line-through"].filter(Boolean).join(" ") || undefined,
});
/** A rule as it was, to be written again as it is told. */
const wasOf = (rule: Rule, ways: Ways) => {
  const made = draftOf(rule, ways)!;
  return { range: made.range, rule: madeOf(made, ways) };
};
const across = (colours: string[]) => ({ background: `linear-gradient(to right, ${colours.map((colour) => `#${colour}`).join(", ")})` });

/** Whether two ranges, or lists of them, have a cell in common. */
function meet(one: string, other: string): boolean {
  return one.split(",").some((a) => other.split(",").some((b) => {
    const [first, second] = [rangeOf(a), rangeOf(b)];
    return first.from[0] <= second.to[0] && second.from[0] <= first.to[0] && first.from[1] <= second.to[1] && second.from[1] <= first.to[1];
  }));
}

export function RulesPanel({ engine, seen, ran, onClose }: { engine: Engine; seen?: unknown; ran: () => void; onClose: () => void }) {
  const [{ rules, ways }, setRead] = useState<{ rules: Rule[]; ways: Ways }>({ rules: [], ways: { theme: [], point: ".", days: new Map() } });
  const [draft, setDraft] = useState<{ at: number | null; made: Draft } | null>(null);
  const [failed, setFailed] = useState("");
  const put = useRef<Put | null>(null);
  const sheet = useRef<string | null>(null);
  const began = useRef(false);
  const line = useRef<Promise<unknown>>(Promise.resolve());
  const wanted = useRef(0);
  /** Whether the engine took what is written last. */
  const taken = useRef(true);
  /** One thing after another, as each looks at what the one before it left. */
  const soon = useCallback((work: () => Promise<unknown>) => {
    line.current = line.current.then(work).catch((error: unknown) => setFailed(saidOf(error)));
    return line.current;
  }, []);

  const read = useCallback(async () => {
    const [theme, { region }] = await Promise.all([bookTheme(engine), wordsRead({ execute: engine })]);
    const now = await rulesOf(engine, theme.colours, region ? numberMarks(region).decimal : ".");
    setRead(now);
    return now;
  }, [engine]);
  // The boxes in place of the list, or the list again: the keys go on in it, where they are what it is done by.
  const writing = Boolean(draft);
  const wrote = useRef(false);
  useEffect(() => {
    if (wrote.current !== writing) keysToPanel();
    wrote.current = writing;
  }, [writing]);
  const chosen = useCallback(async () => ((await engine("document.inspect")) as Sheet).selection, [engine]);
  const history = useCallback(async () => JSON.stringify(await engine("history.list", {}).catch(() => null)), [engine]);

  // Opened, or another sheet shown: its rules, and over cells that none is of, a new one begun. Otherwise what is written waits.
  useEffect(() => {
    void soon(async () => {
      const { sheets, activeSheet, selection } = (await engine("document.inspect")) as Sheet;
      const name = sheets[activeSheet]?.name ?? "";
      if (began.current && sheet.current === name) return void (put.current || (await read()));
      const first = !began.current;
      [began.current, sheet.current, put.current] = [true, name, null];
      setDraft(null);
      const now = await read();
      if (first && !now.rules.some(({ ranges }) => meet(ranges.join(","), selection))) begin(null, fresh(selection));
    });
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [engine, seen, read, soon]);

  /** What was put in the sheet for the rule being written taken back, where nothing was done after it. */
  const takeBack = async (): Promise<Call[]> => (put.current && put.current.history === (await history()) ? [["edit.undo", {}]] : []);
  const show = (at: number | null, made: Draft) => {
    setDraft({ at, made });
    setFailed("");
    const mine = (wanted.current += 1);
    void soon(async () => {
      if (mine !== wanted.current) return;
      const [back, told] = await Promise.all([takeBack(), wordsRead({ execute: engine })]);
      // Something is still asked for: nothing is drawn of it meanwhile.
      const next = lacking(made, ways) ? null : madeOf(made, ways);
      // Something else was done since: the rule put then is changed where it is.
      const there = put.current && !back.length ? (at ?? 0) : at;
      const rule: Call[] = !next ? [] : there === null ? [["home.conditionalFormat", { range: made.range, rule: next, ...told }]] : [["home.manageRules", { edit: there, range: made.range, rule: next, ...told }]];
      if (back.length) put.current = null;
      taken.current = !next;
      try {
        await together({ execute: engine }, [...back, ...rule]);
        if (next) [put.current, taken.current] = [{ history: await history() }, true];
      } finally {
        ran();
      }
    });
  };
  const begin = (at: number | null, made: Draft) => ([put.current, taken.current] = [null, true], at === null ? show(at, made) : (setFailed(""), setDraft({ at, made })));
  const change = (more: Partial<Draft>) => draft && show(draft.at, { ...draft.made, ...more });
  const done = () => {
    if (!draft) return;
    const lacks = lacking(draft.made, ways);
    if (lacks) return setFailed(t(lacks));
    void soon(async () => {
      // One the engine refused stays open, what is wrong said under it.
      if (!taken.current) return;
      put.current = null;
      setDraft(null);
      await read();
    });
  };
  const cancel = () => {
    wanted.current += 1;
    setFailed("");
    return soon(async () => {
      // Where something was done since, a new rule is taken away and one changed made what it was.
      const back = await takeBack();
      if (put.current && !back.length && draft) back.push(["home.manageRules", draft.at === null ? { delete: 0 } : { edit: draft.at, ...wasOf(draft.made.from!, ways) }]);
      put.current = null;
      setDraft(null);
      if (back.length) await together({ execute: engine }, back);
      ran();
      await read();
    });
  };
  const act = (command: string, params: object) => void soon(async () => (setFailed(""), await engine(command, params), ran(), await read()));
  const close = () => (draft ? void cancel().then(onClose) : onClose());

  const escapes = (event: KeyboardEvent) => event.key === "Escape" && !event.defaultPrevented && close();
  if (draft) return (
    <aside className="comments sheet-panel rules-panel" aria-label={t("rule.title")} onKeyDown={escapes}>
      <PanelHead title={t("rule.title")} onClose={close} />
      <Writing made={draft.made} chosen={chosen} change={change} />
      {failed && <p className="compare-failed" role="alert">{failed}</p>}
      <div className="part-ends">
        <button type="button" className="pill" onClick={() => void cancel()}>{t("home.cancel")}</button>
        <button type="button" className="pill primary" onClick={done}>{t("rule.done")}</button>
      </div>
    </aside>
  );
  return (
    <aside className="comments sheet-panel rules-panel" aria-label={t("rule.title")} onKeyDown={escapes}>
      <PanelHead title={t("rule.title")} onClose={close} />
      {failed && <p className="compare-failed" role="alert">{failed}</p>}
      <ol className="rule-list">
        {rules.map((rule, at) => {
          const from = draftOf(rule, ways);
          const said = saidOfRule(rule, ways);
          const face = (
            <>
              <Face rule={rule} ways={ways} />
              <span className="rule-said"><span>{said}</span><small dir="ltr">{rule.ranges.join(",")}</small></span>
            </>
          );
          return (
            <li key={at}>
              {from ? <button type="button" className="rule-open" aria-label={t("rule.change", { rule: said })} onClick={() => begin(at, from)}>{face}</button> : <span className="rule-open">{face}</span>}
              <span className="rule-acts">
                <button type="button" className="round small" disabled={at === 0} aria-label={t("rule.up", { rule: said })} title={t("rule.upTip")} onClick={() => act("home.manageRules", { moveUp: at })}><ToolMark name="hideMenus" size={18} /></button>
                <button type="button" className="round small" disabled={at === rules.length - 1} aria-label={t("rule.down", { rule: said })} title={t("rule.downTip")} onClick={() => act("home.manageRules", { moveDown: at })}><ToolMark name="showMenus" size={18} /></button>
                <button type="button" className="round small" aria-label={t("rule.remove", { rule: said })} title={t("rule.removeTip")} onClick={() => act("home.manageRules", { delete: at })}><TrashIcon size={18} /></button>
              </span>
            </li>
          );
        })}
      </ol>
      <button type="button" className="part-add" onClick={() => void chosen().then((range) => begin(null, fresh(range)))}><PlusIcon size={18} />{t("rule.addAnother")}</button>
      {rules.length > 0 && <button type="button" className="part-add quiet" onClick={() => act("home.clearRules", {})}>{t("rule.clearChosen")}</button>}
    </aside>
  );
}

/** How a rule looks, in a square: its look on a number, its scale or its bars. */
function Face({ rule, ways }: { rule: Rule; ways: Ways }) {
  const look = readOf(rule, ways)?.look;
  if (rule.rule.ColorScale) return <span className="rule-face" style={across(rule.rule.ColorScale.stops.map(([, colour]) => shownColour(colour, ways.theme) ?? "FFFFFF"))} />;
  if (rule.rule.DataBar) return <span className="rule-face bars"><i style={{ background: `#${shownColour(rule.rule.DataBar.color, ways.theme) ?? "638EC6"}` }} /></span>;
  return <span className="rule-face" style={look && styleOf(rule) ? css(look) : undefined}>{styleOf(rule) ? "123" : "▲"}</span>;
}

/** The boxes of a rule being written. */
function Writing({ made, chosen, change }: { made: Draft; chosen: () => Promise<string>; change: (more: Partial<Draft>) => void }) {
  const { look, condition } = made;
  const choices = [...(condition === "kept" ? [["kept", saidKept(made)] as [Condition, string]] : []), ...conditions.map((one): [Condition, string] | "line" => (one === "line" ? one : [one, t(conditionWords[one])]))];
  const asked = valuesOf(condition);
  const relook = (more: Partial<Look>) => change({ look: { ...look, ...more } });
  return (
    <>
      <PartTabs label={t("rule.kind")} now={made.tab} tabs={[["single", t("rule.single")], ["scale", t("rule.scale")], ["bars", t("rule.bars")]]} onChoose={(tab) => change({ tab })} />
      {/* The engine says of each rule whether it stops at it since it changes a rule's cells in place: before that, only a new rule's are written here. */}
      {!made.from || made.from.stopIfTrue !== undefined ? <RangeField label={t("alternate.range")} value={made.range} chosen={chosen} onKeep={(range) => change({ range })} />
        : <div className="part-field"><span>{t("alternate.range")}</span><span className="part-still" dir="ltr">{made.range}</span></div>}
      {made.tab === "single" && (
        <>
          <Choice label={t("rule.when")} value={condition} choices={choices} onChoose={(next) => change({ condition: next })} />
          {asked > 0 && (
            <div className="part-values">
              {[0, 1].slice(0, asked).map((at) => (
                <Typed key={at} label={t(asked > 1 ? (at ? "rule.valueTo" : "rule.valueFrom") : condition === "expression" ? "rule.formula" : "ask.value")} value={made.values[at]} example={condition === "expression" ? "=A1>5" : undefined}
                  onKeep={(value) => change({ values: at ? [made.values[0], value] : [value, made.values[1]] })} />
              ))}
            </div>
          )}
          <div className="part-field">
            <span>{t("rule.look")}</span>
            <Opens className="part-wide" label={t("rule.chooseLook")} face={<span className="look-face" style={css(look)}>{t(looks.some((one) => alike(one, look)) ? "rule.default" : "rule.own")}</span>}>
              {(close) => (
                <div className="part-samples">
                  {looks.map((one, at) => <button key={at} type="button" style={css(one)} aria-label={t("rule.lookNamed", { n: at + 1 })} aria-pressed={alike(one, look)} onClick={() => (close(), change({ look: one }))}>123</button>)}
                </div>
              )}
            </Opens>
            <div className="look-tools" role="toolbar" aria-label={t("rule.ownLook")}>
              {marks.map(([name, icon, label]) => (
                <button key={name} type="button" aria-label={t(label)} title={t(label)} aria-pressed={look[name]} onClick={() => relook({ [name]: !look[name] })}><ToolMark name={icon} size={18} /></button>
              ))}
              <ColourField label={t("tool.textColour")} colour={look.text} none="colour.reset" face={underlined("textColour", look.text)} onPick={(text) => relook({ text })} />
              <ColourField label={t("tool.fill")} colour={look.fill} none="colour.reset" face={underlined("fill", look.fill)} onPick={(fill) => relook({ fill })} />
            </div>
          </div>
        </>
      )}
      {made.tab === "scale" && <Scale stops={made.stops} change={(stops) => change({ stops })} />}
      {made.tab === "bars" && (
        <>
          <div className="part-field part-row"><span>{t("rule.barColour")}</span><ColourField label={t("rule.barColour")} colour={made.bar.colour} onPick={(colour) => colour && change({ bar: { ...made.bar, colour } })} /></div>
          <Pointed label={t("rule.least")} stop={made.bar.min} end="min" onChange={(min) => change({ bar: { ...made.bar, min } })} />
          <Pointed label={t("rule.most")} stop={made.bar.max} end="max" onChange={(max) => change({ bar: { ...made.bar, max } })} />
        </>
      )}
    </>
  );
}
/** A tool's mark over the colour it gives. */
const underlined = (name: ToolIcon, colour: string | null) => (
  <span className="look-colour"><ToolMark name={name} size={18} /><i style={{ background: colour ? `#${colour}` : undefined }} /></span>
);
/** What a rule of another program's kind asks, for the first line of the conditions. */
const saidKept = (made: Draft) => (made.from ? saidOfRule(made.from, { theme: [], point: ".", days: new Map() }) : t("rule.kept"));

/** A value typed, drawn in the sheet a moment after the last letter, or as Enter is pressed or the box is left. */
function Typed({ label, value, example, hidden, onKeep }: { label: string; value: string; example?: string; hidden?: boolean; onKeep: (value: string) => void }) {
  const [typed, setTyped] = useState(value);
  const keep = useRef(onKeep);
  keep.current = onKeep;
  useEffect(() => setTyped(value), [value]);
  useEffect(() => {
    if (typed === value) return;
    const later = window.setTimeout(() => keep.current(typed), 400);
    return () => window.clearTimeout(later);
  }, [typed, value]);
  return (
    <label className="part-field">
      {!hidden && <span>{label}</span>}
      <input aria-label={hidden ? label : undefined} value={typed} placeholder={example ?? t("rule.valueHere")} autoComplete="off" spellCheck={false} onChange={(event) => setTyped(event.target.value)}
        onKeyDown={(event) => event.key === "Enter" && !event.nativeEvent.isComposing && typed !== value && onKeep(typed)} onBlur={() => typed !== value && onKeep(typed)} />
    </label>
  );
}

function Scale({ stops, change }: { stops: Stop[]; change: (stops: Stop[]) => void }) {
  const colours = stops.map(({ colour }) => colour);
  const middle = stops.length > 2 ? stops[1] : null;
  const last = stops[stops.length - 1];
  const known = scales.some((one) => alike(stopsOf(one), stops));
  return (
    <>
      <div className="part-field">
        <span>{t("rule.preview")}</span>
        <Opens className="part-wide" label={t("rule.chooseScale")} face={<span className="look-face" style={across(colours)}>{t(known ? "rule.default" : "rule.ownScale")}</span>}>
          {(close) => (
            <div className="part-samples">
              {scales.map((one, at) => <button key={at} type="button" style={across(one)} aria-label={t("rule.scaleNamed", { n: at + 1 })} aria-pressed={alike(one, colours)} onClick={() => (close(), change(stopsOf(one)))} />)}
            </div>
          )}
        </Opens>
      </div>
      <Pointed label={t("rule.least")} stop={stops[0]} end="min" coloured onChange={(stop) => change([stop, ...stops.slice(1)])} />
      <Pointed label={t("rule.middle")} stop={middle} end="none" coloured onChange={(stop) => change([stops[0], stop, last])} onNone={() => change([stops[0], last])} />
      <Pointed label={t("rule.most")} stop={last} end="max" coloured onChange={(stop) => change([...stops.slice(0, -1), stop])} />
    </>
  );
}

/** A point of a scale or of bars: what it stands at, its value, and its colour. */
function Pointed({ label, stop, end, coloured, onChange, onNone }: { label: string; stop: Stop | null; end: "min" | "max" | "none"; coloured?: boolean; onChange: (stop: Stop) => void; onNone?: () => void }) {
  const first: [PointKind | "none", string] = [end, t(end === "min" ? "rule.pointLeast" : end === "max" ? "rule.pointMost" : "rule.pointNone")];
  const kind = stop?.kind ?? "none";
  const valueLabel = t("rule.valueOf", { point: label });
  const valued = kind !== "none" && kind !== "min" && kind !== "max";
  const choose = (next: PointKind | "none") => {
    if (next === "none") return onNone?.();
    onChange({ kind: next, value: next === "min" || next === "max" ? "" : stop?.value || (next === "formula" ? "" : end === "max" ? "100" : end === "min" ? "0" : "50"), colour: stop?.colour ?? "FFFFFF" });
  };
  return (
    <fieldset className="part-point">
      <legend>{label}</legend>
      <Choice hidden label={label} value={kind} choices={[first, ...points.map(([one, said]): [PointKind, string] => [one, t(said)])]} onChoose={choose} />
      {valued ? <Typed hidden label={valueLabel} value={stop!.value} onKeep={(value) => onChange({ ...stop!, value })} />
        : <input disabled aria-label={valueLabel} placeholder={t("ask.value")} />}
      {coloured && (
        <fieldset className="part-held" disabled={!stop}>
          <ColourField label={t("rule.colourOf", { point: label })} colour={stop?.colour ?? null} onPick={(colour) => colour && stop && onChange({ ...stop, colour })} />
        </fieldset>
      )}
    </fieldset>
  );
}
