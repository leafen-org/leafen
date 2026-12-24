// What the side sheets of a sheet's charts, theme and rules (ChartEditor.tsx, SheetThemes.tsx, RulesPanel.tsx) and of a
// presentation's motion and themes (MotionPanel.tsx, SlideThemes.tsx) are made of: the head with its Close, two tabs, a
// range of cells typed or taken from the cells chosen, a button that opens a palette or a set of samples under it, and a
// list to choose from. All go by the keys as by the pointer: Escape closes what a button opened, and the button has the
// keys again.
import { useEffect, useId, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { CaretDownIcon, CloseIcon, GridIcon } from "@leafen/shared-web/icons";
import { entered } from "./entered";
import { t } from "./i18n";
import { Colours } from "./menus/Colours";
import "./sheet-panels.css";
import "./panel-parts.css";

// Whether the last thing the person did was by the keys: heard on the window, before the page takes a shortcut there.
let byKeys = false;
if (typeof window !== "undefined") {
  window.addEventListener("keydown", () => void (byKeys = true), true);
  window.addEventListener("pointerdown", () => void (byKeys = false), true);
}
/** Gives a side sheet opened by the keys the keys, once it is drawn; one opened by the pointer leaves them with the document. */
export function keysToPanel(): void {
  if (!byKeys) return;
  const drawn = (left: number) => window.setTimeout(() => {
    const first = document.querySelector<HTMLElement>([".part-first", "[role=tab][aria-selected=true]", "li button", ".pill"].map((one) => `.sheet-panel ${one}`).join());
    if (first) first.focus();
    else if (left) drawn(left - 1);
  }, 50);
  drawn(40);
}

export function PanelHead({ icon, title, onClose }: { icon?: ReactNode; title: string; onClose: () => void }) {
  return (
    <div className="comments-head part-head">
      {icon}
      <h2>{title}</h2>
      <button className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
    </div>
  );
}

/** Tabs over a side sheet's halves: the arrows go from one to the next, and choose it. */
export function PartTabs<Tab extends string>({ tabs, now, label, onChoose }: { tabs: [Tab, string][]; now: Tab; label: string; onChoose: (tab: Tab) => void }) {
  const list = useRef<HTMLDivElement>(null);
  const go = (event: KeyboardEvent) => {
    const ahead = getComputedStyle(event.currentTarget).direction === "rtl" ? "ArrowLeft" : "ArrowRight";
    if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
    event.preventDefault();
    const at = (tabs.findIndex(([tab]) => tab === now) + (event.key === ahead ? 1 : tabs.length - 1)) % tabs.length;
    onChoose(tabs[at][0]);
    list.current?.querySelectorAll("button")[at]?.focus();
  };
  return (
    <div ref={list} className="part-tabs" role="tablist" aria-label={label} onKeyDown={go}>
      {tabs.map(([tab, name]) => (
        <button key={tab} type="button" role="tab" aria-selected={tab === now} tabIndex={tab === now ? 0 : -1} onClick={() => onChoose(tab)}>{name}</button>
      ))}
    </div>
  );
}

/** A range of cells, kept as Enter is pressed or the box is left; the button beside it takes the cells chosen in the sheet now. */
export function RangeField({ label, value, chosen, onKeep }: { label: string; value: string; chosen: () => Promise<string>; onKeep: (range: string) => void }) {
  const [typed, setTyped] = useState(value);
  useEffect(() => setTyped(value), [value]);
  const id = useId();
  const keep = (range: string) => range.trim() !== value && onKeep(range.trim());
  return (
    <div className="part-field">
      <label htmlFor={id}>{label}</label>
      <span className="part-range" dir="ltr">
        <input id={id} spellCheck={false} autoComplete="off" value={typed} onChange={(event) => setTyped(event.target.value)} onKeyDown={(event) => entered(event) && keep(typed)}
          onBlur={() => keep(typed)} />
        <button type="button" aria-label={t("part.takeChosen")} title={t("part.takeChosen")} onClick={() => void chosen().then((range) => (setTyped(range), keep(range)))}><GridIcon size={18} /></button>
      </span>
    </div>
  );
}

/** A button and what it opens under it, closed by Escape, by a press elsewhere, and by a choice in it (`close`). */
export function Opens({ className = "", label, face, children }: { className?: string; label: string; face: ReactNode; children: (close: () => void) => ReactNode }) {
  const [open, setOpen] = useState(false);
  const whole = useRef<HTMLSpanElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const close = () => (setOpen(false), button.current?.focus());
  useEffect(() => {
    if (!open) return;
    whole.current?.querySelector<HTMLElement>(".part-over")?.scrollIntoView({ block: "nearest" });
    whole.current?.querySelector<HTMLElement>(".part-over button, .part-over input")?.focus({ preventScroll: true });
    const elsewhere = (event: PointerEvent) => whole.current?.contains(event.target as Node) || setOpen(false);
    document.addEventListener("pointerdown", elsewhere, true);
    return () => document.removeEventListener("pointerdown", elsewhere, true);
  }, [open]);
  return (
    <span ref={whole} className={`part-opens ${className}`}
      onKeyDown={(event) => open && event.key === "Escape" && (event.stopPropagation(), event.preventDefault(), close())}
      onBlur={(event) => open && event.relatedTarget && !whole.current?.contains(event.relatedTarget) && setOpen(false)}>
      <button ref={button} type="button" aria-label={label} title={label} aria-haspopup="dialog" aria-expanded={open} onClick={() => setOpen(!open)}>{face}<CaretDownIcon size={14} /></button>
      {open && <div className="part-over" role="dialog" aria-label={label}>{children(close)}</div>}
    </span>
  );
}

/** A colour, and the palette it is picked in. */
export function ColourField({ label, colour, none, face, onPick }: { label: string; colour: string | null; none?: "colour.reset"; face?: ReactNode; onPick: (colour: string | null) => void }) {
  return (
    <Opens className="part-colour" label={label} face={face ?? <i style={{ background: colour ? `#${colour}` : undefined }} data-none={colour ? undefined : ""} />}>
      {(close) => <Colours none={none} current={colour} theme="sheets" onPick={(picked) => (close(), onPick(picked))} />}
    </Opens>
  );
}

const offered = ([value, name]: readonly [string, string]) => <option key={value} value={value}>{name}</option>;
/** Choices of one kind, under the kind's name. */
type Grouped<Value extends string> = { group: string; of: readonly (readonly [Value, string])[] };
/** A list to choose one of, "line" parting them, or under their kinds' names. */
export function Choice<Value extends string>({ label, value, choices, hidden, onChoose }: {
  label: string; value: Value; choices: readonly (readonly [Value, string] | "line" | Grouped<Value>)[];
  /** Its label is said alone, not shown. */
  hidden?: boolean;
  onChoose: (value: Value) => void;
}) {
  const id = useId();
  return (
    <div className="part-field">
      {!hidden && <label htmlFor={id}>{label}</label>}
      <select id={id} aria-label={hidden ? label : undefined} value={value} onChange={(event) => onChoose(event.target.value as Value)}>
        {choices.map((choice, at) => (choice === "line" ? <hr key={at} />
          : "group" in choice ? <optgroup key={at} label={choice.group}>{choice.of.map(offered)}</optgroup> : offered(choice)))}
      </select>
    </div>
  );
}
