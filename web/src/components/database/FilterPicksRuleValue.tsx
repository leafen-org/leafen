import { useContext, useEffect, useMemo, useRef, useState, type KeyboardEvent, type MouseEvent } from "react";
import { createPortal } from "react-dom";
import { ChevronDown } from "@/icons/leafen";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { pageHref } from "@/lib/navigation";
import { openPagePeek } from "@/lib/pagePeek";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { FilterPicks } from "./DatabaseFilterPicks";
import type { FilterPageMaker } from "./filterPageMaker";
import { chosenFilterPicks, filterPickPageId, useChosenPicks, type FilterPick } from "./filterPickLists";
import { MenuSelectCaret } from "./MenuSelect";
import { databaseViewLabels } from "./databaseViewLabels";
import selectStyles from "./MenuSelect.module.css";
import styles from "./DatabaseQuickFilterBar.module.css";
import ownStyles from "./FilterPicksRuleValue.module.css";

/**
 * A person or relation rule's values in an advanced filter: a button holding
 * each chosen person or page by its picture and name, a line of them
 * showing, or "페이지 선택" / "원하는 만큼 선택" with none; under it, 260 wide
 * from its start, the pill's own field and list (FilterPicks) — the chosen
 * as chips with "×", "ⓧ" emptying them and the words and closing it, a word
 * no page has offering to make one (`maker`) — its search taking the keys as
 * it opens. A chosen page is a link to it, its name underlined: a press on it
 * opens the page beside the one open, the rule's window staying, or, with the
 * list open, closes the list; ⌘, Ctrl or ⇧ leaves it to the browser. The rest
 * of the button opens and closes the list.
 */
export function FilterPicksRuleValue({ label, leads, picks, others, empty, value, pages, maker, onChange }: {
  label: string;
  leads: readonly FilterPick[];
  picks: readonly FilterPick[];
  others?: readonly FilterPick[];
  /** There is none to offer (useFilterPages). */
  empty?: boolean;
  /** Pages, found where words start; people anywhere in a name. */
  pages?: boolean;
  maker?: FilterPageMaker | null;
  value: unknown;
  onChange(value: unknown[] | undefined): void;
}) {
  const labels = databaseViewLabels();
  // Its ⌄ its rule's, as the rule's other choices (MenuSelectCaret).
  const placeCaret = useContext(MenuSelectCaret);
  const [open, setOpen] = useState(false);
  const buttonRef = useRef<HTMLSpanElement>(null), panelRef = useRef<HTMLDivElement>(null);
  const place = usePopoverPlacement(panelRef, open
    ? (size, viewport) => placeAround(popoverRectOf(buttonRef.current)!, size, viewport, { gap: 0, align: "start", alignFallback: true })
    : null, [open], undefined, { kind: "menu", restoreFocus: false, onEscape: () => { setOpen(false); buttonRef.current?.focus({ preventScroll: true }); },
    onOutsidePress: () => setOpen(false), inside: () => [buttonRef.current] });
  const all = useMemo(() => [...leads, ...picks], [leads, picks]);
  const named = useChosenPicks(all, chosenFilterPicks(value), others);
  useEffect(() => { if (open) panelRef.current?.querySelector<HTMLInputElement>("input")?.focus({ preventScroll: true }); }, [open]);
  // A button of its own, not a <button>: a chosen page in it is a link.
  const key = (event: KeyboardEvent<HTMLSpanElement>) => {
    if (event.target !== event.currentTarget || !(fieldEnter(event) || event.key === " ")) return;
    event.preventDefault();
    setOpen(!open);
  };
  // With the list open, a press on a chosen page is the button's: it closes the list, the page left closed.
  const openPage = (pageId: string, event: MouseEvent<HTMLAnchorElement>) => {
    if (event.metaKey || event.ctrlKey || event.shiftKey) {
      event.stopPropagation();
      return;
    }
    event.preventDefault();
    if (open) return;
    event.stopPropagation();
    openPagePeek(pageId);
  };
  return (
    <span className={selectStyles.menuSelect} data-notion-select="">
      <span ref={buttonRef} role="button" tabIndex={0} className={`${selectStyles.menuSelectButton} ${styles.ruleOptionsButton} ${ownStyles.button}`}
        data-notion-select-button="" aria-label={labels.filterValueFor(label)} aria-haspopup="listbox" aria-expanded={open}
        data-filter-rule-picks="" onClick={() => setOpen(!open)} onKeyDown={key}>
        {named.length ? (
          <span className={ownStyles.chosen}>
            {named.map((pick) => {
              const icon = pick.icon?.("row"), pageId = pages ? filterPickPageId(pick) : null;
              const parts = <>
                {icon ? <span className={ownStyles.icon} aria-hidden="true">{icon}</span> : null}
                <span className={ownStyles.name}>{pick.label}</span>
              </>;
              return pageId ? (
                <a key={pick.id} className={ownStyles.pick} href={pageHref(pageId)} data-filter-rule-page=""
                  onClick={(event) => openPage(pageId, event)} onAuxClick={(event) => event.stopPropagation()}>{parts}</a>
              ) : <span key={pick.id} className={ownStyles.pick}>{parts}</span>;
            })}
          </span>
        ) : <span className={selectStyles.menuSelectLabel} data-placeholder="true">{pages ? labels.sheetPickPage : labels.sheetPickPeople}</span>}
        {placeCaret ?? <ChevronDown size="tiny" aria-hidden="true" />}
      </span>
      {open && createPortal(
        <div ref={panelRef} className={`${styles.popover} ${styles.rulePopover}`} data-filter-rule-options-list=""
          style={{ position: "fixed", ...popoverPlacementStyle(place) }}>
          <FilterPicks label={labels.filterValueFor(label)} leads={leads} picks={picks} others={others} empty={empty} value={value} pages={pages} maker={maker}
            placeholder={pages ? labels.sheetSearchPages : labels.sheetSearchPeople} onChange={onChange} onCleared={() => setOpen(false)} />
        </div>, document.body,
      )}
    </span>
  );
}
