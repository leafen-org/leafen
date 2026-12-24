// A presentation's Motion side sheet, opened by Slide › Transition, View › Motion and Insert › Animation: how the slide
// comes in — by which transition, which way and how fast, on this slide or on them all —, and what is animated on it, in
// the order it is played: each by its object's words, opened to change its effect, its way, when it starts and how fast,
// dragged or moved by the arrows to another place, and taken away. An object chosen on the slide is given one by Add
// animation. Play plays them on the slide, and marks the one being played. Each thing done is the file's at once.
import { useCallback, useEffect, useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode } from "react";
import { CaretDownIcon, CaretRightIcon, PlusIcon, TrashIcon } from "@leafen/shared-web/icons";
import { formatNumber, t, type MessageKey } from "./i18n";
import { ToolMark } from "./menus/icons";
import {
  calledOf, categories, changeable, effectClasses, effectName, effectWays, kindsOf, motionNow, newAnimation, playedAt, putEffect, transitionName, transitionWays, type Effect, type Kinds,
  type Motion, type Start,
} from "./menus/slideMotion";
import { Choice, PanelHead } from "./PanelParts";
import { saidOf } from "./refusals";
import "./sheet-panels.css";
import "./motion-panel.css";

type Engine = (command: string, params?: object) => Promise<unknown>;
/** The slowest the speed goes, in milliseconds. */
const slowest = 5000;
const starts: [Start, MessageKey][] = [["onClick", "motion.onClick"], ["afterPrevious", "motion.after"], ["withPrevious", "motion.with"]];
const startWords = Object.fromEntries(starts) as Record<Start, MessageKey>;

