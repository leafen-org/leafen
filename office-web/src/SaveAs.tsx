// The name an outside editor saves the file under, beside it: what the
// editor's own "Save as" asks its host for.
import { useState } from "react";
import { asName } from "@leafen/shared-web/countedWords";
import { t } from "./i18n";

export function SaveAs({ name, ending, onClose, onSave }: { name: string; ending: string; onClose: () => void; onSave: (name: string) => void }) {
  const [named, setNamed] = useState(() => asName(t("keep.copyName", { name })));
  const save = () => {
    const given = named.trim();
    if (given) onSave(`${given}${ending}`);
  };
  return (
    <div className="scrim">
      <form className="dialog" role="dialog" aria-modal="true" aria-labelledby="save-as-title"
        onKeyDown={(event) => event.key === "Escape" && onClose()} onSubmit={(event) => (event.preventDefault(), save())}>
        <h2 id="save-as-title">{t("outside.saveAs")}</h2>
        <label className="field">
          <span>{t("home.name")}</span>
          <input autoFocus required value={named} onChange={(event) => setNamed(event.target.value)} onFocus={(event) => event.target.select()} />
        </label>
        <p className="muted small">{t("outside.saveAsBody")}</p>
        <div className="dialog-buttons">
          <button type="button" className="pill" onClick={onClose}>{t("home.cancel")}</button>
          <button type="submit" className="pill primary" disabled={!named.trim()}>{t("outside.save")}</button>
        </div>
      </form>
    </div>
  );
}
