// The window of Edit › Find and replace: a document's and a presentation's —
// what is sought with where the match shown is of how many, what it becomes,
// how it matches, and Replace, Replace all, Previous and Next —, and a
// spreadsheet's, which finds a cell at a time in all the sheets, the one shown
// or the cells picked. Only what the engine can do is offered: a presentation
// finds no regular expressions.
import { useEffect, useRef, useState } from "react";
import { CaretDownIcon, CloseIcon } from "@leafen/shared-web/icons";
import type { Control } from "../engineCalls";
import { t, type MessageKey } from "../i18n";
import { asOne } from "../pageEngine";
import { matchesIn, replaceMatch, replaceMatches, showMatch, stepped, type How, type Matches } from "./matches";
import { wordsRead } from "./wordsRead";

type Kind = "docx" | "xlsx" | "pptx";

export function FindReplace({ kind, control, initial, onClose }: { kind: Kind; control: Control; initial: string; onClose: () => void }) {
  return kind === "xlsx" ? <SheetFindReplace control={control} initial={initial} onClose={onClose} /> : <TextFindReplace kind={kind} control={control} initial={initial} onClose={onClose} />;
}

function TextFindReplace({ kind, control, initial, onClose }: { kind: "docx" | "pptx"; control: Control; initial: string; onClose: () => void }) {
  const [text, setText] = useState(initial);
  const [into, setInto] = useState("");
  const [matchCase, setMatchCase] = useState(false);
  const [regex, setRegex] = useState(false);
  // Letters with a mark found for those without, till the person says otherwise.
  const [ignoreAccents, setIgnoreAccents] = useState(true);
  const [count, setCount] = useState(0);
  const [at, setAt] = useState(0);
  /** What was found and which is shown, as presses after one another count from them before the page has drawn them. */
  const shown = useRef<{ matches: Matches | null; at: number }>({ matches: null, at: 0 });
  const doing = useRef<Promise<unknown>>(Promise.resolve());
  const field = useRef<HTMLInputElement>(null);
  const how: How = kind === "docx" ? { matchCase, regex, ignoreAccents } : { matchCase, ignoreAccents };
  const say = (matches: Matches | null, to: number) => {
    shown.current = { matches, at: to };
    setCount(matches?.count ?? 0);
    setAt(to);
  };
  /** One press after another: each starts from where the one before it left the file. */
  const then = (work: () => Promise<void>) => void (doing.current = doing.current.then(work).catch(() => undefined));
  const find = async () => {
    const matches = await matchesIn(kind, control, text, how).catch(() => null);
    say(matches, matches?.first ?? -1);
    if (matches && matches.first >= 0) await showMatch(control, matches, matches.first);
    field.current?.focus();
  };
  useEffect(() => {
    const soon = window.setTimeout(() => then(find), 200);
    return () => window.clearTimeout(soon);
    // A search again as what is sought or how changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [text, matchCase, regex, ignoreAccents]);
  const step = (by: 1 | -1) => then(async () => {
    const { matches, at: from } = shown.current;
    if (!matches?.count) return;
    const to = stepped(from, by, matches.count);
    say(matches, to);
    await showMatch(control, matches, to, from);
  });
  const replace = () => then(async () => {
    const { matches, at: from } = shown.current;
    if (!matches?.count) return;
    // None shown yet, in a presentation: the first is, to be replaced by the next press.
    if (from < 0) return (say(matches, 0), showMatch(control, matches, 0));
    const next = await replaceMatch(kind, control, matches, from, into, text, how);
    say(next.matches, next.at);
    field.current?.focus();
  });
  const replaceAll = () => then(async () => {
    const { matches } = shown.current;
    if (matches?.count) await replaceMatches(kind, asOne(control), matches, into);
    await find();
  });
  return (
    <div className="scrim clear">
      <form className="dialog find-replace" role="dialog" aria-modal="true" aria-labelledby="find-replace-title"
        onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())} onSubmit={(event) => (event.preventDefault(), step(1))}>
        <div className="notices-head">
          <h2 id="find-replace-title">{t("menu.findReplace")}</h2>
          <button type="button" className="round small" aria-label={t("find.close")} title={t("find.close")} onClick={onClose}><CloseIcon /></button>
        </div>
        <label className="find-field wide">
          <span>{t("findReplace.find")}</span>
          <input ref={field} autoFocus value={text} onChange={(event) => setText(event.target.value)} />
          {text && <small aria-live="polite">{count ? `${at + 1}/${count}` : "0/0"}</small>}
        </label>
        <input className="find-into" value={into} placeholder={t("findReplace.into")} aria-label={t("findReplace.into")} onChange={(event) => setInto(event.target.value)} />
        <label className="check-line"><input type="checkbox" checked={matchCase} onChange={(event) => setMatchCase(event.target.checked)} />{t("findReplace.matchCase")}</label>
        {kind === "docx" && (
          <label className="check-line"><input type="checkbox" checked={regex} onChange={(event) => setRegex(event.target.checked)} />{t("findReplace.regex")}</label>
        )}
        <label className="check-line"><input type="checkbox" checked={ignoreAccents} onChange={(event) => setIgnoreAccents(event.target.checked)} />{t("findReplace.ignoreAccents")}</label>
        <div className="dialog-buttons">
          <button type="button" className="pill" disabled={!count} onClick={replace}>{t("findReplace.replace")}</button>
          <button type="button" className="pill" disabled={!count} onClick={replaceAll}>{t("findReplace.replaceAll")}</button>
          <button type="button" className="pill" disabled={!count} onClick={() => step(-1)}>{t("find.before")}</button>
          <button type="submit" className="pill primary" disabled={!count}>{t("find.after")}</button>
        </div>
      </form>
    </div>
  );
}