export function MotionPanel({ engine, playing, first, seen, ran, onClose }: {
  engine: Engine;
  /** How far into the slide's animations the engine's play of them is, in seconds; null where it plays none. */
  playing: () => Promise<number | null>;
  /** What it was opened for: the slide's transition, what is animated on it, or the animation just added. */
  first: "transition" | "motion" | "animation";
  seen?: unknown;
  ran: () => void;
  onClose: () => void;
}) {
  const [motion, setMotion] = useState<Motion | null>(null);
  const [kinds, setKinds] = useState<Kinds | null>(null);
  const [open, setOpen] = useState<"transition" | number | null>(first === "transition" ? "transition" : null);
  const [failed, setFailed] = useState("");
  const [played, setPlayed] = useState<number | null>(null);
  // The transition as it was given to every slide: until it is another one, there is nothing more to give them.
  const [given, setGiven] = useState("");
  const add = useRef<HTMLButtonElement>(null);
  const doing = useRef(0);
  const now = useRef<Motion | null>(null);
  now.current = motion;
  const opened = useRef(first);
  opened.current = first;
  useEffect(() => setOpen((was) => (first === "transition" ? "transition" : was === "transition" ? null : was)), [first]);

  const read = useCallback(async () => {
    const asked = doing.current;
    const next = await motionNow(engine);
    if (asked !== doing.current) return;
    const was = now.current;
    setMotion(next);
    const last = next.effects.length - 1;
    if (!was) return void (opened.current === "animation" && last >= 0 && setOpen(last));
    // One added after the others is opened. On another slide no animation is open; an object chosen folds the transition away.
    const [moved, chose] = [was.slide !== next.slide, next.chosen.length > 0 && was.chosen.length === 0];
    const added = !moved && last === was.effects.length && JSON.stringify(next.effects.slice(0, last)) === JSON.stringify(was.effects);
    if (added) setOpen(last);
    else setOpen((one) => ((moved && typeof one === "number") || (chose && one === "transition") ? null : one));
  }, [engine]);
  const wrong = useCallback((error: unknown) => setFailed(saidOf(error)), []);
  useEffect(() => void read().catch(wrong), [read, seen, wrong]);
  useEffect(() => void kindsOf(engine).then(setKinds, wrong), [engine, wrong]);

  /** Does one thing: shown changed at once, done in the file, and read again as the file has it. */
  const act = (shown: Partial<Motion> | null, work: () => Promise<unknown>) => {
    if (!motion) return;
    doing.current += 1;
    const mine = doing.current;
    if (shown) setMotion({ ...motion, ...shown });
    setFailed("");
    void work().catch(wrong).then(() => (ran(), mine === doing.current ? read() : undefined)).catch(wrong);
  };
  const changed = (at: number, more: Partial<Effect>) => ({ effects: motion!.effects.map((one, n) => (n === at ? { ...one, ...more } : one)) });

  // Playing, the engine is asked how far it is until it is done.
  useEffect(() => {
    if (played === null) return;
    const next = window.setTimeout(() => void playing().then(setPlayed, () => setPlayed(null)), 120);
    return () => window.clearTimeout(next);
  });
  const play = () => {
    setPlayed(played === null ? 0 : null);
    void engine("animation.preview", { on: played === null }).catch((error: unknown) => (setPlayed(null), wrong(error)));
  };

  if (!motion || !kinds) return <Sheet onClose={onClose}>{failed && <p className="compare-failed" role="alert">{failed}</p>}</Sheet>;
  const { transition, effects, chosen, shapes } = motion;
  const kind = transition?.kind ?? "none";
  const listed = kinds.transitions.find(({ id }) => id === kind);
  const ways = listed ? transitionWays(listed) : [];
  const written = JSON.stringify(transition);
  const offered = Object.entries(categories).map(([category, word]) => ({
    group: t(word), of: kinds.transitions.filter((one) => one.category === category && one.id !== "none").map((one): [string, string] => [one.id, transitionName(one)]) }));
  const linesOf = (id: number) => (shapes.get(id)?.text ?? "").split("\n").filter((line) => line.trim()).length;
  const playingAt = played === null ? null : playedAt(effects, played, linesOf);
  return (
    <Sheet onClose={onClose}>
      {failed && <p className="compare-failed" role="alert">{failed}</p>}
      <section className="motion-part">
        <h3>{t("motion.slide")}</h3>
        <div className="motion-card">
          <button type="button" className="motion-head part-first" aria-expanded={open === "transition"} onClick={() => setOpen(open === "transition" ? null : "transition")}>
            <Caret open={open === "transition"} /><SlideMark /><span>{transitionName(listed ?? { id: kind, label: kind })}</span>
          </button>
          {open === "transition" && (
            <div className="motion-body">
              <Choice hidden label={t("motion.kind")} value={kind} choices={[["none", t("transition.none")], ...offered]}
                onChoose={(next) => {
                  const to = kinds.transitions.find(({ id }) => id === next);
                  act({ transition: next === "none" ? null : { kind: next, option: to?.options[0] ?? "", durationMs: to?.duration ?? 1000 } }, () => engine("transition.set", { kind: next }));
                }} />
              {ways.length > 0 && transition && (
                <Choice label={t("motion.way")} value={transition.option} choices={ways}
                  onChoose={(option) => act({ transition: { ...transition, option } }, () => engine("transition.options", { option }))} />
              )}
              {transition && kind !== "none" && kind !== "cut" && (
                <Speed ms={transition.durationMs} onKeep={(durationMs) => act({ transition: { ...transition, durationMs } }, () => engine("transition.timing", { duration: durationMs }))} />
              )}
              {/* Given, it keeps the keys that pressed it. */}
              <button type="button" className="pill" disabled={motion.slides < 2} aria-disabled={given === written || undefined}
                onClick={() => given !== written && (setGiven(written), act(null, () => engine("transition.applyAll", {})))}>{t("transition.all")}</button>
            </div>
          )}
        </div>
      </section>
      <section className="motion-part">
        <h3 id="motion-objects">{t("motion.objects")}</h3>
        {effects.length > 0 && (
          <Ordered label="motion-objects" count={effects.length}
            onMove={(at, to) => {
              const order = effects.filter((_, n) => n !== at);
              order.splice(to, 0, effects[at]);
              setOpen(null);
              act({ effects: order }, () => engine("animation.move", { index: at, to }));
            }}
            row={(at, grip) => (
              <Animated key={at} at={at} effect={effects[at]} kinds={kinds} called={calledOf(shapes.get(effects[at].shape))} worded={linesOf(effects[at].shape) > 0}
                open={open === at} lit={played === null ? chosen.includes(effects[at].shape) : playingAt === at} grip={grip}
                onOpen={() => {
                  setOpen(open === at ? null : at);
                  // The object it is of is chosen on the slide.
                  if (open !== at && String(chosen) !== String([effects[at].shape])) void engine("edit.select", { ids: [effects[at].shape] }).then(ran, () => undefined);
                }}
                onRemove={() => {
                  setOpen(null);
                  // The keys go to the one after it, the last where it was the last, or Add where none is left.
                  const [part, next] = [add.current?.parentElement, Math.min(at, effects.length - 2)];
                  window.requestAnimationFrame(() => (part?.querySelectorAll<HTMLElement>(".motion-list .motion-head")[next] ?? add.current)?.focus());
                  act({ effects: effects.filter((_, n) => n !== at) }, () => engine("animation.remove", { index: at }));
                }}
                onEffect={(next) => {
                  const to = kinds.effects.find(({ id }) => id === next)!;
                  act(changed(at, { effect: to.id, class: to.class, option: to.options[0] ?? "" }), () => putEffect(engine, effects, at, to));
                }}
                onWay={(option) => act(changed(at, { option }), () => engine("animation.options", { index: at, option }))}
                onParagraphs={(on) => act(changed(at, { textBuild: on ? "byParagraph" : "asOne" }), () => engine("animation.options", { index: at, textBuild: on ? "byParagraph" : "asOne" }))}
                onStart={(start) => act(changed(at, { start }), () => engine("animation.timing", { index: at, start }))}
                onDuration={(durationMs) => act(changed(at, { durationMs }), () => engine("animation.timing", { index: at, duration: durationMs }))}
                onDelay={(delayMs) => act(changed(at, { delayMs }), () => engine("animation.timing", { index: at, delay: delayMs }))} />
            )} />
        )}
        <button ref={add} type="button" className="pill motion-add" disabled={!chosen.length}
          onClick={() => (setOpen(effects.length), act(null, () => engine("animation.add", newAnimation)))}>
          <PlusIcon size={18} />{t(chosen.length ? "motion.add" : "motion.addWhat")}
        </button>
      </section>
      <div className="motion-foot"><button type="button" className="pill primary" disabled={!effects.length} onClick={play}>{t(played === null ? "motion.play" : "motion.stop")}</button></div>
    </Sheet>
  );
}

