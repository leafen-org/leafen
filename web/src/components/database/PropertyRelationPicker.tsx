import { type ReactNode, type RefObject, useEffect, useRef, useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import { GuidePhoneHeadButton } from "@/components/GuideHelp";
import { SearchClearButton } from "@/components/PageActionSearch";
import { TouchSheetLayout, useSidebarLayout } from "@/components/shell/AppShell";
import { MinusIcon } from "@/icons/leafen";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import { pageAddressId } from "@/lib/inlineDatabaseAddress";
import { NativePickerOption, useNativeAutocomplete } from "@/lib/nativeAutocomplete";
import { pageIconSource, usePageNames } from "@/lib/pageNames";
import { useSearchParams } from "@/lib/router";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import type { Page } from "@/lib/types";
import type { useDragReorder } from "@/lib/useDragReorder";
import { type PickerWindowLine, pickerWindowBox, pickerWindowLine, usePickerWindow } from "@/lib/usePickerWindow";
import { Plus, X } from "../icons";
import { PageIconGlyph } from "../page/PageIcon";
import { PhoneSheet } from "../shell/PhoneSheet";
import { pickerFilledFromCell } from "./cellFilledPicker";
import { subscribeRowOpeners } from "./databaseRowOpeners";
import styles from "./databaseSheet";
import { CellMenuPortal } from "./PropertyCellMenu";
import type { PropertyRelationCellViewProps } from "./PropertyRelationCellView";
import sheet from "./PropertyRelationSheet.module.css";
import { PickerOpened } from "./PropertySelectPicker";
import { RelationCreateWords } from "./RelationCreateWords";
import { RelationPickerFilter } from "./RelationPickerFilter";
import { sentencePlaces } from "../../../../shared-web/src/sentencePlaces";
import { ownWords } from "@/lib/textDirection";

// The picker's last row, which makes a page under the name searched for.
export const CREATE_CHOICE = "__create";
export type CreateChoice = { id: typeof CREATE_CHOICE; label: string };
export type RelationChoice = Page | CreateChoice;

// The keys the search's list answers while the window holds the focus.
const PICKER_KEYS = new Set(["ArrowDown", "ArrowUp", "PageDown", "PageUp", "Enter"]);

/**
 * A relation cell's open picker: its search, the pages chosen, the rest and
 * a new one, in the cell's window or a touch screen's sheet. It is there only
 * while the cell is open.
 */
export function PropertyRelationPicker({ movable, handle, reorder, ordered, fromLine, ...props }: PropertyRelationCellViewProps & {
  /** Whether the chosen pages move by their ⠿ (`handle`), in the relation's own order (`ordered`). */
  movable: boolean;
  handle: (pageId: string) => ReactNode;
  reorder: ReturnType<typeof useDragReorder>;
  ordered: readonly string[];
  /** The page's line it opened from by its "+", which it stands over in the value's place. */
  fromLine?: RefObject<HTMLElement | null>;
}) {
  const pageNames = usePageNames();
  const { t } = useTranslation(["propertyCell", "propertyTypes"]);
  const { touch, phone } = useSidebarLayout(true);
  const panelRef = useRef<HTMLDivElement>(null);
  const picker = useNativeAutocomplete(props.picker);
  // While a search is typed the chosen pages stand as any other line, 32
  // high and 1 apart, without their ⠿, "추가 선택" as far below the last of
  // them as ever.
  const searching = props.query.trim().length > 0, pickMoves = movable && !searching;
  // A relation limited to one page heads its page "선택함" and the rest "선택 변경",
  // a page picked there taking its place.
  const single = props.prop.config?.limit === 1;
  // The chosen pages, "추가 선택" once the chosen ones are listed, then the rest: a line each.
  const pages = props.chosen.length + props.others.length, more = props.chosen.length > 0 && props.others.length > 0 ? props.chosen.length : -1;
  const pageOf = (line: number) => more >= 0 && line > more ? line - 1 : line;
  const pageAt = (index: number) => index < props.chosen.length ? props.chosen[index] : props.others[index - props.chosen.length];
  const focused = picker.active;
  const reorderable = (page: Page) => props.selectedSet.has(page.id) && pickMoves;
  // A page's line is 32 high, each 1 apart (`.relationList`); a chosen page's 31, its page reaching
  // over that 1, so the chosen ones touch, and "추가 선택" 35 with the space around it — 8 below the
  // last chosen page and 4 above the rest.
  const rows = usePickerWindow({ scrollRef: props.listRef, open: props.open, count: pages + (more < 0 ? 0 : 1), lines: props.others,
    keyAt: (line) => line === more ? "more" : pageAt(pageOf(line)).id,
    // A touch screen's sheet draws each page a 45px row, "추가 선택" a 43px line (PropertyRelationSheet.module.css).
    sizeAt: (line) => line === more ? touch ? 43 : searching ? 34 : 35 : touch ? 45 : !searching && pageOf(line) < props.chosen.length ? 31 : 32, gap: touch ? 0 : 1,
    focused: focused < 0 || focused >= pages ? -1 : more >= 0 && focused >= more ? focused + 1 : focused });
  const drawLine = (line: PickerWindowLine) => {
    if (line.index === more) {
      const placed = line.top === undefined ? undefined : pickerWindowLine(line, rows.measure);
      return <div key="more" role="presentation" {...placed} className={styles.relationGroupLine} data-relation-more-line="">
        <div className={styles.relationGroup}>{t(single ? "propertyCell:pagesChange" : "propertyCell:pagesMore")}</div></div>;
    }
    const index = pageOf(line.index), page = pageAt(index), chosenLine = index < props.chosen.length && !searching;
    const chosen = props.selectedSet.has(page.id);
    // A chosen page's row pressed opens the page and its "−" takes it off;
    // any other row's press, its "+" too, links it (PropertyRelationCell openChosen).
    const opens = chosen && props.openChosen;
    const option = (
      <NativePickerOption key={page.id} itemKey={page.id} state={picker.state} className={styles.relationOption}
        aria-selected={chosen} data-relation-index={index} data-selected={chosen ? "true" : undefined}
        aria-setsize={rows.windowed ? pages : undefined} aria-posinset={rows.windowed ? index + 1 : undefined}
        {...opens ? { onClick: () => props.openChosen?.(page.id) } : {}}>{({ labelProps }) => <>
        {chosen && pickMoves && !phone ? handle(page.id) : null}
        <span className={styles.relationPageIcon} aria-hidden="true"><PageIconGlyph page={pageIconSource(page)} size={touch ? 22 : 18} /></span>
        <span {...labelProps} className={styles.relationOptionTitle}>{props.titleOf(page)}</span>
        {props.values(page)}
        <span className={styles.relationRowAction} aria-hidden="true" title={t(chosen ? "propertyCell:unlinkPage" : "propertyCell:linkPage")}
          data-relation-row-unlink={chosen ? "" : undefined}
          onClick={chosen && props.removePage ? (event) => { event.stopPropagation(); props.removePage?.(page.id); } : undefined}>
          {chosen ? phone ? <X size="small" /> : <MinusIcon size="small" /> : <Plus size="small" />}
        </span>
      </>}</NativePickerOption>
    );
    if (line.top === undefined && !reorderable(page) && !chosenLine) return option;
    const placed = line.top === undefined ? undefined : pickerWindowLine(line, rows.measure);
    const dragged = reorderable(page) ? reorder.row(page.id, (source) => ordered.includes(source), phone || undefined) : undefined;
    // A line that both moves by its ⠿ and stands in the window takes both refs.
    const ref = dragged && placed?.ref ? (element: HTMLDivElement | null) => { dragged.ref(element); placed.ref!(element); } : dragged?.ref ?? placed?.ref;
    return <div key={page.id} role="presentation" className={chosenLine ? styles.relationChosenLine : undefined}
      {...placed} {...dragged} ref={ref}>{option}</div>;
  };
  // A search names a page to make in the related database, "⛁ T에 새 〈words〉 페이지 생성": the
  // only line under "결과 없음" when no page is found, else on a strip under the list, the
  // pages still listed.
  const unfound = props.canCreate && props.filtered.length === 0;
  const create = props.canCreate ? (
    <NativePickerOption itemKey={CREATE_CHOICE} state={picker.state} className={styles.relationCreate}
      aria-selected={false} data-relation-index={props.filtered.length}>{({ labelProps }) => <>
      <Plus size="regular" aria-hidden="true" />
      <RelationCreateWords title={props.query.trim()} database={props.targetDb} labelProps={labelProps} />
    </>}</NativePickerOption>
  ) : null;
  const panel = (
    <>
    {/* "입력 값 지우기" leaves the search for the window itself: what is typed next goes
        nowhere, the arrows and Enter still move and pick, Escape closes. */}
    <div ref={panelRef} className={styles.relationPanel} tabIndex={-1} data-relation-panel="" onKeyDown={(event) => {
      if (event.target !== event.currentTarget || !PICKER_KEYS.has(event.key) || imeComposing(event)) return;
      event.preventDefault();
      props.inputRef.current?.dispatchEvent(new KeyboardEvent("keydown", { key: event.key, bubbles: true, cancelable: true }));
    }}>
    <div className={styles.relationSearchBar} data-relation-search-bar="">
      <input {...picker.inputProps} ref={props.inputRef} className={styles.relationSearch} data-cell-picker-search=""
        autoFocus={fieldFocusOnOpen() && !pickerFilledFromCell(props.triggerRef.current)}
        placeholder={t(fromLine ? "propertyCell:searchLinkedPages" : "propertyCell:linkOrCreatePage")} />
      {/* The shared "입력 값 지우기" at the search's end while it holds words. */}
      <SearchClearButton value={props.query} className={styles.relationSearchClear}
        onClear={() => { picker.state.setInputValue(""); panelRef.current?.focus({ preventScroll: true }); }} />
      {/* A phone sheet holds the search alone. */}
      {touch ? null : <RelationPickerFilter scope={props.scope} onScope={props.onScope} />}
      {props.targetDb && !touch ? (
        <span className={styles.relationSearchScope} data-relation-search-scope>
          <span className={styles.relationScopeIcon}><PageIconGlyph page={{ icon: props.targetDb.icon ?? "", iconType: props.targetDb.iconType, kind: "database" }}
            size={18} database="cylinder" /></span>
          <span>{sentencePlaces({ database: <b {...ownWords()}>{pageNames.database(props.targetDb)}</b> }, (at) => t("propertyCell:relationSearchWithin", at))}</span>
        </span>
      ) : null}
    </div>
    <div {...picker.listBoxProps} className={styles.relationList} ref={props.listRef} aria-multiselectable="true" data-relation-list=""
      data-chosen={props.chosen.length > 0 ? "true" : undefined} data-searching={searching ? "true" : undefined}
      data-unfound={unfound ? "true" : undefined}>
      {props.chosen.length > 0 || props.others.length > 0 || unfound ? (
        <div className={styles.relationGroup} role="presentation" data-relation-group="">
          {unfound ? t("propertyCell:relationNoResults")
            : props.chosen.length > 0 ? single ? t("propertyCell:pagesChosenOne") : t("propertyCell:pagesChosen", { count: props.chosen.length })
              : t("propertyCell:pagesPick")}
          {props.properties}
        </div>
      ) : null}
      {rows.windowed ? (
        <div ref={rows.linesRef} role="presentation" style={pickerWindowBox(rows.height)}>
          {rows.lines.map(drawLine)}
        </div>
      ) : rows.lines.map(drawLine)}
      {props.filtered.length === 0 && !props.query.trim() && (
        <div className={styles.selectEmpty}>
          {props.ordinaryTargetRowsPending
            ? t("propertyCell:relationLoading")
            : props.ordinaryTargetRowsFailed
              ? t("propertyCell:relationDatabaseClosed")
              : props.targetDb ? t("propertyCell:noPagesYet") : t("propertyCell:relationDatabaseUnavailable")}
        </div>
      )}
      {props.filtered.length === 0 && props.query.trim() && !props.canCreate && <div className={styles.selectEmpty}>{t("propertyCell:noMatchingPages")}</div>}
      {unfound ? create : null}
    </div>
    {/* Found pages leave the new page to a strip of its own under the list. */}
    {props.canCreate && !unfound ? <div className={styles.relationCreateStrip}>{create}</div> : null}
    </div>
    </>
  );
  // A touch screen's is a phone sheet "관계형", named for the kind of property: half the screen,
  // the search a 45px group of its own (16px, not focused), then "페이지 선택" over the pages, each a 45px
  // row of its 22px icon and its 17px title. A phone's has the guide's "?" at its head's start and a chosen page's "✕".
  if (touch) {
    return (
      <TouchSheetLayout>
        <PhoneSheet size="half" title={t("propertyTypes:labels.relation")} label={t("propertyCell:editRelationProperty")} tone="settings"
          start={phone ? <GuidePhoneHeadButton place="relations" /> : undefined}
          onClose={() => props.closeMenu(true)} sheetRef={props.popoverRef} data={{ "data-relation-sheet": phone ? "phone" : "" }}>
          <div className={sheet.sheet}>{panel}</div>
        </PhoneSheet>
        <PickerOpened triggerRef={props.triggerRef} />
      </TouchSheetLayout>
    );
  }
  return (
    <CellMenuPortal
      popoverRef={props.popoverRef}
      triggerRef={props.triggerRef}
      onClose={() => props.closeMenu(true)}
      ariaLabel={t("propertyCell:editRelationProperty")}
      className={props.underPeek ? `${styles.relationMenu} ${sheet.underPeek}` : styles.relationMenu}
      backdropClassName={props.underPeek ? `${styles.menuBackdrop} ${sheet.underPeek}` : styles.menuBackdrop}
      width={560}
      scroll={false}
      cover
      coverRef={fromLine}
      // Its side is chosen for its full 336 (`.relationPanel`).
      sideBy={336}
      tabLeavesCell
    >
      {panel}
      {props.underPeek ? <PeekOverPicker pageId={props.underPeek} onGone={props.onPeekGone} /> : null}
    </CellMenuPortal>
  );
}

/**
 * Tells when the peek a picked page opened over the picker goes from the
 * address (`?p=`): moved by the router, or by the view on the page that draws
 * its own rows' peeks, which moves it quietly and tells only its row openers
 * (useDatabaseViewController) — a row closed there by Escape left the picker
 * hidden under a peek no longer drawn.
 */
function PeekOverPicker({ pageId, onGone }: { pageId: string; onGone?: () => void }) {
  useSearchParams();
  const peeked = useSyncExternalStore(subscribeRowOpeners, () => new URLSearchParams(window.location.search).get("p"), () => null);
  const shown = peeked === pageAddressId(pageId);
  useEffect(() => { if (!shown) onGone?.(); }, [shown, onGone]);
  return null;
}