const scopes: ["workbook" | "sheet" | "selection", MessageKey][] = [["workbook", "findReplace.allSheets"], ["sheet", "findReplace.thisSheet"], ["selection", "findReplace.range"]];

function SheetFindReplace({ control, initial, onClose }: { control: Control; initial: string; onClose: () => void }) {
  const [what, setWhat] = useState(initial);
  const [into, setInto] = useState("");
  const [within, setWithin] = useState<"workbook" | "sheet" | "selection">("workbook");
  const [matchCase, setMatchCase] = useState(false);
  const [wholeCell, setWholeCell] = useState(false);
  const [formulas, setFormulas] = useState(false);
  const [said, setSaid] = useState("");
  const how = { what, matchCase, wholeCell, within, lookIn: formulas ? "formulas" : "values" };
  const find = async () => {
    const found = (await control.execute("edit.find", how)) as { found?: boolean; cell?: string } | null;
    setSaid(found && found.found !== false ? "" : t("findReplace.none", { what }));
  };
  const replace = async () => {
    await control.execute("edit.replace", { ...how, with: into, ...(await wordsRead(control)) });
    await find();
  };
  const replaceAll = async () => {
    const done = (await control.execute("edit.replace", { ...how, with: into, all: true, ...(await wordsRead(control)) })) as { replaced?: number } | null;
    setSaid(t("findReplace.replaced", { count: done?.replaced ?? 0, what, into }));
  };
  return (
    <div className="scrim clear">
      <form className="dialog find-replace sheet" role="dialog" aria-modal="true" aria-labelledby="find-replace-title"
        onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())} onSubmit={(event) => (event.preventDefault(), onClose())}>
        <div className="notices-head">
          <h2 id="find-replace-title">{t("menu.findReplace")}</h2>
          <button type="button" className="round small" aria-label={t("find.close")} title={t("find.close")} onClick={onClose}><CloseIcon /></button>
        </div>
        <div className="find-rows">
          <span>{t("findReplace.find")}</span>
          <input autoFocus value={what} aria-label={t("findReplace.find")} onChange={(event) => (setWhat(event.target.value), setSaid(""))} />
          <span>{t("findReplace.replace")}</span>
          <input value={into} aria-label={t("findReplace.replace")} onChange={(event) => setInto(event.target.value)} />
          <span>{t("findReplace.search")}</span>
          <span className="select">
            <select value={within} aria-label={t("findReplace.search")} onChange={(event) => setWithin(event.target.value as typeof within)}>
              {scopes.map(([value, label]) => <option key={value} value={value}>{t(label)}</option>)}
            </select>
            <CaretDownIcon size={16} />
          </span>
        </div>
        <div className="find-checks">
          <label className="check-line"><input type="checkbox" checked={matchCase} onChange={(event) => setMatchCase(event.target.checked)} />{t("findReplace.matchCase")}</label>
          <label className="check-line"><input type="checkbox" checked={wholeCell} onChange={(event) => setWholeCell(event.target.checked)} />{t("findReplace.wholeCell")}</label>
          <label className="check-line"><input type="checkbox" checked={formulas} onChange={(event) => setFormulas(event.target.checked)} />{t("findReplace.formulas")}</label>
        </div>
        {said && <p className="field-note" role="status">{said}</p>}
        <div className="dialog-buttons">
          <button type="button" className="pill" disabled={!what} onClick={() => void find()}>{t("findReplace.find")}</button>
          <button type="button" className="pill" disabled={!what} onClick={() => void replace()}>{t("findReplace.replace")}</button>
          <button type="button" className="pill" disabled={!what} onClick={() => void replaceAll()}>{t("findReplace.replaceAll")}</button>
          <button type="submit" className="pill primary">{t("fonts.done")}</button>
        </div>
      </form>
    </div>
  );
}
