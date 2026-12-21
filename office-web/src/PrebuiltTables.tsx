// A spreadsheet's Insert › Prebuilt tables side sheet, as Google Sheets'
// Tables one: an empty table, then the categories, each opened to its
// tables, a table put in from the cell chosen by its Insert. (The original's
// AI table builder and its AI tables are left out with its assistant.)
import { useState, type ReactNode } from "react";
import { CalendarIcon, CaretDownIcon, CaretRightIcon, ChecklistIcon, CloseIcon, ListTableIcon, PeopleIcon, PersonIcon, TrendIcon } from "@leafen/shared-web/icons";
import { t } from "./i18n";
import { categories, insertPrebuilt, say, type Prebuilt } from "./menus/prebuiltTables";
import "./sheet-panels.css";
import "./prebuilt-tables.css";

type Engine = (command: string, params?: object) => Promise<unknown>;

const icons: Record<Prebuilt["icon"], ReactNode> = {
  tasks: <ChecklistIcon size={20} />, calendar: <CalendarIcon size={20} />, person: <PersonIcon size={20} />, people: <PeopleIcon size={20} />,
  money: <MoneyMark />, trend: <TrendIcon size={20} />,
};

export function PrebuiltTables({ one, ran, onRefused, onClose }: {
  /** The engine for one table put in, undone at once (oneUndo.ts). */
  one: () => Engine;
  ran: () => void;
  /** Says why the engine wouldn't do what was pressed for. */
  onRefused: (error: unknown) => void;
  onClose: () => void;
}) {
  const [open, setOpen] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const put = async (what: () => Promise<unknown>) => {
    setBusy(true);
    await what().catch(onRefused);
    setBusy(false);
    ran();
  };
  const row = (key: string, icon: ReactNode, name: string, insert: () => Promise<unknown>) => (
    <div key={key} className="prebuilt-row">
      {icon}<span>{name}</span>
      <button type="button" className="pill primary" disabled={busy} aria-label={t("prebuilt.insertNamed", { name })} onClick={() => void put(insert)}>{t("prebuilt.insert")}</button>
    </div>
  );
  return (
    <aside className="comments sheet-panel prebuilt-tables" aria-label={t("prebuilt.title")}>
      <div className="comments-head">
        <ListTableIcon size={20} />
        <h2>{t("prebuilt.title")}</h2>
        <button className="round small" aria-label={t("theme.closeSheet")} title={t("theme.closeSheet")} onClick={onClose}><CloseIcon /></button>
      </div>
      <div className="prebuilt-list">
        {row("empty", <ListTableIcon size={20} />, t("prebuilt.empty"), () => one()("insert.table", {}))}
        {categories.map((category) => (
          <section key={category.label} className="prebuilt-category">
            <button type="button" className="prebuilt-head" aria-expanded={open === category.label} onClick={() => setOpen(open === category.label ? null : category.label)}>
              {open === category.label ? <CaretDownIcon size={18} /> : <CaretRightIcon size={18} />}<span>{t(category.label)}</span>
            </button>
            {open === category.label && category.tables.map((table) => row(table.name, icons[table.icon], say(table.name), () => insertPrebuilt(one(), table, category)))}
          </section>
        ))}
      </div>
    </aside>
  );
}

/** A banknote, as the original marks its budget tables. */
function MoneyMark() {
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinejoin="round" aria-hidden>
      <path d="M3 7h18v10H3zM7 7a3 3 0 0 1-3 3M17 7a3 3 0 0 0 3 3M7 17a3 3 0 0 0-3-3M17 17a3 3 0 0 1 3-3" /><circle cx="12" cy="12" r="2.2" />
    </svg>
  );
}
