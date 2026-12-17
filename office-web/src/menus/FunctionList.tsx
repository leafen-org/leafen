// Help › Function list of a workbook only read, as the original's page of its
// functions: each one's type, name, syntax and what it does, the type by the
// original's own categories (sheetsMore.ts), found by a word of any of them.
// They are the editor's, read of its engine (reading.tsx); null while they come.
import { useMemo, useState } from "react";
import { CloseIcon, SearchIcon } from "@leafen/shared-web/icons";
import { t } from "../i18n";
import { categoryOf } from "./sheetsMore";
import "./function-list.css";

/** A function as the spreadsheet's engine lists it (formulas.functions). */
export type Fn = { name: string; category: string; signature?: string; description?: string };

export function FunctionList({ functions, onClose }: { functions: Fn[] | null; onClose: () => void }) {
  const [sought, setSought] = useState("");
  const rows = useMemo(() => (functions ?? []).map((fn) => {
    const type = categoryOf(fn);
    return { ...fn, type: type ? t(type) : fn.category };
  }).sort((one, other) => one.type.localeCompare(other.type) || one.name.localeCompare(other.name)), [functions]);
  const words = sought.trim().toLowerCase();
  const shown = words ? rows.filter((row) => [row.type, row.name, row.signature, row.description].some((part) => part?.toLowerCase().includes(words))) : rows;
  return (
    <div className="scrim" onMouseDown={(event) => event.target === event.currentTarget && onClose()}>
      <div className="dialog keys-window function-list" role="dialog" aria-modal="true" aria-labelledby="function-list-title"
        onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}>
        <div className="keys-head">
          <h2 id="function-list-title">{t("help.functions")}</h2>
          <button type="button" className="round" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
        </div>
        <label className="keys-search">
          <SearchIcon size={20} />
          <input autoFocus value={sought} placeholder={t("fn.search")} aria-label={t("fn.search")} onChange={(event) => setSought(event.target.value)} />
        </label>
        <div className="keys-list">
          {functions === null ? <p className="keys-none">{t("app.loading")}</p> : (
            <table>
              <thead>
                <tr><th>{t("fn.type")}</th><th>{t("fn.name")}</th><th>{t("fn.syntax")}</th><th>{t("fn.description")}</th></tr>
              </thead>
              <tbody>
                {shown.map((row) => (
                  <tr key={row.name}><td>{row.type}</td><td>{row.name}</td><td><code>{row.signature ?? row.name}</code></td><td>{row.description}</td></tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </div>
    </div>
  );
}
