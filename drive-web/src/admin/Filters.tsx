// What narrows a list of the console: a chip for each filter on, pressed to
// change it or taken off by its cross, and one that adds another from those the
// list has.
import { useEffect, useRef, useState } from "react";
import { startOf } from "@leafen/shared-web/readingSides";
import { language, t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { Menu } from "../Menu";
import { called, PersonField } from "./parts";
import type { Notify } from "./useAdmin";

export type Filter = { id: string; label: MessageKey } & ({ kind: "text" | "person" | "dates" } | { kind: "choice"; options: { value: string; label: string }[] });

/** The filters on, each with its value and how its chip says it. */
export type Filtered = Record<string, { value: string; shown: string }>;

/** A span of days as a filter keeps it: the first and the last, either of them open. */
export const span = (value = "/") => ({ from: value.split("/")[0] ?? "", to: value.split("/")[1] ?? "" });

/** A span of days with how a chip says it. */
export function dates(from: string, to: string) {
  const day = (value: string) => new Date(`${value}T00:00:00`).toLocaleDateString(language(), { year: "2-digit", month: "numeric", day: "numeric" });
  return { value: `${from}/${to}`, shown: from && to ? `${day(from)} – ${day(to)}` : from ? t("admin.filter.after", { date: day(from) }) : t("admin.filter.before", { date: day(to) }) };
}

/** `menu`: the filters' other look, a "Add a filter ▾" text button over its page's table, not a chip inside a
   box. */
export function Filters({ filters, on, change, notify, menu }: { filters: Filter[]; on: Filtered; change: (on: Filtered) => void; notify: Notify; menu?: boolean }) {
  const [adding, setAdding] = useState<{ x: number; y: number } | null>(null);
  const [editing, setEditing] = useState<string | null>(null);
  const open = filters.find((filter) => filter.id === editing);
  const without = (id: string) => Object.fromEntries(Object.entries(on).filter(([each]) => each !== id));
  const left = filters.filter((filter) => !on[filter.id] && filter.id !== editing);
  // A choice is said by its option's name once the options are read, as a filter that came with the page before them.
  const said = (filter: Filter) => (filter.kind === "choice" && filter.options.find((option) => option.value === on[filter.id].value)?.label) || on[filter.id].shown;
  return (
    <div className={`ac-filters${menu ? " bare" : ""}`}>
      {filters.filter((filter) => on[filter.id] || filter.id === editing).map((filter) => (
        <span key={filter.id} className="ac-filter">
          <button aria-expanded={editing === filter.id} onClick={() => setEditing(filter.id)}>{t(filter.label)}{on[filter.id] && `: ${said(filter)}`}</button>
          <button className="ac-filter-off" aria-label={t("admin.filter.off", { filter: t(filter.label) })} onClick={() => (change(without(filter.id)), setEditing(null))}><Icon name="close" size={14} /></button>
          {open?.id === filter.id && (
            <Editor filter={open} value={on[filter.id]?.value ?? ""} notify={notify} close={() => setEditing(null)}
              keep={(kept) => (change(kept.value ? { ...on, [filter.id]: kept } : without(filter.id)), setEditing(null))} />
          )}
        </span>
      ))}
      {left.length > 0 && (
        <button className={menu ? "text-button ac-filter-menu" : "ac-filter add"} aria-haspopup="menu" onClick={(event) => {
          const at = event.currentTarget.getBoundingClientRect();
          setAdding({ x: startOf(at), y: at.bottom + 4 });
        }}>{menu ? <>{t("admin.filter.add")}<Icon name="drop" size={20} /></> : <><Icon name="plus" size={16} />{t("admin.filter.add")}</>}</button>
      )}
      <span className="grow" />
      {Object.keys(on).length > 0 && <button className="text-button" onClick={() => (change({}), setEditing(null))}>{t("admin.filter.clear")}</button>}
      {adding && <Menu x={adding.x} y={adding.y} onClose={() => setAdding(null)} label={t("admin.filter.add")} items={left.map((filter) => ({ label: t(filter.label), onSelect: () => setEditing(filter.id) }))} />}
    </div>
  );
}

function Editor({ filter, value, keep, close, notify }: { filter: Filter; value: string; keep: (kept: Filtered[string]) => void; close: () => void; notify: Notify }) {
  const [text, setText] = useState(value);
  const box = useRef<HTMLFormElement>(null);
  useEffect(() => {
    box.current?.querySelector<HTMLElement>("input, select")?.focus();
    const away = (event: MouseEvent) => !box.current?.contains(event.target as Node) && close();
    window.addEventListener("mousedown", away);
    return () => window.removeEventListener("mousedown", away);
  }, []);
  const { from, to } = span(text || "/");
  const apply = () => {
    if (filter.kind === "dates") return keep(from || to ? dates(from, to) : { value: "", shown: "" });
    keep({ value: text.trim(), shown: text.trim() });
  };
  return (
    <form ref={box} className="ac-filter-editor" onSubmit={(event) => (event.preventDefault(), apply())} onKeyDown={(event) => event.key === "Escape" && close()}>
      {filter.kind === "person" ? <PersonField value={null} label={t(filter.label)} notify={notify} onChange={(person) => person && keep({ value: person.id, shown: called(person) })} />
        : filter.kind === "choice" ? (
          <select value={text} aria-label={t(filter.label)} onChange={(event) => keep({ value: event.target.value, shown: event.target.selectedOptions[0].text })}>
            <option value="" disabled>{t(filter.label)}</option>
            {filter.options.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}
          </select>
        ) : filter.kind === "dates" ? (
          <>
            <label>{t("admin.restoreData.from")}<input type="date" value={from} max={to || undefined} onChange={(event) => setText(`${event.target.value}/${to}`)} /></label>
            <label>{t("admin.restoreData.to")}<input type="date" value={to} min={from || undefined} onChange={(event) => setText(`${from}/${event.target.value}`)} /></label>
          </>
        ) : <input value={text} aria-label={t(filter.label)} onChange={(event) => setText(event.target.value)} />}
      {(filter.kind === "text" || filter.kind === "dates") && <button className="text-button">{t("admin.filter.apply")}</button>}
    </form>
  );
}
