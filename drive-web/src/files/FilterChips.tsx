// The chips that narrow a list: each names its filter and opens its choices;
// one chosen takes the choice's name and an ✕ that lets it go.
import { useEffect, useId, useRef, useState, type KeyboardEvent as ReactKeyboardEvent, type ReactNode } from "react";
import { fromStart, startOf } from "@leafen/shared-web/readingSides";
import { formatDays } from "../format";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { dayFromToday } from "./searchQuery";
import { labelled } from "../i18n/joined";

type Point = { x: number; y: number };

/** One chip and what it opens, made by `children` at the point under it; `keep` finds the chip, a press on which closes that itself. */
export function Chip({ label, chosen, onClear, children }: { label: string; chosen?: string; onClear: () => void; children: (at: Point, close: () => void, keep: string) => ReactNode }) {
  const [at, setAt] = useState<Point | null>(null);
  const id = useId();
  return (
    <span data-chip={id} className={`chip${chosen ? " on" : ""}`}>
      <button
        type="button"
        className="chip-part"
        aria-haspopup="menu"
        aria-expanded={at !== null}
        aria-label={chosen ? labelled(label, chosen) : undefined}
        data-tip={chosen ?? label}
        onClick={(event) => {
          const box = event.currentTarget.getBoundingClientRect();
          setAt(at ? null : { x: startOf(box), y: box.bottom });
        }}
      >
        <span className="chip-label">{chosen ?? label}</span> <Icon name="drop" size={18} />
      </button>
      {chosen && (
        <button type="button" className="chip-part chip-off" aria-label={t("chip.remove", { name: chosen })} onClick={onClear}>
          <Icon name="close" size={16} />
        </button>
      )}
      {at && children(at, () => setAt(null), `[data-chip="${id}"]`)}
    </span>
  );
}

/** A chip whose choices are a menu's. */
export function FilterChip({ label, chosen, items, onClear }: { label: string; chosen?: string; items: MenuItem[]; onClear: () => void }) {
  return (
    <Chip label={label} chosen={chosen} onClear={onClear}>
      {(at, close, keep) => <Menu items={items} x={at.x} y={at.y} onClose={close} label={label} className="chip-menu" keep={keep} />}
    </Chip>
  );
}

/** A panel a chip opens that isn't a plain menu: it goes by a press elsewhere or Escape, and the keyboard goes back to the chip. */
export function ChipPanel({ at, keep, label, className, onClose, children }: {
  at: Point; keep: string; label: string; className: string; onClose: () => void; children: ReactNode;
}) {
  const box = useRef<HTMLDivElement>(null);
  const close = useRef(onClose);
  close.current = onClose;
  const [start, setStart] = useState(fromStart(at.x));
  useEffect(() => {
    const width = box.current?.offsetWidth ?? 0;
    setStart(Math.max(8, Math.min(fromStart(at.x), window.innerWidth - width - 8)));
    if (!box.current?.contains(document.activeElement)) box.current?.focus({ preventScroll: true });
    const away = (event: MouseEvent) => event.target instanceof Element && !event.target.closest(".menu-layer") && !event.target.closest(keep) && close.current();
    const key = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      event.stopPropagation();
      close.current();
    };
    window.addEventListener("mousedown", away, true);
    window.addEventListener("keydown", key);
    return () => {
      window.removeEventListener("mousedown", away, true);
      window.removeEventListener("keydown", key);
      // However it closes, its chip is where one goes on from, unless another place took the focus.
      const now = document.activeElement;
      if (!now || now === document.body || box.current?.contains(now)) document.querySelector<HTMLElement>(`${keep} button`)?.focus({ preventScroll: true });
    };
  }, [at, keep]);
  // Up and down go over its rows, not the list behind it.
  const onKeyDown = (event: ReactKeyboardEvent) => {
    const step = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
    if (!step || (event.target instanceof HTMLInputElement && event.target.type === "date")) return;
    event.preventDefault();
    event.stopPropagation();
    const rows = [...(box.current?.querySelectorAll<HTMLElement>(".menu-item") ?? [])];
    const from = rows.indexOf(document.activeElement as HTMLElement);
    rows[from < 0 ? (step > 0 ? 0 : rows.length - 1) : (from + step + rows.length) % rows.length]?.focus();
  };
  return (
    <div className="menu-layer">
      <div className={`menu ${className}`} role="dialog" aria-label={label} ref={box} tabIndex={-1} style={{ insetInlineStart: start, top: at.y }} onKeyDown={onKeyDown}>
        {children}
      </div>
    </div>
  );
}

