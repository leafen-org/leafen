// The parts the preferences' rows are made of, each kept as one of the
// reader's preferences (myPrefs.ts) and set as it is pressed: a tick, its
// words with a dimmed line under them where it has one; radios; and a choice
// from a list, as Slack's own select.
import type { ReactNode } from "react";

import { setMyPref, useMyPref } from "./myPrefs";
import { SelectField, type Choice } from "./SelectField";

/** A tick kept as a preference: "" while it stands as it comes. Its words are
 * the row's own weight, as most of Slack's are, or bold where Slack's are
 * (strong); a line under them is dimmed. */
export function PrefTick(o: { name: string; byDefault: boolean; words: ReactNode; hint?: ReactNode; disabled?: boolean; strong?: boolean }) {
  const value = useMyPref(o.name);
  const on = value === "" ? o.byDefault : value === "true";
  const words = o.strong ? <strong>{o.words}</strong> : o.words;
  return (
    <label className="m-preferences-choice">
      <input type="checkbox" checked={on} disabled={o.disabled} onChange={() => void setMyPref(o.name, !on === o.byDefault ? "" : String(!on))} />
      {o.hint ? <span>{words}<br /><span className="m-pref-about-line">{o.hint}</span></span> : <span>{words}</span>}
    </label>
  );
}

/** One of a list kept as a preference, its first standing for "". */
export function PrefPick(o: { name: string; label: string; options: Choice[]; disabled?: boolean; wide?: boolean }) {
  const value = useMyPref(o.name);
  return (
    <div className={`m-preferences-pick${o.wide ? " m-wide" : ""}`}>
      <SelectField label={o.label} value={value} options={o.options} disabled={o.disabled} onChange={(next) => void setMyPref(o.name, next)} />
    </div>
  );
}

/** Radios kept as a preference: each value with its words, and a line under them where it has one. */
export function PrefRadios(o: { name: string; choices: [string, ReactNode, ReactNode?][] }) {
  const value = useMyPref(o.name);
  return o.choices.map(([one, words, hint]) => (
    <label key={one} className="m-preferences-choice">
      <input type="radio" name={o.name} checked={value === one} onChange={() => void setMyPref(o.name, one)} />
      {hint ? <span><strong>{words}</strong><br />{hint}</span> : <span>{words}</span>}
    </label>
  ));
}