const Sheet = ({ children, onClose }: { children: ReactNode; onClose: () => void }) => (
  <aside className="comments sheet-panel motion" aria-label={t("slides.motion")} onKeyDown={(event) => event.key === "Escape" && !event.defaultPrevented && onClose()}>
    <PanelHead icon={<ToolMark name="transition" />} title={t("slides.motion")} onClose={onClose} />
    {children}
  </aside>
);
const Caret = ({ open }: { open: boolean }) => (open ? <CaretDownIcon size={16} /> : <CaretRightIcon size={16} />);
const SlideMark = () => (
  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" aria-hidden><path d="M3.5 5.5h17v13h-17z" /><path d="M7.5 9.5h9v5h-9z" fill="currentColor" /></svg>
);
const GripMark = () => (
  <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden>{[5, 12, 19].map((y) => <g key={y}><circle cx="8" cy={y} r="2" /><circle cx="16" cy={y} r="2" /></g>)}</svg>
);

/** The animations in their order: each has a grip that drags it to another place, and the arrows move it by one. */
function Ordered({ label, count, row, onMove }: { label: string; count: number; row: (at: number, grip: ReactNode) => ReactNode; onMove: (at: number, to: number) => void }) {
  const list = useRef<HTMLOListElement>(null);
  const held = useRef<number | null>(null);
  // The gap it would go in, and whose grip has the keys once it is there.
  const [gap, setGap] = useState<number | null>(null);
  const [keys, setKeys] = useState<number | null>(null);
  useEffect(() => {
    if (keys === null) return;
    list.current?.children[keys]?.querySelector<HTMLElement>(".motion-grip")?.focus();
    setKeys(null);
  }, [keys]);
  const gapAt = (y: number) => [...(list.current?.children ?? [])].filter((item) => {
    const { top, height } = item.getBoundingClientRect();
    return y > top + height / 2;
  }).length;
  const settle = (event: PointerEvent, keep: boolean) => {
    const at = held.current;
    held.current = null;
    setGap(null);
    if (at === null || !keep) return;
    const to = gapAt(event.clientY);
    const place = to > at ? to - 1 : to;
    if (place !== at) onMove(at, place);
  };
  const grip = (at: number) => (
    <button type="button" className="motion-grip" aria-label={t("motion.move", { n: at + 1 })} title={t("motion.moveTip")}
      data-gap={gap === at ? "before" : gap === count && at === count - 1 ? "after" : undefined}
      onPointerDown={(event) => (event.currentTarget.setPointerCapture(event.pointerId), (held.current = at))}
      onPointerMove={(event) => held.current !== null && setGap(gapAt(event.clientY))}
      onPointerUp={(event) => settle(event, true)} onPointerCancel={(event) => settle(event, false)}
      onKeyDown={(event: KeyboardEvent) => {
        const to = event.key === "ArrowUp" ? at - 1 : event.key === "ArrowDown" ? at + 1 : at;
        if (to === at || to < 0 || to >= count) return;
        event.preventDefault();
        onMove(at, to);
        setKeys(to);
      }}><GripMark /></button>
  );
  return <ol ref={list} className="motion-list" aria-labelledby={label}>{Array.from({ length: count }, (_, at) => row(at, grip(at)))}</ol>;
}

