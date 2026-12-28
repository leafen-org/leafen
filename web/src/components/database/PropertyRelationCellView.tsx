import { pageIconSource } from "@/lib/pageNames";
import {
  type KeyboardEvent as ReactKeyboardEvent, type MouseEvent as ReactMouseEvent, type ReactNode, type RefObject,
  Fragment, memo, useContext, useEffect, useRef, useState,
} from "react";
import { useDragReorder } from "@/lib/useDragReorder";
import { useTranslation } from "react-i18next";
import type { DbProperty, Page } from "@/lib/types";
import { Plus } from "../icons";
import { DragHandleIcon, MinusIcon, RenameInPlaceIcon } from "@/icons/leafen";
import type { RelationPickerScope } from "./RelationPickerFilter";
import { PageIconGlyph } from "../page/PageIcon";
import { openEditorFromCellBackground } from "./PropertyCellMenu";
import { readOnlyStop, useCellReadOnly } from "./cellReadOnly";
import styles from "./databaseSheet";
import type { NativeAutocompleteOptions } from "@/lib/nativeAutocomplete";
import { PropertyRelationPicker, type RelationChoice } from "./PropertyRelationPicker";
import { RelationSectionContext, RelationSectionFoot, type RelationNewPage } from "./relationSection";
import { RelationSectionLineAdd, relationSectionLineClass } from "./relationSectionLine";
import { useRelationChipsDrawn } from "./relationChipsDrawn";
import { UnseenRelationChip } from "./ReadonlyRelationChip";
import { TitleWithCustomEmoji } from "@/components/page/TitleWithCustomEmoji";
import { fieldEnter, fieldEscape, imeComposing } from "@/lib/fieldKeyBoundary";
import { ownWords } from "@/lib/textDirection";

// A row page's lines show this many pages, then "외 N개 항목".
const ROW_PAGE_LINES = 5;

export { pageIconSource };

export interface PropertyRelationCellViewProps {
  /** "···": which properties the rows show. */
  properties: ReactNode;
  values(page: Page): ReactNode;
  scope: RelationPickerScope;
  onScope(scope: RelationPickerScope): void;
  row: Page;
  prop: DbProperty;
  targetDb?: Page;
  /** A row's name here: a task database's unnamed row reads "새 작업". */
  titleOf(page: Page): string;
  /** On a row's page: each page a line of its own, pressed as one to open it. */
  rowDetail?: boolean;
  selectedIds: string[];
  selectedPages: Page[];
  selectedSet: Set<string>;
  pendingSelectedCount: number;
  missingSelectedCount: number;
  /** Where the mark of the rows the reader may not see stands among the pages shown, null without one (unseenRelationPlace). */
  unseenPlace: number | null;
  filtered: readonly Page[];
  /** The pages shown chosen, then the rest, in the list's order. */
  chosen: Page[];
  others: readonly Page[];
  ordinaryTargetRowsPending: boolean;
  /** The related database is closed to the reader (relatedPagesAloneGraph.ts closedDatabasesOf). */
  ordinaryTargetRowsFailed: boolean;
  canCreate: boolean;
  open: boolean;
  query: string;
  triggerRef: RefObject<HTMLButtonElement | null>;
  listRef: RefObject<HTMLDivElement | null>;
  popoverRef: RefObject<HTMLDivElement | null>;
  inputRef: RefObject<HTMLInputElement | null>;
  /** What its picker lists and does, run while it is open (PropertyRelationPicker). */
  picker: NativeAutocompleteOptions<RelationChoice>;
  openMenu: () => void;
  closeMenu: (restoreFocus?: boolean) => void;
  openPage: (pageId: string, event: ReactMouseEvent<HTMLElement> | ReactKeyboardEvent<HTMLElement>) => void;
  /** A chosen page's row pressed in the picker: opens the page, the picker closed. */
  openChosen?: (pageId: string) => void;
  /** The page a key opened in a peek over the picker, which stands unseen under it till it goes (`onPeekGone`). */
  underPeek?: string | null;
  onPeekGone?: () => void;
  /** A page section's "새 페이지 추가하기": makes a page of the related database, related here, its title typed after. */
  startPage?: () => RelationNewPage;
  /** Takes a page off the relation. */
  removePage?: (pageId: string) => void;
  /** A page section's "페이지 이름 바꾸기": the page's new name. */
  renamePage?: (pageId: string, title: string) => void;
  /** Moves a related page before or after another, by its ⠿. */
  reorderPage?: (pageId: string, targetId: string, side: "before" | "after") => void;
}

