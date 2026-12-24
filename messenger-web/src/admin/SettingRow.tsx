// One line of the settings and permissions: its title and what it does, `열기`
// opening what it is set to beneath, `저장` keeping a change of it and saying
// so in its own place until it is changed again; a line with nothing to open
// links on instead.
import { useState, type ReactNode } from "react";

import * as I from "../icons";
import type { Words } from "../words";

export function SettingRow<T>(o: {
  t: Words;
  title: string;
  help: ReactNode;
  // What it is set to now; null while it is read.
  value: T | null;
  save: (draft: T) => Promise<boolean>;
  // Whether a change can be kept as it is; always, where it isn't said.
  ready?: (draft: T) => boolean;
  children: (draft: T, set: (next: T) => void) => ReactNode;
}) {
  const { t } = o;
  const [draft, setDraft] = useState<T | null>(null);
  const [busy, setBusy] = useState(false);
  const [kept, setKept] = useState(false);
  const open = draft !== null;
  const change = (next: T | null) => (setKept(false), setDraft(() => next));
  const keep = async () => {
    if (draft === null) return;
    setBusy(true);
    setKept(await o.save(draft));
    setBusy(false);
  };
  return (
    <section className={`m-setting${open ? " m-setting-open" : ""}`}>
      <div className="m-setting-head">
        <div>
          <h3>{o.title}</h3>
          <p className="m-dim">{o.help}</p>
        </div>
        <button type="button" className="m-plain m-setting-toggle" aria-expanded={open} disabled={o.value === null}
          onClick={() => change(open ? null : o.value)}>
          {t(open ? "settingClose" : "settingOpen")}
        </button>
      </div>
      {open && (
        <form className="m-setting-body" onSubmit={(event) => (event.preventDefault(), void keep())}>
          {o.children(draft, change)}
          <div aria-live="polite">
            <button type="submit" className="m-green" disabled={busy || o.ready?.(draft) === false}>{kept ? <><I.Check size={16} /> {t("settingSaved")}</> : t("settingSave")}</button>
          </div>
        </form>
      )}
    </section>
  );
}

/** A line that opens nothing: what it says, and where it is set. */
export function SettingLink(o: { title: string; help: ReactNode; link: string; onClick: () => void }) {
  return (
    <section className="m-setting">
      <div className="m-setting-head">
        <div>
          <h3>{o.title}</h3>
          <p className="m-dim">{o.help}</p>
          <button type="button" className="m-link-button" onClick={o.onClick}>{o.link}</button>
        </div>
      </div>
    </section>
  );
}

/** A choice of one among some, as the lines' round buttons. */
export function Choices<V extends string | boolean>(o: { name: string; value: V; set: (value: V) => void; choices: [V, string, string?][] }) {
  return (
    <div className="m-setting-choices" role="radiogroup">
      {o.choices.map(([value, label, more]) => (
        <label key={String(value)}>
          <input type="radio" name={o.name} checked={o.value === value} onChange={() => o.set(value)} />
          <span><span>{label}</span>{more && <span className="m-dim">{more}</span>}</span>
        </label>
      ))}
    </div>
  );
}

/** One box to tick. */
export function Tick(o: { label: string; value: boolean; set: (value: boolean) => void; note?: string }) {
  return (
    <>
      <label className="m-setting-tick">
        <input type="checkbox" checked={o.value} onChange={(event) => o.set(event.target.checked)} />
        <span>{o.label}</span>
      </label>
      {o.note && <p className="m-dim m-setting-note">{o.note}</p>}
    </>
  );
}