/** One thing animated: folded, its words, its effect and when it starts; open, the boxes that change it. */
function Animated({ at, effect, kinds, called, worded, open, lit, grip, onOpen, onRemove, onEffect, onWay, onParagraphs, onStart, onDuration, onDelay }: {
  at: number; effect: Effect; kinds: Kinds; called: string; worded: boolean; open: boolean; lit: boolean; grip: ReactNode;
  onOpen: () => void; onRemove: () => void; onEffect: (id: string) => void; onWay: (option: string) => void; onParagraphs: (on: boolean) => void;
  onStart: (start: Start) => void; onDuration: (ms: number) => void; onDelay: (ms: number) => void;
}) {
  const listed = kinds.effects.find(({ id }) => id === effect.effect);
  const named = effectName({ id: effect.effect, label: listed?.label ?? effect.effect, class: effect.class });
  const offered = effectClasses.map(([of, word]) => ({ group: t(word), of: kinds.effects.filter((one) => one.class === of).map((one): [string, string] => [one.id, effectName(one)]) }));
  const known = listed !== undefined && listed.class !== "path";
  const ways = known ? effectWays(listed) : [];
  const lasts = !["appear", "disappear"].includes(effect.effect) && effect.class !== "media";
  return (
    <li className="motion-card" data-lit={lit || undefined}>
      <div className="motion-row">
        <button type="button" className="motion-head" aria-expanded={open} onClick={onOpen}>
          <Caret open={open} /><small>{called}</small><span>{t("motion.card", { effect: named, start: t(startWords[effect.start]) })}</span>
        </button>
        {open ? <button type="button" className="round small" aria-label={t("motion.remove", { n: at + 1 })} title={t("motion.removeTip")} onClick={onRemove}><TrashIcon size={18} /></button> : grip}
      </div>
      {open && (
        <div className="motion-body">
          {changeable(effect) && <Choice hidden label={t("motion.effect")} value={effect.effect} choices={known ? offered : [[effect.effect, named], ...offered]} onChoose={onEffect} />}
          {ways.length > 0 && <Choice label={t("motion.way")} value={effect.option} choices={ways} onChoose={onWay} />}
          <Choice hidden label={t("motion.start")} value={effect.start} choices={starts.map(([start, word]): [Start, string] => [start, t(word)])} onChoose={onStart} />
          {worded && effect.paragraph === null && (
            <label className="part-check"><input type="checkbox" checked={effect.textBuild === "byParagraph"} onChange={(event) => onParagraphs(event.target.checked)} />{t("motion.byParagraph")}</label>
          )}
          {lasts && <Speed ms={effect.durationMs} onKeep={onDuration} />}
          <Delay ms={effect.delayMs} onKeep={onDelay} />
        </div>
      )}
    </li>
  );
}

/** Tells what a box was left with, once: as it is let go of or a key changes it, not at each step of a drag. */
function useKept(keep: () => void) {
  const box = useRef<HTMLInputElement>(null);
  const kept = useRef(keep);
  kept.current = keep;
  useEffect(() => {
    const one = box.current;
    const done = () => kept.current();
    one?.addEventListener("change", done);
    return () => one?.removeEventListener("change", done);
  }, []);
  return box;
}

/** How long it takes, from slow at one end to fast at the other. */
function Speed({ ms, onKeep }: { ms: number; onKeep: (ms: number) => void }) {
  const [now, setNow] = useState(ms);
  useEffect(() => setNow(ms), [ms]);
  const box = useKept(() => now !== ms && onKeep(now));
  const said = t("motion.seconds", { n: formatNumber(now / 1000, { maximumFractionDigits: 2 }) });
  return (
    <div className="motion-speed">
      <span><span>{t("motion.speed")}</span><output>{said}</output></span>
      <input ref={box} type="range" min={0} max={slowest} step={100} value={slowest - Math.min(now, slowest)} aria-label={t("motion.speed")} aria-valuetext={said}
        onChange={(event) => setNow(slowest - Number(event.target.value))} />
      <span aria-hidden><small>{t("motion.slow")}</small><small>{t("motion.fast")}</small></span>
    </div>
  );
}

/** How long it waits before it starts, typed in seconds. */
function Delay({ ms, onKeep }: { ms: number; onKeep: (ms: number) => void }) {
  const [typed, setTyped] = useState(String(ms / 1000));
  useEffect(() => setTyped(String(ms / 1000)), [ms]);
  const box = useKept(() => {
    const next = Math.round(Math.max(0, Math.min(600, Number(typed) || 0)) * 1000);
    if (next !== ms) onKeep(next);
    else setTyped(String(ms / 1000));
  });
  return (
    <label className="part-field motion-delay">
      <span>{t("motion.delay")}</span>
      <input ref={box} type="number" min={0} max={600} step={0.1} value={typed} onChange={(event) => setTyped(event.target.value)} />
    </label>
  );
}