type ChipWays = {
  open(pageId: string, event: ReactMouseEvent<HTMLElement> | ReactKeyboardEvent<HTMLElement>): void;
  remove?(pageId: string): void;
  /** Opens the picker over the chip's line, from its "+". */
  linkFrom(chip: HTMLElement | null): void;
};

/**
 * A chosen page's chip outside a page section: drawn again for its page and
 * name alone, its presses going by the cell as last drawn (`ways`). A row's
 * peek with a relation of 100 pages drew its 1,400 parts again each time its
 * cell was.
 */
const RelationChip = memo(function RelationChip({ page, title, line, opens, removable, ways }: {
  page: Page; title: string; line: boolean;
  /** Its cell only shows its value: the whole chip opens its page, where a press on the name opens the picker (cellReadOnly.ts). */
  opens: boolean;
  removable: boolean; ways: RefObject<ChipWays>;
}) {
  const { t } = useTranslation("propertyCell");
  return (
    <span className={styles.relationChip} data-row-relation-chip
      {...(line ? { role: "button", tabIndex: 0, "aria-label": t("open", { name: title }),
        onClick: (event: ReactMouseEvent<HTMLElement>) => ways.current.open(page.id, event),
        onKeyDown: (event: ReactKeyboardEvent<HTMLElement>) => {
          if (event.target === event.currentTarget && (fieldEnter(event) || event.key === " ")) ways.current.open(page.id, event);
        } } : opens ? { "data-related-page-link": "", onClick: (event: ReactMouseEvent<HTMLElement>) => ways.current.open(page.id, event) } : {})}>
      <span className={styles.relationPageIcon} aria-hidden="true"><PageIconGlyph page={pageIconSource(page)} size={18} /></span>
      <span className={styles.relationChipLink} data-relation-page-name
        onClick={line || opens ? undefined : (event) => ways.current.open(page.id, event)}>
        <span className={styles.relationChipName} {...ownWords()}><TitleWithCustomEmoji text={title} named={page} workspaceId={page.workspaceId} /></span>
      </span>
      {/* A row page's line takes its page off or links another from a box at its end under the
          pointer. */}
      {line ? <span data-relation-section-row-actions>
        {removable ? <button type="button" aria-label={t("unlinkPage")} title={t("unlinkPage")} data-relation-unlink
          onClick={(event) => { event.stopPropagation(); ways.current.remove?.(page.id); }}><MinusIcon size="small" aria-hidden="true" /></button> : null}
        <button type="button" aria-label={t("linkAnotherPage")} title={t("linkAnotherPage")} data-relation-link-another
          onClick={(event) => {
            event.stopPropagation();
            ways.current.linkFrom(event.currentTarget.closest<HTMLElement>("[data-row-relation-chip]"));
          }}><Plus size="small" aria-hidden="true" /></button>
      </span> : null}
    </span>
  );
});

