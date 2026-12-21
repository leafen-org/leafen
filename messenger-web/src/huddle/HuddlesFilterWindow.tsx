// The Huddles view's filters folded into one window where the view is too
// narrow for them on a line, as Slack's 필터: which huddles (all or missed),
// the channels and the people picked by name, the days in a menu, what the
// huddle has — 필터 지우기 empties them, 적용 keeps them.
import { useState, type ReactNode } from "react";

import { Over } from "../Confirm";
import * as I from "../icons";
import { PeoplePicker } from "../PeoplePicker";
import { DaysWindow, type DaysKind } from "../search/DaysWindow";
import { Under } from "../Under";
import type { Words } from "../words";
import { noHuddleFilters, pickedDays, WhenChoices, whenWord, type Choice, type HuddleFilters } from "./HuddlesFilters";

export function HuddlesFilterWindow(props: {
  t: Words;
  language: string;
  filters: HuddleFilters;
  places: Choice[];
  people: Choice[];
  onClose: () => void;
  onApply: (filters: HuddleFilters) => void;
}) {
  const { t } = props;
  const [draft, setDraft] = useState(props.filters);
  const [open, setOpen] = useState("");
  const [picking, setPicking] = useState<DaysKind | null>(null);
  const set = (change: Partial<HuddleFilters>) => setDraft((now) => ({ ...now, ...change }));
  const asPicked = (choices: Choice[]) => choices.map((one) => ({ id: one.id, name: one.label, icon: one.mark }));
  // A field that opens a menu under it, as Slack's selects.
  const select = (name: string, label: string, shown: ReactNode, empty: boolean, body: ReactNode) => (
    <>
      <span className="m-field-label">{label}</span>
      <span className="m-menu-holder m-huddles-select">
        <button type="button" className={`m-pick-field${empty ? " m-huddles-select-empty" : ""}`} aria-label={label} aria-expanded={open === name} onClick={() => setOpen(open === name ? "" : name)}>
          <span>{shown}</span>
          <I.Caret size={16} />
        </button>
        {open === name && <Under label={label} onClose={() => setOpen("")}>{body}</Under>}
      </span>
    </>
  );
  return (
    <Over onClose={props.onClose}>
      <form
        className="m-modal m-huddles-filter-window"
        role="dialog"
        aria-label={t("huddlesFilters")}
        onClick={(event) => event.stopPropagation()}
        onKeyDown={(event) => event.key === "Escape" && !open && props.onClose()}
        onSubmit={(event) => (event.preventDefault(), props.onApply(draft))}
      >
        <div className="m-dialog-head">
          <h2>{t("huddlesFilters")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        {select("missed", t("huddles"), t(draft.missed ? "huddlesMissed" : "huddlesEvery"), false,
          ([false, true] as const).map((missed) => (
            <button key={String(missed)} type="button" role="menuitemradio" aria-checked={draft.missed === missed} onClick={() => (setOpen(""), set({ missed }))}>
              <span>{t(missed ? "huddlesMissed" : "huddlesEvery")}</span>
              {draft.missed === missed && <I.Check size={16} />}
            </button>
          )))}
        <span className="m-field-label">{t("huddlesChannel")}</span>
        <PeoplePicker t={t} label={t("huddlesChannel")} placeholder={t("huddlesChannelExample")} choices={asPicked(props.places)} picked={draft.channels} onPick={(channels) => set({ channels })} />
        {select("when", t("huddlesDate"), whenWord(t, draft.when), false,
          <WhenChoices t={t} when={draft.when} onWhen={(when) => (setOpen(""), set({ when, days: undefined }))} onPicking={(kind) => (setOpen(""), setPicking(kind))} />)}
        <span className="m-field-label">{t("huddlesWithFilter")}</span>
        <PeoplePicker t={t} label={t("huddlesWithFilter")} placeholder={t("huddlesPersonExample")} choices={asPicked(props.people)} picked={draft.with} onPick={(chosen) => set({ with: chosen })} />
        {select("has", t("huddlesHasLong"), draft.thread ? t("huddlesHasThread") : t("huddlesHasExample"), !draft.thread,
          <label className="m-check-line">
            <input type="checkbox" checked={draft.thread} onChange={() => set({ thread: !draft.thread })} />
            <I.Thread size={16} />
            <span>{t("huddlesHasThread")}</span>
          </label>)}
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" onClick={() => setDraft(noHuddleFilters)}>{t("huddlesClearFilters")}</button>
          <button type="submit" className="m-green">{t("huddlesApply")}</button>
        </div>
      </form>
      {/* Over the window, not in its form. */}
      {picking && (
        <span onClick={(event) => event.stopPropagation()}>
          <DaysWindow t={t} language={props.language} kind={picking} title={picking === "on" ? t("huddlesDate") : undefined} onClose={() => setPicking(null)}
            onSave={(_, first, last) => (setPicking(null), set({ when: "picked", days: pickedDays(picking, first, last) }))} />
        </span>
      )}
    </Over>
  );
}
