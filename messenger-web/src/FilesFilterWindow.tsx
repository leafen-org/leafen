// The Files tab's 필터링 기준, the window behind the button at the end of its
// bar: who sent a file (보낸 사람), where it is (대상) — each picked by name as
// chips — and when (날짜, to the last three years, or days put in by hand);
// 필터 지우기 empties them, 완료 keeps them — while nothing changed it is
// grayed.
import { useState } from "react";

import { Over } from "./Confirm";
import { GuideLink } from "./guide";
import { daysOf, pickedDays, WhenChoices, whenWord, type HuddleWhen } from "./huddle/HuddlesFilters";
import * as I from "./icons";
import { PeoplePicker, type Choice } from "./PeoplePicker";
import { DaysWindow, type DaysKind } from "./search/DaysWindow";
import { Under } from "./Under";
import type { Words } from "./words";

export type FileFilters = { from: string[]; in: string[]; when: HuddleWhen; days?: { after: number; until: number } };
export const noFileFilters: FileFilters = { from: [], in: [], when: "" };

/** How many of its fields a set of filters uses, as the button says it. */
export const fileFiltersUsed = (filters: FileFilters) => [filters.from.length > 0, filters.in.length > 0, filters.when !== ""].filter(Boolean).length;

/** What files.list is asked to keep to (ts_from and ts_to, both among them). */
export function fileFilterArgs(filters: FileFilters): Record<string, string> {
  const args: Record<string, string> = {};
  if (filters.from.length > 0) args.user = filters.from.join(",");
  if (filters.in.length > 0) args.channel = filters.in.join(",");
  const days = (filters.when === "picked" && filters.days) || daysOf(filters.when);
  if (days.after) args.ts_from = String(days.after);
  if (days.until) args.ts_to = String(days.until - 1);
  return args;
}

const same = (a: FileFilters, b: FileFilters) => JSON.stringify(a) === JSON.stringify(b);

export function FilesFilterWindow(props: {
  t: Words;
  language: string;
  filters: FileFilters;
  people: Choice[];
  places: Choice[];
  onClose: () => void;
  onApply: (filters: FileFilters) => void;
}) {
  const { t } = props;
  const [draft, setDraft] = useState(props.filters);
  const [dates, setDates] = useState(false);
  const [picking, setPicking] = useState<DaysKind | null>(null);
  const set = (change: Partial<FileFilters>) => setDraft((now) => ({ ...now, ...change }));
  return (
    <Over onClose={props.onClose}>
      <form
        className="m-modal m-files-filter-window"
        role="dialog"
        aria-label={t("filesFilterBy")}
        onClick={(event) => event.stopPropagation()}
        onKeyDown={(event) => event.key === "Escape" && !dates && props.onClose()}
        onSubmit={(event) => (event.preventDefault(), props.onApply(draft))}
      >
        <div className="m-dialog-head">
          <h2>{t("filesFilterBy")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <span className="m-field-label">{t("filesFilterFrom")}</span>
        <PeoplePicker t={t} label={t("filesFilterFrom")} placeholder={t("filesFilterFromExample")} choices={props.people} picked={draft.from} onPick={(from) => set({ from })} />
        <span className="m-field-label">{t("filesFilterIn")}</span>
        <PeoplePicker t={t} label={t("filesFilterIn")} placeholder={t("filesFilterInExample")} choices={props.places} picked={draft.in} onPick={(chosen) => set({ in: chosen })} />
        <span className="m-field-label">{t("huddlesDate")}</span>
        <span className="m-menu-holder m-huddles-select">
          <button type="button" className="m-pick-field" aria-label={t("huddlesDate")} aria-expanded={dates} onClick={() => setDates(!dates)}>
            <span>{whenWord(t, draft.when)}</span>
            <I.Caret size={16} />
          </button>
          {dates && (
            <Under label={t("huddlesDate")} onClose={() => setDates(false)}>
              <WhenChoices t={t} when={draft.when} longer onWhen={(when) => (setDates(false), set({ when, days: undefined }))}
                onPicking={(kind) => (setDates(false), setPicking(kind))} />
            </Under>
          )}
        </span>
        <div className="m-modal-buttons m-files-filter-foot">
          <GuideLink to="search" marked>{t("filesFilterLearn")}</GuideLink>
          <span className="m-viewer-gap" />
          <button type="button" className="m-outline" onClick={() => setDraft(noFileFilters)}>{t("huddlesClearFilters")}</button>
          <button type="submit" className={same(draft, props.filters) ? "m-outline" : "m-green"} disabled={same(draft, props.filters)}>{t("done")}</button>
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
