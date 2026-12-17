// Insert › Smart chips › Dropdown and Set column type › Dropdown: the
// dropdown's options, as the original's window — a row for each, one more
// added, one taken out — saved as the drop-down list the file keeps
// (smartChips.ts, chipColumns.ts).
import { useState } from "react";
import { CloseIcon, PlusIcon } from "@leafen/shared-web/icons";
import { t } from "../i18n";

/** The most a drop-down list keeps, as Word does. */
const most = 25;

export function DropdownWindow({ onSave, onClose }: { onSave: (items: string[]) => void; onClose: () => void }) {
  const [options, setOptions] = useState(() => [t("chips.option", { n: 1 }), t("chips.option", { n: 2 })]);
  const kept = options.map((one) => one.trim()).filter(Boolean);
  const set = (at: number, value: string) => setOptions(options.map((one, n) => (n === at ? value : one)));
  return (
    <div className="scrim">
      <form className="dialog dropdown-window" role="dialog" aria-modal="true" aria-labelledby="dropdown-title"
        onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}
        onSubmit={(event) => {
          event.preventDefault();
          if (!kept.length) return;
          onClose();
          onSave([...new Set(kept)]);
        }}>
        <h2 id="dropdown-title">{t("chips.dropdownTitle")}</h2>
        <ol className="dropdown-options">
          {options.map((one, n) => (
            <li key={n}>
              <input autoFocus={n === 0} value={one} aria-label={t("chips.option", { n: n + 1 })} maxLength={255} onChange={(event) => set(n, event.target.value)} />
              <button type="button" className="round small" aria-label={t("chips.removeOption")} title={t("chips.removeOption")} disabled={options.length < 2}
                onClick={() => setOptions(options.filter((_, at) => at !== n))}><CloseIcon size={18} /></button>
            </li>
          ))}
        </ol>
        <button type="button" className="dropdown-add" disabled={options.length >= most}
          onClick={() => setOptions([...options, t("chips.option", { n: options.length + 1 })])}><PlusIcon size={18} />{t("chips.addOption")}</button>
        <div className="dialog-buttons">
          <button type="button" className="pill" onClick={onClose}>{t("home.cancel")}</button>
          <button type="submit" className="pill primary" disabled={!kept.length}>{t("chips.save")}</button>
        </div>
      </form>
    </div>
  );
}
