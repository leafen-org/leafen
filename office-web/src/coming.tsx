// What an editor's head says while its editor comes, the first time in a
// browser, beside how the file is kept: the file is drawn to read the moment
// it comes (firstLook.ts), and this small mark says why it can't be edited
// yet — the editor is coming, once for this browser, so much of it so far —
// and that it can be as soon as the editor is here, which it then says for a
// moment and goes. Keys pressed meanwhile are held (keptKeys.ts): the mark
// says so beside itself instead of letting them go nowhere. Where nothing
// comes for a while it says the line stopped, and where it broke off that it
// didn't come, and offers to try again. An editor that comes at once (the
// browser has it) says nothing at all.
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { megabytes, percentOf } from "./engine";
import { t } from "./i18n";
import type { Told } from "./keptKeys";
import "./coming.css";

/** Bytes come of how many there are; `there` is 0 where the line doesn't say. */
type Come = { come: number; there: number };

/**
 * What comes is shown once what is left would take a while yet at the pace
 * of the last half second: what a browser reads from its own copy, or a near
 * server sends, comes in a moment and is said nothing of. The Hangul studio,
 * which says no total, is shown once it has come a second.
 */
const PACE_MS = 500;
const LEFT_LONG_MS = 1_500;
const UNTOLD_AFTER_MS = 1_000;
/** How long nothing may come before the mark says the line stopped. */
const STALLED_MS = 8_000;
/** How long the mark says the file can be edited, and why a key did nothing. */
const SAID_MS = 2_500;
const WHY_MS = 4_500;

const percent = ({ come, there }: Come) => percentOf(come, there);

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
  // How much of each had come when it was last weighed, and which are shown.
  const weighed = useRef(new Map<(now: Come | null) => void, { at: number; come: number; began: number }>());
  const showing = useRef(new Set<(now: Come | null) => void>());
  const told = useCallback((set: (now: Come | null) => void, come: number, there: number) => {
    const now = performance.now();
    heard.current = now;
    setStalled(false);
    if (come === 0 && there === 0) return set(null);
    if (!showing.current.has(set)) {
      const last = weighed.current.get(set) ?? { at: now, come, began: now };
      if (!weighed.current.has(set)) weighed.current.set(set, last);
      const took = now - last.at;
      if (there ? took < PACE_MS : now - last.began < UNTOLD_AFTER_MS) return;
      weighed.current.set(set, { ...last, at: now, come });
      if (there && (come >= there || (there - come) * took < LEFT_LONG_MS * (come - last.come))) return;
      showing.current.add(set);
      said.current = true;
    }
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
    : shown ? t(shown.there ? "editor.engineCome" : "editor.studioCome", { come: megabytes(shown.come), there: megabytes(shown.there), percent: percent(shown) })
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
