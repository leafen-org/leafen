// The small window that asks for what a menu's line needs — a name, a
// number, a comment's words — where the engine has no window of its own for it.
import { useLayoutEffect, useRef, useState } from "react";
import "../ask-window.css";
import { HelpIcon } from "@leafen/shared-web/icons";
import { useDraft } from "../drafts";
import { drawn } from "../engineCalls";
import { t, type MessageKey } from "../i18n";
import type { Ask, Field } from "./types";

/** What is said under a field: a line, or more of them one after another. */
const saidAbout = (about: MessageKey | MessageKey[]) => [about].flat().map((line) => t(line)).join(" ");

export function AskWindow({ ask, onClose, onFailed }: {
  ask: Ask;
  onClose: () => void;
  /** Where what was asked for couldn't be done: the window is gone by then, so the one that opened it says why. */
  onFailed: (error: unknown) => void;
}) {
  const [values, setValues] = useState<Record<string, string>>(() => Object.fromEntries(ask.fields.map(({ name, value = "" }) => [name, value])));
  const [busy, setBusy] = useState(false);
  const missing = ask.fields.some(({ name, optional, kind }) => kind !== "check" && !optional && !values[name]?.trim());
  // A comment's words, written and not added yet.
  useDraft(ask.fields.some(({ name, kind, value = "" }) => kind === "lines" && values[name].trim() !== value.trim()));
  // The caret before the words the first field has, or all of them chosen where they only stand in for a name.
  const form = useRef<HTMLFormElement>(null);
  useLayoutEffect(() => {
    const first = form.current?.querySelector<HTMLInputElement>(".field:first-of-type > input[type=text]");
    first?.setSelectionRange(0, ask.fields[0]?.chosen ? first.value.length : 0);
    // Only as it opens.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const press = () => {
    if (missing || busy) return;
    const given = Object.fromEntries(Object.entries(values).map(([name, value]) => [name, value.trim()]));
    if (!ask.waits) {
      onClose();
      // Asked within the press, as it was, for what needs one (a new tab, the clipboard).
      let doing: unknown;
      try {
        doing = ask.then(given);
      } catch (error) {
        return onFailed(error);
      }
      void Promise.resolve(doing).catch(onFailed);
      return;
    }
    // Pressed, it shows it is at work; the work starts once that is drawn.
    setBusy(true);
    void drawn().then(() => ask.then(given)).then(onClose, (error: unknown) => (onClose(), onFailed(error)));
  };
  const close = () => !busy && onClose();
  /** A field of the window, as its kind draws it. */
  const fieldOf = ({ name, label, text, kind = "text", choices = [], least, most, longest, placeholder, about, help, decimals }: Field, n: number) => {
    const common = { name, autoFocus: n === 0, value: values[name], "aria-describedby": about && `ask-${name}-about`,
      onChange: (event: { target: { value: string } }) => setValues({ ...values, [name]: event.target.value }) };
    if (kind === "check") {
      const line = (
        <label key={name} className="field check-line">
          <input type="checkbox" name={name} autoFocus={n === 0} checked={values[name] === "true"} aria-describedby={about && `ask-${name}-about`}
            onChange={(event) => setValues({ ...values, [name]: String(event.target.checked) })} />
          <span>{text ?? t(label)}</span>
        </label>
      );
      if (!about) return line;
      return (
        <div key={name} className="check-about">
          {line}
          <p>
            <span id={`ask-${name}-about`}>{saidAbout(about)}</span>
            {help && <a href={help.href} target="_blank" rel="noreferrer noopener" aria-label={t(help.label)} title={t(help.label)}><HelpIcon size={18} /></a>}
          </p>
        </div>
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
          <input {...common} type={kind === "number" ? "number" : "text"} className={decimals ? "decimal" : undefined} min={least} max={most} step={decimals ? "any" : undefined}
            maxLength={longest} placeholder={placeholder} />
        )}
        {about && <small className="field-about" id={`ask-${name}-about`}>{saidAbout(about)}</small>}
      </label>
    );
  };
  return (
    <div className="scrim">
      <form ref={form} className="dialog ask" role="dialog" aria-modal="true" aria-labelledby="ask-title"
        onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), close())} onSubmit={(event) => (event.preventDefault(), press())}>
        <h2 id="ask-title">{ask.titled ?? t(ask.title)}</h2>
        {(ask.said || ask.says) && <p className="dialog-said">{ask.said ?? t(ask.says!)}</p>}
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
        {ask.fields.map((field, n) => {
          const heading = field.heading && <h3 key={`${field.name}-heading`} className="ask-heading">{t(field.heading)}</h3>;
          return heading ? [heading, fieldOf(field, n)] : fieldOf(field, n);
        })}
        {ask.further && <a className="ask-further" href={ask.further.href} target="_blank" rel="noreferrer noopener">{t(ask.further.label)}</a>}
        <div className="dialog-buttons">
          {busy && <span className="ask-busy" role="progressbar" aria-label={t(ask.title)} />}
          {(ask.fields.length > 0 || ask.cancel) && <button type="button" className="pill" disabled={busy} onClick={onClose}>{t("home.cancel")}</button>}
          <button type="submit" className="pill primary" autoFocus={!ask.fields.length} disabled={missing || busy}>{t(ask.press ?? "ask.apply")}</button>
        </div>
      </form>
    </div>
  );
}
