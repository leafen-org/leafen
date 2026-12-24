// What an editor's head says while its editor comes, the first time in a
// browser, beside how the file is kept: the file is drawn to read the moment
// it comes (firstLook.ts), and this small mark says why it can't be edited
// yet — the editor is coming, once for this browser (or again, where what the
// browser had of it is gone, or newer, where Leafen was updated since:
// shared-web engineFiles.ts tells which), so much of it so far —
// and that it can be as soon as the editor is here, which it then says for a
// moment and goes. Keys pressed meanwhile are held (keptKeys.ts): the mark
// says so beside itself instead of letting them go nowhere. Where nothing
// comes for a while it says the line stopped, and where it broke off that it
// didn't come, and offers to try again. An editor that comes at once (the
// browser has it) says nothing at all.
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { longComing, STALLED_MS, type Come } from "@leafen/shared-web/bytesComing";
import { engineComing } from "@leafen/shared-web/engineFiles";
import { megabytes, percentOf } from "./engine";
import { t } from "./i18n";
import type { Told } from "./keptKeys";
import "./coming.css";

/** How long the mark says the file can be edited, and why a key did nothing. */
const SAID_MS = 2_500;
const WHY_MS = 4_500;

const percent = ({ come, there }: Come) => percentOf(come, there);

/** What is said of the editor coming, with how much there is and with none said (the Hangul studio), as it comes. */
const engineWords = {
  first: ["editor.engineCome", "editor.studioCome"],
  again: ["editor.engineAgain", "editor.studioAgain"],
  changed: ["editor.engineChanged", "editor.studioChanged"],
} as const;

/** What is said of the editor coming as it comes with how much there is: the first time here, again, or updated. */
export const engineComeWords = () => engineWords[engineComing()][0];

export type Coming = {
  /** The engine's bytes as they come; the Hangul editor's studio says no total (0). */
  engine: (come: number, there: number) => void;
  /** The file's fonts as they come; (0, 0) once the file opened with them. */
  fonts: (come: number, there: number) => void;
  /** The file can be edited now. */
  editable: () => void;
  /** The editor didn't start: where that was its bytes stopping coming, the mark says so. */
  failed: () => void;
  /** A key was pressed (or something pasted or dropped) before the file could be edited, and what became of it. */
  held: (what: Told) => void;
  /** The mark, for the head. */
  mark: ReactNode;
};

export function useComing(): Coming {
  const [engine, setEngine] = useState<Come | null>(null);
  const [fonts, setFonts] = useState<Come | null>(null);
  const heard = useRef(performance.now());
  const [stalled, setStalled] = useState(false);
  // It broke off, or the editor didn't start once it had come: it isn't coming any more.
  const [broke, setBroke] = useState(false);
  // Whether anything was said: only then is the file said to be editable once it is.
  const said = useRef(false);
  const [done, setDone] = useState(false);
  const [why, setWhy] = useState<Told | null>(null);
  const coming = (engine !== null && engine.come < engine.there) || (fonts !== null && fonts.come < fonts.there);
  // Whether each is shown: once it would take a while yet. The Hangul studio says no total.
  const long = useRef(new Map<(now: Come | null) => void, ReturnType<typeof longComing>>());
  const told = useCallback((set: (now: Come | null) => void, come: number, there: number) => {
    heard.current = performance.now();
    setStalled(false);
    if (come === 0 && there === 0) return set(null);
    if (!long.current.has(set)) long.current.set(set, longComing());
    if (!long.current.get(set)!(come, there)) return;
    said.current = true;
    set({ come, there });
  }, []);
  // A line that stops says so: nothing came for a while of what isn't whole.
  useEffect(() => {
    if (!coming) return;
    const watch = window.setInterval(() => setStalled(performance.now() - heard.current > STALLED_MS), 1_000);
    return () => window.clearInterval(watch);
  }, [coming]);
  useEffect(() => {
    if (!done) return;
    const timer = window.setTimeout(() => setDone(false), SAID_MS);
    return () => window.clearTimeout(timer);
  }, [done]);
  useEffect(() => {
    if (!why) return;
    const timer = window.setTimeout(() => setWhy(null), WHY_MS);
    return () => window.clearTimeout(timer);
  }, [why]);
  const editable = useCallback(() => {
    setEngine(null);
    setFonts(null);
    setStalled(false);
    setBroke(false);
    if (said.current) setDone(true);
    said.current = false;
  }, []);
  const failed = useCallback(() => setBroke((now) => now || said.current), []);
  const held = useCallback((what: Told) => setWhy(what), []);
  const engineHeard = useCallback((come: number, there: number) => told(setEngine, come, there), [told]);
  const fontsHeard = useCallback((come: number, there: number) => told(setFonts, come, there), [told]);
  const shown = engine && (engine.there === 0 || engine.come < engine.there) ? engine : null;
  const words = broke ? t("editor.comeFailed") : stalled ? t("editor.comeStalled")
    : shown ? t(engineWords[engineComing()][shown.there ? 0 : 1], { come: megabytes(shown.come), there: megabytes(shown.there), percent: percent(shown) })
    : fonts && fonts.come < fonts.there ? t("editor.fontsCome", { come: megabytes(fonts.come), there: megabytes(fonts.there), percent: percent(fonts) })
    : done ? t("editor.editable") : null;
  const stopped = stalled || broke;
  const mark = words === null && !why ? null : (
    <span className={`coming${why ? " why" : ""}${done && !stopped && !shown ? " done" : ""}`}>
      {words !== null && <span className="coming-words" role="status" title={stopped || done ? undefined : t("editor.comingWhy")}>{words}</span>}
      {words !== null && !stopped && !done && <span className="coming-then">{t("editor.comingThen")}</span>}
      {stopped && <button className="coming-again" onClick={() => window.location.reload()}>{t("editor.comeAgain")}</button>}
      {why && <span className="coming-bubble" role="alert">{t(why === "where" ? "editor.pressWhere" : why === "kept" ? "editor.keysKept" : coming || stopped ? "editor.comingWhy" : "editor.openingWhy")}</span>}
    </span>
  );
  return { engine: engineHeard, fonts: fontsHeard, editable, failed, held, mark };
}
