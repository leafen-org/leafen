// The small window that asks for what a menu's line needs — a name, a
// number, a comment's words — where the engine has no window of its own for it.
import { useState } from "react";
import { useDraft } from "../drafts";
import { t } from "../i18n";
import type { Ask } from "./types";

export function AskWindow({ ask, onClose }: { ask: Ask; onClose: () => void }) {
  const [values, setValues] = useState<Record<string, string>>(() => Object.fromEntries(ask.fields.map(({ name, value = "" }) => [name, value])));
  const missing = ask.fields.some(({ name, optional, kind }) => kind !== "check" && !optional && !values[name]?.trim());
  // A comment's words, written and not added yet.
  useDraft(ask.fields.some(({ name, kind, value = "" }) => kind === "lines" && values[name].trim() !== value.trim()));
  const press = () => {
    if (missing) return;
    onClose();
    void ask.then(Object.fromEntries(Object.entries(values).map(([name, value]) => [name, value.trim()])));
  };
  return (
    <div className="scrim">
      <form className="dialog" role="dialog" aria-modal="true" aria-labelledby="ask-title"
        onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())} onSubmit={(event) => (event.preventDefault(), press())}>
        <h2 id="ask-title">{t(ask.title)}</h2>
        {ask.says && <p className="dialog-said">{t(ask.says)}</p>}
        {ask.told && (
          <dl className="told">
            {ask.told.map(([label, value]) => (
              <div key={label}>
                <dt>{t(label)}</dt>
                <dd>{value}</dd>
              </div>
            ))}
          </dl>
        )}
        {ask.fields.map(({ name, label, text, kind = "text", choices = [], least, most, longest, placeholder }, n) => {
          const common = { name, autoFocus: n === 0, value: values[name], onChange: (event: { target: { value: string } }) => setValues({ ...values, [name]: event.target.value }) };
          if (kind === "check") {
            return (
              <label key={name} className="field check-line">
                <input type="checkbox" name={name} autoFocus={n === 0} checked={values[name] === "true"}
                  onChange={(event) => setValues({ ...values, [name]: String(event.target.checked) })} />
                <span>{text ?? t(label)}</span>
              </label>
            );
          }
          return (
            <label key={name} className="field">
              <span>{text ?? t(label)}</span>
              {kind === "choice" ? (
                <select {...common}>{choices.map((choice) => <option key={choice.value} value={choice.value}>{choice.label}</option>)}</select>
              ) : kind === "lines" ? (
                <textarea {...common} rows={4} />
              ) : (
                <input {...common} type={kind === "number" ? "number" : "text"} min={least} max={most} maxLength={longest} placeholder={placeholder} />
              )}
            </label>
          );
        })}
        <div className="dialog-buttons">
          {(ask.fields.length > 0 || ask.cancel) && <button type="button" className="pill" onClick={onClose}>{t("home.cancel")}</button>}
          <button type="submit" className="pill primary" autoFocus={!ask.fields.length} disabled={missing}>{t(ask.press ?? "ask.apply")}</button>
        </div>
      </form>
    </div>
  );
}
