// Format › Alternating colours, as the original's side sheet: the range it
// colours (the data around the cell where the panel opens), a header and a
// footer row, the original's twelve default styles and one's own, and
// Remove alternating colours. Opening it over a range without them gives the
// range the first style at once, as the original does. The colours are the
// spreadsheet's conditional formats — a rule for the header row, one for the
// footer row and two for the rows between, every other one — so they stay
// as rows are added or sorted, and a workbook keeps them as Excel does.
import { useCallback, useEffect, useRef, useState } from "react";
import { CloseIcon, PlusIcon, TrashIcon } from "@leafen/shared-web/icons";
import { together, type Call, type Control } from "./engineCalls";
import { asOne } from "./pageEngine";
import { entered } from "./entered";
import { t } from "./i18n";
import { Colours } from "./menus/Colours";
import { Said, saidOf } from "./refusals";

/** A style: the header's colour, the first and the second of the rows between, and the footer's. */
export type Banding = { header: string; first: string; second: string; footer: string };
type Rule = { priority: number; ranges: string[]; rule: { Expression?: { formula: string; style?: { fill?: { fg?: { Rgb?: number } } } } } };

/** The original's default styles, colour for colour. */
export const bandings: Banding[] = [
  ["BDBDBD", "F3F3F3", "DEDEDE"], ["4DD0E1", "E0F7FA", "A2E8F1"], ["63D297", "E7F9EF", "AFE9CA"], ["F7CB4D", "FEF8E3", "FCE8B2"],
  ["F46524", "FFE6DD", "FFCCBC"], ["5B95F9", "E8F0FE", "ACC9FE"], ["26A69A", "DDF2F0", "8CD3CD"], ["78909C", "EBEFF1", "BBC8CE"],
  ["CCA677", "F8F2EB", "E6D3BA"], ["8BC34A", "EEF7E3", "C4E2A0"], ["8989EB", "E8E7FC", "C4C3F7"], ["BDBDBD", "F3F3F3", "DEDEDE"],
].map(([header, second, footer]) => ({ header, first: "FFFFFF", second, footer }));

/** The rules this panel makes, by their formulas: a row of its own, or every other row from one. */
const ours = /^=?(ROW\(\)=\d+|MOD\(ROW\(\)-\d+,2\)=[01])$/u;
const rowOf = (cell: string) => Number(/\d+/u.exec(cell)?.[0] ?? 0);
const columnsOf = (range: string) => {
  const [from, to = from] = range.split(":");
  return [from.replace(/\d+/gu, ""), to.replace(/\d+/gu, ""), rowOf(from), rowOf(to)] as const;
};
/** A column's place by its letters: Z is before AA. */
const placeOf = (column: string) => [...column].reduce((sum, letter) => sum * 26 + letter.charCodeAt(0) - 64, 0);
/** Whether a rule is one this panel made over the rows and columns of one of these ranges. */
const oursOver = (rule: Rule, ranges: string[]) => ours.test(rule.rule.Expression?.formula ?? "") && rule.ranges.some((one) => {
  const [l, r, t1, b] = columnsOf(one);
  return ranges.some((over) => {
    const [left, right, top, bottom] = columnsOf(over);
    return placeOf(l) >= placeOf(left) && placeOf(r) <= placeOf(right) && t1 >= top && b <= bottom;
  });
});
const hexOf = (rgb: number | undefined) => (rgb === undefined ? "" : (rgb & 0xffffff).toString(16).padStart(6, "0").toUpperCase());

const keptOwn = "leafen:office:alternatingOwn";

