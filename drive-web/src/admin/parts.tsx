// What the console's screens are made of: where a page is (crumbs), the
// units to choose from, a person's picture, finding one person by a few
// letters, and going through a list a page at a time.
import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { initials } from "../format";
import { t } from "../i18n";
import { Icon } from "../icons";
import { go } from "../router";
import { adminApi, type AdminUser, type OrgUnit } from "./adminApi";
import { bareId, failed, unitName, unitTree, type AdminData, type Notify, type Pages } from "./useAdmin";

/** The address of a screen of the console. */
export const addressOf = (path: string) => `/drive/ac${path ? `/${path}` : ""}`;

/** A link to a screen of the console, opened without loading the page again. */
export function ConsoleLink({ path, className, children }: { path: string; className?: string; children: ReactNode }) {
  return (
    <a className={className ?? "ac-link"} href={addressOf(path)} onClick={(event) => {
      if (event.metaKey || event.ctrlKey || event.shiftKey || event.button !== 0) return;
      event.preventDefault();
      event.stopPropagation();
      go(addressOf(path));
    }}>
      {children}
    </a>
  );
}

/** A step of the way to a page; one with a path opens it. */
export type Step = { path?: string; name: string };

export function Crumbs({ steps }: { steps: Step[] }) {
  return (
    <nav className="ac-crumbs" aria-label={t("admin.crumbs")}>
      {steps.map((step, at) => (
        <span key={at} className="ac-crumb">
          {at > 0 && <Icon name="right" size={16} />}
          {step.path === undefined ? <span aria-current={at === steps.length - 1 ? "page" : undefined}>{step.name}</span> : <ConsoleLink path={step.path}>{step.name}</ConsoleLink>}
        </span>
      ))}
    </nav>
  );
}

export type UnitRow = { unit: OrgUnit; id: string; depth: number; parent: boolean; opened: boolean; path?: string };

/**
 * The units a tree shows now: those whose units above are all open, the top
 * one's at first, with the units above `current`; or, with a text, every unit
 * whose name holds it, each with its path.
 */
export function useUnitRows(data: AdminData, current: string, text = ""): [rows: UnitRow[], turn: (id: string) => void, show: (id: string) => void] {
  const [open, setOpen] = useState<Record<string, boolean>>({});
  const above = (unit: OrgUnit) => unit.parentOrgUnitId?.replace(/^id:/, "") ?? "";
  const parents = new Set(data.units.map(above));
  const way = new Set([bareId(data.root)]);
  for (let at = data.units.find((unit) => bareId(unit) === current); at && above(at) && !way.has(above(at)); at = data.units.find((unit) => bareId(unit) === above(at!))) way.add(above(at));
  const isOpen = (id: string) => open[id] ?? way.has(id);
  const rows: UnitRow[] = [];
  const shut = new Set<string>();
  const wanted = text.trim().toLowerCase();
  for (const { unit, depth } of unitTree(data)) {
    const id = bareId(unit);
    if (wanted) {
      if (unitName(data, unit).toLowerCase().includes(wanted)) rows.push({ unit, id, depth: 0, parent: false, opened: false, path: unit.orgUnitPath });
      continue;
    }
    if (shut.has(above(unit))) {
      shut.add(id);
      continue;
    }
    if (!isOpen(id)) shut.add(id);
    rows.push({ unit, id, depth, parent: parents.has(id), opened: isOpen(id) });
  }
  return [rows, (id) => setOpen({ ...open, [id]: !isOpen(id) }), (id) => setOpen({ ...open, [id]: true })];
}

/** The button that opens and closes a unit's units, or the room it would take. */
export function UnitTurn({ data, row, turn }: { data: AdminData; row: UnitRow; turn: (id: string) => void }) {
  if (!row.parent) return <span className="ac-turn" />;
  const name = unitName(data, row.unit);
  return (
    <button className="ac-turn" aria-expanded={row.opened} aria-label={t(row.opened ? "admin.units.close" : "admin.units.open", { unit: name })} onClick={() => turn(row.id)}>
      <Icon name={row.opened ? "drop" : "submenu"} size={20} />
    </button>
  );
}