const ranges = ["today", "week", "month", "thisYear", "lastYear"] as const;
type Range = (typeof ranges)[number];
export type Days = { after?: string; before?: string };

function daysOf(range: Range): Days {
  const year = new Date().getFullYear();
  switch (range) {
    case "today":
      return { after: dayFromToday(0) };
    case "week":
      return { after: dayFromToday(-6) };
    case "month":
      return { after: dayFromToday(-29) };
    case "thisYear":
      return { after: `${year}-01-01` };
    case "lastYear":
      return { after: `${year - 1}-01-01`, before: `${year}-01-01` };
  }
}

function rangeName(range: Range): string {
  const year = new Date().getFullYear();
  return t(`modified.${range}` as MessageKey, { year: String(range === "lastYear" ? year - 1 : year) });
}

/** When items changed: a span counted from today, which applies at once, or days of one's own. */
export function ModifiedChip({ picked, onPick }: { picked: Days; onPick: (days: Days) => void }) {
  const range = ranges.find((one) => {
    const days = daysOf(one);
    return days.after === picked.after && days.before === picked.before;
  });
  const own = !range && (picked.after || picked.before);
  const clear = () => onPick({});
  const chosen = range
    ? rangeName(range)
    : picked.after && picked.before
      ? formatDays(picked.after, picked.before)
      : picked.after
        ? t("modified.after", { day: formatDays(picked.after) })
        : picked.before
          ? t("modified.before", { day: formatDays(picked.before) })
          : undefined;
  return (
    <Chip label={t("chip.modified")} chosen={chosen} onClear={clear}>
      {(at, close, keep) => <RangePanel at={at} keep={keep} range={range} own={own ? picked : undefined} onPick={(days) => (onPick(days), close())} onClose={close} />}
    </Chip>
  );
}

function RangePanel({ at, keep, range, own, onPick, onClose }: {
  at: Point; keep: string; range?: Range; own?: Days; onPick: (days: Days) => void; onClose: () => void;
}) {
  const [days, setDays] = useState<Days>(own ?? {});
  const [open, setOpen] = useState(Boolean(own));
  const changed = (days.after ?? "") !== (own?.after ?? "") || (days.before ?? "") !== (own?.before ?? "");
  const row = (key: string, name: string, checked: boolean, pick: () => void, more = false) => (
    <button key={key} type="button" className={`menu-item range-item${more && open ? " open" : ""}`} role="menuitemradio" aria-checked={checked} aria-expanded={more ? open : undefined} onClick={pick}>
      <span className="menu-icon" aria-hidden>{checked && <Icon name="check" size={18} />}</span>
      <span className="menu-label">{name}</span>
      {more && <Icon name="right" size={18} />}
    </button>
  );
  const day = (name: "after" | "before") => (
    <label className="range-day">
      <span>{t(name === "after" ? "advanced.after" : "advanced.before")}</span>
      <input type="date" value={days[name] ?? ""} autoFocus={name === "after"} onChange={(event) => setDays({ ...days, [name]: event.target.value || undefined })} />
    </label>
  );
  return (
    <ChipPanel at={at} keep={keep} label={t("chip.modified")} className="range-panel" onClose={onClose}>
      <form onSubmit={(event) => (event.preventDefault(), changed && onPick(days))}>
        <div className="range-parts">
          <div className="range-list" role="group">
            {ranges.map((one) => row(one, rangeName(one), range === one, () => onPick(range === one ? {} : daysOf(one))))}
            {row("own", t("modified.custom"), Boolean(own), () => setOpen(true), true)}
          </div>
          {open && (
            <div className="range-days">
              {day("after")}
              {day("before")}
            </div>
          )}
        </div>
        <div className="range-foot">
          <button type="button" className="text-button" disabled={!range && !own && !days.after && !days.before} onClick={() => onPick({})}>
            {t("modified.clear")}
          </button>
          <span className="grow" />
          <button type="button" className="text-button" onClick={onClose}>
            {t("dialog.cancel")}
          </button>
          <button type="submit" className="text-button" disabled={!changed}>
            {t("modified.apply")}
          </button>
        </div>
      </form>
    </ChipPanel>
  );
}
