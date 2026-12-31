import { FILTER_LIST_WITH_KEYS } from "./useFilterListWalk";

/**
 * Where a quick filter's editor puts the focus as it opens: on its value field, a checkbox's states or a status's list
 * with the first lit, or else its first control (a date's "시작일 ⌄"), ringed when keys opened it; a phone's sheet on itself: a
 * select filter added from the toolbar takes what is typed in its option search, a date's opens "시작일 / 종료일" by
 * Enter, and a number's added by keys takes the digit typed.
 *
 * A date's value field is its day or its range's start, never a relative date's count nor a day named from today (its
 * field takes no typing): those open on "시작일 ⌄".
 */
export function focusQuickFilterEditor(editor: HTMLElement | null, phone: boolean) {
  const field = editor?.querySelector<HTMLElement>(
    `input:not([type='hidden'], :disabled, [data-relative-date-count]), textarea, [data-quick-filter-states], ${FILTER_LIST_WITH_KEYS}`);
  (field ?? (phone ? null : editor?.querySelector<HTMLElement>("button:not(:disabled)")) ?? editor)?.focus();
}