/**
 * The units as a tree to choose one from — or, with `many`, several, each turned on and off —, found by a few letters in
 * the original's round search box; a dot beside those `marked` says hold a setting of their own.
 */
export function UnitTree({ data, current, choose, marked, many, under }: {
  data: AdminData; current: string | null; choose: (id: string) => void; marked?: (id: string) => boolean; many?: string[];
  /** What stands between the search box and the units: the shared drives page's single or multi select. */
  under?: ReactNode;
}) {
  const [text, setText] = useState("");
  const [rows, turn] = useUnitRows(data, current ?? "", text);
  const on = (id: string) => (many ? many.includes(id) : id === current);
  return (
    <div className="ac-tree">
      <label className="ac-pill-search">
        <Icon name="search" size={20} />
        <input type="search" value={text} onChange={(event) => setText(event.target.value)} placeholder={t("admin.units.search")} aria-label={t("admin.units.search")} />
      </label>
      {under}
      {text && rows.length === 0 && <p className="muted small">{t("admin.units.none")}</p>}
      {rows.map((row) => (
        <span key={row.id} className={`ac-unit-row${on(row.id) ? " current" : ""}`} style={{ paddingInlineStart: row.depth * 20 }}>
          <UnitTurn data={data} row={row} turn={turn} />
          <button className="ac-unit" aria-current={!many && on(row.id)} aria-pressed={many ? on(row.id) : undefined} title={row.unit.orgUnitPath}
            onClick={() => choose(row.id)}>
            {unitName(data, row.unit)}
            {row.path && row.path !== "/" && <span className="muted small"><br />{row.path}</span>}
          </button>
          {marked?.(row.id) && <span className="ac-dot" role="img" title={t("admin.units.overrides")} aria-label={t("admin.units.overrides")} />}
        </span>
      ))}
    </div>
  );
}

/** The left side of a list: everyone's and everything, or only what is in one unit and those below it. */
export function UnitChooser({ data, current, choose, all, one }: { data: AdminData; current: string; choose: (id: string) => void; all: string; one: string }) {
  return (
    <aside className="ac-side">
      <div className="ac-side-head"><h2>{t("admin.units.every")}</h2></div>
      <div className="ac-part-body">
        <label className="ac-choice"><input type="radio" name="units" checked={!current} onChange={() => choose("")} />{all}</label>
        <label className="ac-choice"><input type="radio" name="units" checked={Boolean(current)} onChange={() => choose(bareId(data.root))} />{one}</label>
        <UnitTree data={data} current={current || null} choose={choose} />
      </div>
      <ConsoleLink path="orgunits" className="text-button ac-side-foot">{t("admin.units.manage")}</ConsoleLink>
    </aside>
  );
}

/** One unit to choose, `without` and the units below it left out. */
export function UnitPicker({ data, value, onChange, label, without, off }: { data: AdminData; value: string; onChange: (id: string) => void; label: string; without?: OrgUnit; off?: boolean }) {
  const below = (unit: OrgUnit) => without && (unit.orgUnitPath === without.orgUnitPath || unit.orgUnitPath.startsWith(`${without.orgUnitPath}/`));
  return (
    <select value={value} disabled={off} onChange={(event) => onChange(event.target.value)} aria-label={label}>
      {unitTree(data).filter(({ unit }) => !below(unit)).map(({ unit, depth }) => (
        <option key={unit.orgUnitId} value={bareId(unit)}>{" ".repeat(depth * 3) + unitName(data, unit)}</option>
      ))}
    </select>
  );
}

/** A person's picture, or the first letter of their name. */
export function Photo({ name, photo, size = 28 }: { name: string; photo?: string; size?: number }) {
  return photo ? <img className="ac-photo" src={photo} alt="" width={size} height={size} /> : <span className="avatar">{initials(name)}</span>;
}

