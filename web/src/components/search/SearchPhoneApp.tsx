import { type RefObject, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { SearchClearButton } from "@/components/PageActionSearch";
import type { Session, Workspace } from "../../types";
import type { SearchFilters } from "./searchFilterModel";
import { SearchPhoneFilterButton, SearchPhoneFilterSheet } from "./SearchPhoneFilters";
import styles from "./SearchPhoneApp.module.css";

// A phone's search as the phone apps draw it: the whole screen on the page's
// ground, "검색" large at its top, the list under it, and the field at its
// foot — a round white box with the magnifier, the words and, once it holds
// any, their ⓧ, and apart from it a round ✕ that closes the search — which stands on the
// soft keyboard while that is up. Each row is a page's icon, its name, and
// under it in grey, in brackets, where it is; a line of its body that holds
// the words comes third. Rows are parted by thin lines. A wider screen keeps
// its window (SearchDialog.module.css, SearchDialogPhone.module.css).

/** The search's large "검색" at its top. */
export function SearchPhoneTitle() {
  const { t } = useTranslation("common");
  return <div className={styles.title} aria-hidden="true" data-search-phone-title>{t("actions.search")}</div>;
}

/**
 * The end of the field on a phone: the words' ⓧ once it holds any —
 * pressed, the words go and the field keeps the focus, the keyboard staying
 * up for the next ones — then the filters' mark, which opens their sheet
 * (SearchPhoneFilters.tsx).
 */
export function SearchPhoneFieldEnd({ phone, query, inputRef, onClear, session, workspace, filters, onFilters }: {
  phone: boolean; query: string; inputRef: RefObject<HTMLInputElement | null>; onClear(): void;
  session: Session; workspace: Workspace; filters: SearchFilters; onFilters(next: SearchFilters): void;
}) {
  const [filtersOpen, setFiltersOpen] = useState(false);
  if (!phone) return null;
  return <>
    <SearchClearButton value={query} inputRef={inputRef} className={styles.clear} onClear={onClear} />
    <SearchPhoneFilterButton onOpen={() => setFiltersOpen(true)} />
    {filtersOpen ? <SearchPhoneFilterSheet session={session} workspace={workspace} filters={filters} onChange={onFilters}
      onClose={() => setFiltersOpen(false)} /> : null}
  </>;
}

/**
 * Keeps the search the height of what shows of the window, so its field
 * stands on a soft keyboard as it comes and goes: iPhone Safari lays the
 * keyboard over the window and shortens only what shows of it.
 */
export function useSearchPhoneViewport(dialog: RefObject<HTMLElement | null>, active: boolean) {
  useEffect(() => {
    const viewport = window.visualViewport;
    if (!active || !viewport) return;
    let frame = 0;
    const place = () => {
      frame = 0;
      const element = dialog.current;
      if (!element) return;
      element.style.setProperty("--search-phone-top", `${viewport.offsetTop}px`);
      element.style.setProperty("--search-phone-height", `${viewport.height}px`);
    };
    const schedule = () => { if (!frame) frame = window.requestAnimationFrame(place); };
    place();
    viewport.addEventListener("resize", schedule);
    viewport.addEventListener("scroll", schedule);
    return () => {
      if (frame) window.cancelAnimationFrame(frame);
      viewport.removeEventListener("resize", schedule);
      viewport.removeEventListener("scroll", schedule);
    };
  }, [active, dialog]);
}