export function PropertyRelationCellView(props: PropertyRelationCellViewProps) {
  const { t } = useTranslation(["propertyCell", "propertyTypes"]);
  const readOnly = useCellReadOnly();
  const section = useContext(RelationSectionContext);
  // A row page's line of its own: not a page section's, which its own lines draw.
  const line = Boolean(props.rowDetail && !section);
  const [renaming, setRenaming] = useState<string | null>(null);
  // A long relation draws its first pages as it shows and the rest after,
  // behind any press (relationChipsDrawn.ts): a row's peek holding 100 drew
  // them all in the frame that opened it, some 1,500 parts — its lines run
  // past the peek's height, a cell's past its width.
  const drawnChips = useRelationChipsDrawn(props.selectedPages.length);
  // A row page's line of its own shows its first pages, the rest behind "외 N개 항목".
  const linesShown = line ? Math.min(drawnChips, ROW_PAGE_LINES) : drawnChips;
  const linesHidden = line ? Math.max(0, props.selectedPages.length - ROW_PAGE_LINES) : 0;
  const unseenAt = props.unseenPlace === null ? null : Math.min(props.unseenPlace, section ? props.unseenPlace : linesShown);
  // What a page's chip does, as this cell is now drawn (RelationChip).
  const chipWays = useRef<ChipWays>(null!);
  chipWays.current = {
    open: props.openPage,
    remove: props.removePage,
    linkFrom(chip) {
      lineRef.current = chip;
      setFromLine(true);
      props.openMenu();
    },
  };
  // A line's "+" opens the picker over that line, searching the linked pages; the value or
  // a cell opens it over the value.
  const lineRef = useRef<HTMLElement | null>(null);
  const [fromLine, setFromLine] = useState(false);
  useEffect(() => {
    if (props.open) return;
    lineRef.current = null;
    setFromLine(false);
  }, [props.open]);
  // The chosen pages move by the ⠿ at their start, in the picker's chosen
  // rows and a page section's lines; the order is the relation's own. A
  // phone's sheet draws no ⠿: a chosen row held down moves itself, a tap
  // still opening its page.
  const reorder = useDragReorder(`relation-pages:${props.row.id}:${props.prop.id}`,
    (pageId, targetId, side) => props.reorderPage?.(pageId, targetId, side), { live: true });
  const ordered = props.selectedPages.map(({ id }) => id);
  const handle = (pageId: string) => {
    const at = ordered.indexOf(pageId);
    return <span className={styles.relationDragHandle} data-relation-drag-handle aria-label={t("propertyCell:movePage")} role="button" tabIndex={-1}
      {...reorder.handle(pageId, Boolean(props.reorderPage), { above: ordered[at - 1], below: ordered[at + 1] })}
      onPointerDown={(event) => event.stopPropagation()} onClick={(event) => { event.preventDefault(); event.stopPropagation(); }}>
      <DragHandleIcon size="small" aria-hidden="true" /></span>;
  };
  const movable = Boolean(props.reorderPage);
  // What the section's "새 페이지 추가하기" does, which its lines' "+" does too.
  const startLine = useRef<(() => void) | null>(null);
  return (
    <div className={styles.relationCell}>
      <div
        className={styles.relationChips}
        role="group"
        aria-label={props.prop.name}
        data-empty={props.selectedIds.length === 0 ? "true" : undefined} data-relation-section={section ? "true" : undefined}
        onClick={(event) => openEditorFromCellBackground(event, props.openMenu)}
      >
        {(props.selectedPages.length > 0 || unseenAt !== null) && <span className={styles.valueMark}>{props.selectedPages.map((page, index) => <Fragment key={page.id}>{
          index === unseenAt ? <UnseenRelationChip /> : null}{!section ? index >= linesShown ? null : (
          <RelationChip page={page} title={props.titleOf(page)} line={line} opens={readOnly} removable={Boolean(props.removePage)} ways={chipWays} />
        ) : (
          <span className={section ? `${styles.relationChip} ${relationSectionLineClass}` : styles.relationChip} data-row-relation-chip
            {...(section && movable ? reorder.row(page.id, (source) => ordered.includes(source)) : {})}
            {...(line ? { role: "button", tabIndex: 0, "aria-label": t("propertyCell:open", { name: props.titleOf(page) }),
              onClick: (event: ReactMouseEvent<HTMLElement>) => props.openPage(page.id, event),
              onKeyDown: (event: ReactKeyboardEvent<HTMLElement>) => {
                if (event.target === event.currentTarget && (fieldEnter(event) || event.key === " ")) props.openPage(page.id, event);
              } } : {})}>
            {section && props.startPage && !readOnly && renaming !== page.id ? <RelationSectionLineAdd startFrom={startLine} /> : null}
            {section && movable && renaming !== page.id ? handle(page.id) : null}
            <span className={styles.relationPageIcon} aria-hidden="true"><PageIconGlyph page={pageIconSource(page)} size={18} /></span>
            {renaming === page.id ? (
              <input data-relation-section-rename autoFocus defaultValue={props.titleOf(page)} placeholder={t("propertyCell:newPageTitle")}
                aria-label={t("propertyCell:renamePage")} onClick={(event) => event.stopPropagation()}
                onFocus={(event) => { const end = event.currentTarget.value.length; event.currentTarget.setSelectionRange(end, end); }}
                onKeyDown={(event) => {
                  if (fieldEnter(event)) { event.preventDefault(); event.currentTarget.blur(); }
                  if (fieldEscape(event)) { event.preventDefault(); event.stopPropagation(); event.currentTarget.value = props.titleOf(page); event.currentTarget.blur(); }
                }}
                onBlur={(event) => {
                  const title = event.currentTarget.value.trim();
                  setRenaming(null);
                  if (title !== props.titleOf(page).trim()) props.renamePage?.(page.id, title);
                }} />
            ) : <span className={styles.relationChipLink} data-relation-page-name
              onClick={line ? undefined : (event) => props.openPage(page.id, event)}>
              <span className={styles.relationChipName} {...ownWords()}><TitleWithCustomEmoji text={props.titleOf(page)} named={page} workspaceId={page.workspaceId} /></span>
            </span>}
            {/* A page section's line shows the properties its "⋯" picks after the name. */}
            {section ? <span data-relation-section-values>{props.values(page)}</span> : null}
            {/* A page section's line takes its page off, or renames it where it stands, from a box at its
                end; the box goes while the name is typed. */}
            {/* A row page's line takes its page off or links another from a box at its end under the
                pointer. */}
            {line ? <span data-relation-section-row-actions>
              {props.removePage ? <button type="button" aria-label={t("propertyCell:unlinkPage")} title={t("propertyCell:unlinkPage")} data-relation-unlink
                onClick={(event) => { event.stopPropagation(); props.removePage?.(page.id); }}><MinusIcon size="small" aria-hidden="true" /></button> : null}
              <button type="button" aria-label={t("propertyCell:linkAnotherPage")} title={t("propertyCell:linkAnotherPage")} data-relation-link-another
                onClick={(event) => {
                  event.stopPropagation();
                  lineRef.current = event.currentTarget.closest<HTMLElement>("[data-row-relation-chip]");
                  setFromLine(true);
                  props.openMenu();
                }}><Plus size="small" aria-hidden="true" /></button>
            </span> : null}
            {section && renaming !== page.id && (props.removePage || props.renamePage) ? <span data-relation-section-row-actions>
              {props.removePage ? <button type="button" aria-label={t("propertyCell:unlinkPage")} title={t("propertyCell:unlinkPage")} data-relation-unlink
                onClick={(event) => { event.stopPropagation(); props.removePage?.(page.id); }}><MinusIcon size="small" aria-hidden="true" /></button> : null}
              {props.renamePage ? <button type="button" aria-label={t("propertyCell:renamePage")} title={t("propertyCell:renamePage")} data-relation-rename-in-place
                onClick={(event) => { event.stopPropagation(); setRenaming(page.id); }}><RenameInPlaceIcon size="small" aria-hidden="true" /></button> : null}
            </span> : null}
          </span>
        )}</Fragment>)}{unseenAt === props.selectedPages.length ? <UnseenRelationChip /> : null}</span>}
        {/* "외 N개 항목" under them, pressed for the picker over the value searching the linked pages. */}
        {linesHidden > 0 ? (
          <span className={styles.relationMoreLine} role="button" tabIndex={0} data-relation-more-line
            onClick={(event) => { event.stopPropagation(); chipWays.current.linkFrom(event.currentTarget.parentElement?.querySelector<HTMLElement>("[data-row-relation-chip]") ?? null); }}
            onKeyDown={(event) => {
              if (event.target !== event.currentTarget || (!fieldEnter(event) && event.key !== " ") || imeComposing(event)) return;
              event.preventDefault();
              chipWays.current.linkFrom(event.currentTarget.parentElement?.querySelector<HTMLElement>("[data-row-relation-chip]") ?? null);
            }}>{t("propertyCell:moreLinkedPages", { count: linesHidden })}</span>
        ) : null}
        {props.pendingSelectedCount > 0 && <span className={styles.relationChipSkeleton} data-row-relation-loading aria-label={t("propertyCell:relationLoading")} />}
        {unseenAt === null && props.missingSelectedCount > 0 && <span className={styles.relationMissingChip} data-row-relation-missing aria-label={t("propertyCell:relationUnavailable")}>{t("propertyCell:unavailable")}</span>}
        {/* A touch screen has no pointer to bring a line's "+": a row page's value ends in a "+
            페이지 추가" line of its own instead. */}
        {line && !readOnly && props.selectedPages.length > 0 ? (
          <button type="button" className={styles.relationAddLine} data-relation-add-line
            onClick={(event) => { event.stopPropagation(); props.openMenu(); }}>
            <Plus size="wide" aria-hidden="true" />{t("propertyCell:addPage")}
          </button>
        ) : null}
        {props.selectedIds.length === 0 && !section && <span className={styles.cellEmpty}>&nbsp;</span>}
        {section ? (
          <RelationSectionFoot triggerRef={props.triggerRef} open={props.open} onLink={props.openMenu} onCreate={props.startPage} name={props.prop.name} startFrom={startLine}
            properties={props.properties} />
        ) : (
          <button
            ref={props.triggerRef}
            type="button"
            className={styles.propertyCellEditTrigger}
            aria-label={t("propertyCell:editRelation", { name: props.prop.name })}
            aria-haspopup="dialog"
            aria-expanded={props.open}
            {...readOnlyStop(readOnly)}
            onClick={props.openMenu}
          >
            <Plus size="tiny" aria-hidden="true" />
          </button>
        )}
      </div>
      {/* Its picker is there while it is open alone. Every closed cell kept one, its list, search and keys, some
          2 ms each on a slow device: a new relation's column, a cell a row, then took half the table's drawing. */}
      {props.open ? <PropertyRelationPicker {...props} movable={movable} handle={handle} reorder={reorder} ordered={ordered}
        fromLine={fromLine ? lineRef : undefined} /> : null}
    </div>
  );
}