/** What a person is called: their name, or their address where they have none. */
export const called = (user: AdminUser) => user.name.fullName || user.primaryEmail;

/** Finds one person of the organization by a few letters of their name or address. */
export function PersonField({ value, onChange, label, notify }: { value: AdminUser | null; onChange: (person: AdminUser | null) => void; label: string; notify: Notify }) {
  const [text, setText] = useState("");
  const [found, setFound] = useState<AdminUser[] | null>(null);
  const [current, setCurrent] = useState(0);
  const field = useRef<HTMLSpanElement>(null);
  const list = useId();
  useEffect(() => {
    if (!text.trim()) return setFound(null);
    let live = true;
    const wait = window.setTimeout(() => {
      adminApi.users({ text: text.trim(), most: 10 }).then((answer) => live && (setFound(answer.users), setCurrent(0)), (error) => live && failed(notify)(error));
    }, 150);
    return () => {
      live = false;
      window.clearTimeout(wait);
    };
  }, [text]);
  const choose = (person: AdminUser) => {
    onChange(person);
    setText("");
    setFound(null);
  };
  return (
    <span className="ac-find" ref={field} onBlur={(event) => !field.current?.contains(event.relatedTarget) && setFound(null)}>
      <input role="combobox" aria-label={label} aria-expanded={Boolean(found)} aria-controls={list} placeholder={t("admin.findPerson")}
        value={text || (value ? `${called(value)} <${value.primaryEmail}>` : "")}
        onChange={(event) => {
          if (value) onChange(null);
          // The first key over a chosen person starts a new search rather than adding to their name.
          setText(value ? event.target.value.replace(`${called(value)} <${value.primaryEmail}>`, "") : event.target.value);
        }}
        onKeyDown={(event) => {
          if (event.key === "Escape") setFound(null);
          if (!found?.length) return;
          if (event.key === "ArrowDown" || event.key === "ArrowUp") {
            event.preventDefault();
            setCurrent((current + (event.key === "ArrowDown" ? 1 : found.length - 1)) % found.length);
          } else if (event.key === "Enter") {
            event.preventDefault();
            choose(found[current]);
          }
        }} />
      {found && (
        <span className="ac-found" role="listbox" id={list}>
          {found.length === 0 && <span className="muted ac-unit">{t("admin.users.none")}</span>}
          {found.map((person, at) => (
            <button key={person.id} type="button" role="option" aria-selected={at === current} className={at === current ? "current" : ""} onClick={() => choose(person)}>
              <Photo name={called(person)} photo={person.thumbnailPhotoUrl} />
              <span>{called(person)}<br /><span className="muted small">{person.primaryEmail}</span></span>
            </button>
          ))}
        </span>
      )}
    </span>
  );
}

/** How many rows a page of a list holds. */
export const pageSizes = [10, 20, 30, 40, 50];

/** The foot of a list read a page at a time: how many rows a page holds, which one this is, and the way to the others. */
export function PageFoot<Row>({ pages, size, setSize }: { pages: Pages<Row>; size: number; setSize: (size: number) => void }) {
  return (
    <div className="ac-foot">
      <label>{t("admin.page.rows")}
        <select value={size} onChange={(event) => setSize(Number(event.target.value))}>{pageSizes.map((each) => <option key={each}>{each}</option>)}</select>
      </label>
      <span>{t("admin.page", { page: pages.page })}</span>
      <button className="icon-button small ac-first" aria-label={t("admin.page.first")} disabled={!pages.first} onClick={pages.first}><Icon name="left" size={18} /></button>
      <button className="icon-button small" aria-label={t("admin.page.previous")} disabled={!pages.previous} onClick={pages.previous}><Icon name="left" size={18} /></button>
      <button className="icon-button small" aria-label={t("admin.page.next")} disabled={!pages.next} onClick={pages.next}><Icon name="right" size={18} /></button>
    </div>
  );
}