export function AlternatingPanel({ control, onClose }: { control: Control; onClose: () => void }) {
  const [range, setRange] = useState("");
  const [header, setHeader] = useState(true);
  const [footer, setFooter] = useState(false);
  const [style, setStyle] = useState<Banding>(bandings[0]);
  const [own, setOwn] = useState<Banding[]>(() => {
    try {
      return (JSON.parse(window.localStorage.getItem(keptOwn) ?? "[]") as Banding[]).slice(0, 6);
    } catch {
      return [];
    }
  });
  const [picking, setPicking] = useState<keyof Banding | null>(null);
  const [failed, setFailed] = useState<string | null>(null);
  const started = useRef(false);

  const rules = useCallback(async () => ((await control.execute("home.manageRules")) as { rules: Rule[] }).rules, [control]);
  /** The range coloured now: one drawn smaller or moved leaves nothing of this panel's where it was. */
  const painted = useRef("");
  /** The sheet the range is of. Another one shown, the panel goes to it and what is chosen there, as the original's; answers whether it did. */
  const sheet = useRef<string | null>(null);
  const follow = useCallback(async () => {
    const { sheets, activeSheet, selection } = (await control.execute("document.inspect")) as { sheets: { name: string }[]; activeSheet: number; selection: string };
    const before = sheet.current;
    sheet.current = sheets[activeSheet].name;
    if (before === null || before === sheet.current) return false;
    painted.current = selection;
    setRange(selection);
    return true;
  }, [control]);
  useEffect(() => {
    let timer = 0;
    const look = () => {
      window.clearTimeout(timer);
      timer = window.setTimeout(() => void follow().catch(() => undefined), 120);
    };
    for (const kind of ["pointerup", "keyup"]) document.addEventListener(kind, look, true);
    return () => {
      window.clearTimeout(timer);
      for (const kind of ["pointerup", "keyup"]) document.removeEventListener(kind, look, true);
    };
  }, [follow]);
  /** Colours a range, or with no style takes its colours away: this panel's rules gone from where they were and the new ones made, in a frame and undone at once. */
  const paint = useCallback(async (over: string, next: Banding | null, withHeader = false, withFooter = false) => {
    const [left, right, top, bottom] = columnsOf(over);
    if (!left || !right || !top || !bottom || bottom < top) throw new Said(t("alternate.badRange"));
    if (await follow()) return;
    // Taken away by their places in the list as it is now, the last first so the others keep theirs.
    const gone = (await rules()).flatMap((rule, at) => (oursOver(rule, [over, ...(painted.current ? [painted.current] : [])]) ? [at] : [])).reverse();
    const calls: Call[] = gone.map((at) => ["home.manageRules", { delete: at }]);
    const add = (rows: string, formula: string, colour: string) =>
      calls.push(["home.conditionalFormat", { range: rows, rule: { type: "expression", formula, style: { fill: `#${colour}` } } }]);
    const first = withHeader ? top + 1 : top;
    const last = withFooter && bottom > first ? bottom - 1 : bottom;
    if (next && withHeader) add(`${left}${top}:${right}${top}`, `=ROW()=${top}`, next.header);
    if (next && last >= first) {
      add(`${left}${first}:${right}${last}`, `=MOD(ROW()-${first},2)=0`, next.first);
      add(`${left}${first}:${right}${last}`, `=MOD(ROW()-${first},2)=1`, next.second);
    }
    if (next && withFooter && bottom > top) add(`${left}${bottom}:${right}${bottom}`, `=ROW()=${bottom}`, next.footer);
    await together(asOne(control), calls);
    painted.current = next ? over : "";
  }, [control, rules, follow]);
  /** One after another, as each reads the rules the one before it left; of those waiting only the last is done. */
  const doing = useRef<Promise<unknown>>(Promise.resolve());
  const wanted = useRef(0);
  const soon = useCallback((work: () => Promise<void>) => {
    const mine = (wanted.current += 1);
    doing.current = doing.current.then(() => (mine === wanted.current ? work() : undefined)).catch((error) => setFailed(saidOf(error)));
  }, []);
  const apply = useCallback((next: Banding, withHeader = header, withFooter = footer, over = range) => {
    setStyle(next);
    setHeader(withHeader);
    setFooter(withFooter);
    setFailed(null);
    soon(() => paint(over, next, withHeader, withFooter));
  }, [header, footer, range, paint, soon]);

  // Opened, the panel finds the range and what of this panel's it has; a range with none is given the first style.
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    void (async () => {
      const { selection } = (await control.execute("document.inspect")) as { selection: string };
      const region = selection.includes(":") ? selection : ((await control.execute("selection.currentRegion")) as { selection: string }).selection;
      setRange(region);
      const [, , top, bottom] = columnsOf(region);
      const mine = (await rules()).filter((rule) => oursOver(rule, [region]));
      if (!mine.length) return apply(bandings[0], true, false, region);
      painted.current = region;
      const colour = (formula: RegExp) => hexOf(mine.find((rule) => formula.test(rule.rule.Expression?.formula ?? ""))?.rule.Expression?.style?.fill?.fg?.Rgb);
      const headerRule = mine.find((rule) => /ROW\(\)=\d+$/u.test(rule.rule.Expression!.formula) && rowOf(rule.ranges[0]) === top);
      const footerRule = mine.find((rule) => /ROW\(\)=\d+$/u.test(rule.rule.Expression!.formula) && rowOf(rule.ranges[0]) === bottom && rule !== headerRule);
      setHeader(Boolean(headerRule));
      setFooter(Boolean(footerRule));
      setStyle({
        header: headerRule ? hexOf(headerRule.rule.Expression?.style?.fill?.fg?.Rgb) : bandings[0].header,
        first: colour(/=0$/u) || "FFFFFF", second: colour(/=1$/u) || bandings[0].second,
        footer: footerRule ? hexOf(footerRule.rule.Expression?.style?.fill?.fg?.Rgb) : bandings[0].footer,
      });
    })().catch((error) => setFailed(saidOf(error)));
  }, [control, rules, apply]);

  const same = (one: Banding) => one.header === style.header && one.first === style.first && one.second === style.second;
  const keepOwn = () => {
    const next = [style, ...own.filter((one) => !same(one))].slice(0, 6);
    setOwn(next);
    window.localStorage.setItem(keptOwn, JSON.stringify(next));
  };
  const swatch = (one: Banding, at: number, label: string) => (
    <button key={at} type="button" className={`band-swatch${same(one) ? " on" : ""}`} aria-label={label} title={label} aria-pressed={same(one)} onClick={() => apply(one)}>
      <span style={{ background: `#${one.header}` }} />
      <span style={{ background: `#${one.first}` }} />
      <span style={{ background: `#${one.second}` }} />
      <span style={{ background: `#${one.first}` }} />
    </button>
  );
  type Part = [keyof Banding, "alternate.header" | "alternate.first" | "alternate.second" | "alternate.footer"];
  const parts: Part[] = [
    ...(header ? [["header", "alternate.header"] as Part] : []), ["first", "alternate.first"], ["second", "alternate.second"],
    ...(footer ? [["footer", "alternate.footer"] as Part] : []),
  ];
  return (
    <aside className="comments alternating" aria-label={t("alternate.title")}>
      <div className="comments-head">
        <h2>{t("alternate.title")}</h2>
        <button className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
      </div>
      <label className="band-field">
        <span>{t("alternate.range")}</span>
        <input value={range} onChange={(event) => setRange(event.target.value.toUpperCase())}
          onKeyDown={(event) => entered(event) && apply(style)} onBlur={() => range !== painted.current && apply(style)} />
      </label>
      <div className="band-part">
        <span>{t("alternate.style")}</span>
        <div className="band-checks">
          <label><input type="checkbox" checked={header} onChange={(event) => apply(style, event.target.checked, footer)} />{t("alternate.header")}</label>
          <label><input type="checkbox" checked={footer} onChange={(event) => apply(style, header, event.target.checked)} />{t("alternate.footer")}</label>
        </div>
      </div>
      <div className="band-part">
        <span className="muted">{t("alternate.defaults")}</span>
        <div className="band-swatches">{bandings.map((one, at) => swatch(one, at, t("alternate.defaultStyle", { n: at + 1 })))}</div>
      </div>
      <div className="band-part">
        <span className="muted">{t("alternate.own")}</span>
        <div className="band-own">
          <div className="band-swatches">
            <button type="button" className="band-add" aria-label={t("alternate.addOwn")} title={t("alternate.addOwn")} onClick={keepOwn}><PlusIcon size={18} /></button>
            {own.map((one, at) => swatch(one, at, t("alternate.ownStyle", { n: at + 1 })))}
          </div>
          {parts.map(([part, label]) => (
            <div key={part} className="band-colour">
              <span style={{ background: `#${style[part]}` }}>{t(label)}</span>
              <button type="button" className="band-pick" aria-label={t(label)} aria-expanded={picking === part} onClick={() => setPicking(picking === part ? null : part)}>
                <i style={{ background: `#${style[part]}` }} />
              </button>
              {picking === part && (
                <div className="band-palette" role="menu">
                  <Colours current={style[part]} onPick={(colour) => (setPicking(null), colour && apply({ ...style, [part]: colour }))} />
                </div>
              )}
            </div>
          ))}
        </div>
      </div>
      {failed && <p className="compare-failed" role="alert">{failed}</p>}
      <button type="button" className="band-remove" onClick={() => soon(() => paint(range, null).then(onClose))}>
        <TrashIcon size={18} />{t("alternate.remove")}
      </button>
    </aside>
  );
}
