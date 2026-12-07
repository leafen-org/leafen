import { useEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { GraphProperty } from "@/contentGraph";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { CommentIcon, DotsHorizontal, VerifiedIcon } from "@/icons/leafen";
import { placeAround, popoverPlacementStyle, type PopoverRect, usePopoverPlacement } from "@/lib/popoverPlacement";
import type { Page, TextSpan } from "@/lib/types";
import sheet from "./databaseSheet";
import { galleryPresentationProperty } from "./galleryViewModel";
import type { PropertyValueReadContext } from "./PropValue";
import { PropertyIcon } from "./PropertyIcon";
import type { PropertyCellEnvironment } from "./propertyCellTypes";
import { PinnedStrip } from "./RowPagePinnedProperties";
import { IconTipButton } from "../IconTipButton";
import { usePinnedPropertyMenu, type PinnedPropertyMenu } from "./RowPagePinnedPropertyMenu";
import nameStyles from "./RowPagePinnedName.module.css";
import { RowPagePropertyValue } from "./RowPagePropertyList";
import { rowPropertyShowsNothing } from "./rowPropertyShowsNothing";
import { useValueEditorBox, ValueBoxLine, ValueBoxTools } from "./ValueEditorBox";
import { WIKI_BAR_ROOMY, wikiBarProperties, wikiBarWidth } from "./wikiBar";
import headerStyles from "../page/PageHeader.module.css";
import styles from "./RowPageWikiProperties.module.css";
import { ownWords } from "@/lib/textDirection";

/** What keeps a wiki bar's properties where they were while they are written (useRowPageWikiBar). */
type WikiBarHold = { onMoreOpen(open: boolean): void; onWriting(propertyId: string | null): void; onBoxWriting(propertyId: string | null): void };

/**
 * A wiki row page's bar and the properties "⋯" lists, by its row's values as
 * they stand (wikiBarProperties). Notion's moves a property the moment its
 * value comes or goes, its editor staying where it was opened (seen
 * 2026-11-30 in two tabs). A text-like value is written in a box of its own
 * over its line (ValueEditorBox), so a "⋯" one leaves the list with its first
 * letter, its box staying, and a bar one emptied stays in the bar till its box
 * closes, as Notion's (measured 2026-11-30 in two tabs). A value whose editor
 * is its line — a picker's — keeps what "⋯" listed as it opened listed while
 * it is open, and stays in the bar while its line has the focus: the picker
 * goes with its line.
 */
export function useRowPageWikiBar(wiki: { hiddenPropertyIds: readonly string[] } | undefined, properties: readonly GraphProperty[], row: Page,
  context: PropertyValueReadContext) {
  const [listed, setListed] = useState<ReadonlySet<string> | null>(null);
  const [writing, setWriting] = useState<string | null>(null);
  if (!wiki) return null;
  const sides = wikiBarProperties(properties, wiki.hiddenPropertyIds, (property) => property.id !== writing
    && rowPropertyShowsNothing(row, galleryPresentationProperty(property, properties.indexOf(property)), context));
  const bar = sides.bar.map(({ id }) => id);
  const more = new Set([...sides.more.map(({ id }) => id), ...listed ?? []]);
  const hold: WikiBarHold = { onMoreOpen: (open) => setListed(open ? new Set(more) : null), onWriting: setWriting,
    onBoxWriting: (id) => {
      if (id && !bar.includes(id)) setListed((now) => now && new Set([...now].filter((one) => one !== id)));
      setWriting(id && bar.includes(id) ? id : null);
    } };
  return { bar, placed: new Set([...bar.filter((id) => !more.has(id)), ...wiki.hiddenPropertyIds]), hasMore: more.size > 0, moreCount: sides.more.length, hold };
}

/**
 * How far into its cell a "⋯" line's value stands: the cell's inset less the
 * 6 its words keep inside the value, as Notion's (measured 2026-11-30 in two
 * tabs: the cell 283 wide, the value 279 from 4 into it, its words 6
 * further). The box it is written in stands from 1 before the value, 280
 * wide, level with its top — not 1 over it as a bar's.
 */
function rowValueStart(cell: HTMLElement) {
  return Math.max(0, (Number.parseFloat(getComputedStyle(cell).getPropertyValue("--row-value-inset")) || 0) - 6);
}

/** A wiki page's bar as useRowPageWikiBar answers it. */
type RowPageWikiBar = NonNullable<ReturnType<typeof useRowPageWikiBar>>;

/**
 * A wiki page's properties under its title, as Notion's (measured
 * 2026-11-30 in two tabs at different times): those its pages show
 * (wikiBarProperties) side by side, each its icon and name over its value,
 * the name opening the property's menu, and "⋯" opening the page's other
 * properties. Three or fewer keep each type's width; more scroll sideways,
 * "⋯" at their end, each to 200 (wikiBarWidth).
 */
export function RowPageWikiProperties({ wikiBar, properties, values, valueRow, editableRow, propertyValueContext,
  onRichTextChange, propertyCellEnvironment, more, menu, verifyRequest = 0, lined = true }: {
  /** The properties in the bar, in its order, how many "⋯" holds, and what keeps them while written (useRowPageWikiBar). */
  wikiBar: RowPageWikiBar | null;
  properties: readonly GraphProperty[];
  values: Readonly<Record<string, { value?: unknown } | undefined>>;
  valueRow: Page;
  editableRow?: Page;
  propertyValueContext: PropertyValueReadContext;
  onRichTextChange?: (property: GraphProperty, value: string, spans?: TextSpan[]) => void;
  propertyCellEnvironment?: PropertyCellEnvironment;
  /** The page's other properties, which "⋯" opens; none, no "⋯". */
  more: ReactNode;
  /** What a name opens, where the page has it: the property's menu and its discussions. */
  menu?: PinnedPropertyMenu;
  /** Counts the header's "인증 추가", each opening the Verification's menu. */
  verifyRequest?: number;
  /** The line under it, which comments under it draw instead. */
  lined?: boolean;
}) {
  const { t } = useTranslation("rowProperties");
  const barRef = useRef<HTMLDivElement>(null);
  const names = usePinnedPropertyMenu(menu, properties, editableRow ?? valueRow, valueRow.id, true);
  const bar = wikiBar?.bar ?? [], hold = wikiBar?.hold;
  const valueBox = useValueEditorBox(hold?.onBoxWriting);
  useEffect(() => {
    if (verifyRequest) barRef.current?.querySelector<HTMLElement>("[data-structured-property='verification'] button[aria-haspopup='dialog']")?.click();
  }, [verifyRequest]);
  const shown = bar.flatMap((id) => {
    const index = properties.findIndex((property) => property.id === id);
    return index < 0 ? [] : [{ property: properties[index], presentationProperty: galleryPresentationProperty(properties[index], index) }];
  });
  const line = <>
    {shown.map(({ property, presentationProperty }) => {
      const width = wikiBarWidth(property.type, shown.length);
      const opens = names.opens?.(property);
      return (
        <div key={property.id} className={styles.property} data-row-wiki-property={property.id}
          data-width={width === "line" ? "line" : undefined} style={width === "line" ? undefined : { maxWidth: width }}
          onFocus={() => hold?.onWriting(property.id)}
          onBlur={(event) => { if (!event.currentTarget.contains(event.relatedTarget) && !valueBox.holds(event.relatedTarget)) hold?.onWriting(null); }}>
          {opens ? (
            <button type="button" className={`${styles.label} ${nameStyles.name}`} aria-haspopup="menu" aria-expanded={names.openId === property.id}
              aria-label={t("propertyOptions", { name: property.name })} data-row-pinned-name data-open={names.openId === property.id || undefined}
              onClick={(event) => names.onOpen(property, event.currentTarget)}>
              <PropertyIcon property={property} size="small" />
              <span {...ownWords()}>{property.name}</span>
            </button>
          ) : (
            <div className={styles.label}>
              <PropertyIcon property={property} size="small" />
              <span {...ownWords()}>{property.name}</span>
            </div>
          )}
          <div className={`${styles.value} ${sheet.rowPinnedValue}`} data-property-value-box
            onFocusCapture={(event) => valueBox.focused(event, property, event.currentTarget)}>
            <ValueBoxLine.Provider value>
              <RowPagePropertyValue property={property} presentationProperty={presentationProperty} value={values[property.id]}
                valueRow={valueRow} editableRow={editableRow} propertyValueContext={propertyValueContext}
                onRichTextChange={onRichTextChange} propertyCellEnvironment={propertyCellEnvironment} />
            </ValueBoxLine.Provider>
            {editableRow ? <ValueBoxTools row={editableRow} property={presentationProperty} /> : null}
          </div>
        </div>
      );
    })}
    {more ? <WikiMore label={t("wikiMore")} count={wikiBar?.moreCount ?? 0} onOpenChange={hold?.onMoreOpen}>
      <div className={styles.moreValues} onFocusCapture={(event) => {
        const line = event.target instanceof HTMLElement ? event.target.closest<HTMLElement>("[data-row-property-id]") : null;
        const property = line ? properties.find((one) => one.id === line.dataset.rowPropertyId) : undefined;
        const cell = line?.querySelector<HTMLElement>("[data-row-property-value]");
        if (cell && property) valueBox.focused(event, property, cell, { start: rowValueStart(cell) - 1, top: 0 });
      }}>{more}</div>
    </WikiMore> : null}
  </>;
  return (
    <div ref={barRef} className={styles.bar} data-row-wiki-properties data-lined={lined ? undefined : "false"}>
      {shown.length > WIKI_BAR_ROOMY ? <PinnedStrip labels preview={false} wiki={styles.strip}>{line}</PinnedStrip> : line}
      {names.layer}
      {valueBox.box((id) => {
        const index = properties.findIndex((property) => property.id === id);
        return index < 0 ? null : (
          <RowPagePropertyValue property={properties[index]} presentationProperty={galleryPresentationProperty(properties[index], index)}
            value={values[id]} valueRow={valueRow} editableRow={editableRow} propertyValueContext={propertyValueContext}
            onRichTextChange={onRichTextChange} propertyCellEnvironment={propertyCellEnvironment} autoFocus />
        );
      })}
    </div>
  );
}

/**
 * A wiki page's controls over its title after "Add cover", as Notion's (seen
 * 2026-10-15): "인증 추가" while it is not verified, and "댓글 추가" while it
 * shows no comments. A phone's head leaves "인증 추가" out, as Notion's.
 */
export function RowPageWikiControls({ onVerify, onComment }: { onVerify?: () => void; onComment?: () => void }) {
  const { t } = useTranslation("pageHeader");
  const { phone } = useSidebarLayout(true);
  return <>
    {onVerify && !phone ? (
      <button type="button" className={headerStyles.ctrlBtn} data-page-header-control data-row-wiki-verify onClick={onVerify}>
        <VerifiedIcon size="tiny" weight="fill" aria-hidden="true" />
        <span>{t("addVerification")}</span>
      </button>
    ) : null}
    {onComment ? (
      <button type="button" className={headerStyles.ctrlBtn} aria-label={t("addPageComment")} data-page-header-control
        data-row-wiki-comment onClick={onComment}>
        <CommentIcon size="tiny" weight="fill" aria-hidden="true" />
        <span>{t("addComment")}</span>
      </button>
    ) : null}
  </>;
}

/**
 * A wiki bar's "⋯" and the page's other properties it opens, as Notion's
 * (measured 2026-11-18 at 1416, a page's and a version preview's bar alike):
 * the button stands in a box as tall as the columns beside it, centred over
 * all but the box's last 8px — 7px under the columns' top while they are a
 * name over a one-line value — and the list opens under that box, at the
 * columns' foot, with no gap, at the button's start. Under the pointer its
 * tip below says how many properties it holds (Notion's, measured
 * 2026-11-30 in two tabs: one, two and five, as many as its list showed).
 */
export function WikiMore({ label, count, onOpenChange, children }: {
  label: string;
  /** How many properties the list holds. */
  count: number;
  onOpenChange?(open: boolean): void;
  children: ReactNode;
}) {
  const { t } = useTranslation("rowProperties");
  const [anchor, setAnchor] = useState<PopoverRect | null>(null);
  const boxRef = useRef<HTMLDivElement>(null);
  const open = Boolean(anchor);
  // Told once as it opens and once as it closes.
  useEffect(() => onOpenChange?.(open), [open]);
  return (
    <div ref={boxRef} className={styles.moreBox}>
      <IconTipButton className={styles.more} label={label} tip={count > 0 ? t("moreProperties", { count, n: count }) : undefined} placement="bottom"
        aria-haspopup="dialog" aria-expanded={Boolean(anchor)} data-row-wiki-more onClick={() => {
          const rect = boxRef.current?.getBoundingClientRect();
          setAnchor((open) => open || !rect ? null : { top: rect.top, bottom: rect.bottom, left: rect.left, right: rect.right });
        }}>
        <DotsHorizontal size="regular" aria-hidden="true" />
      </IconTipButton>
      {anchor ? <WikiMoreProperties anchor={anchor} label={label} onClose={() => setAnchor(null)}>{children}</WikiMoreProperties> : null}
    </div>
  );
}

// The page's other properties under "⋯", as Notion's list them there: each
// name beside its value, then "속성 추가" (a version's, without it: PageHistoryWikiProperties).
function WikiMoreProperties({ anchor, label, onClose, children }: { anchor: PopoverRect; label: string; onClose(): void; children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null);
  const place = usePopoverPlacement(ref, (size, viewport) => placeAround(anchor, size, viewport, { gap: 0 }), [anchor],
    undefined, { kind: "menu", onEscape: onClose, onOutsidePress: onClose });
  if (typeof document === "undefined") return null;
  return createPortal(
    <div ref={ref} className={styles.popover} role="dialog" aria-label={label} data-row-wiki-more-properties
      style={place ? popoverPlacementStyle(place) : { visibility: "hidden" }}>
      {children}
    </div>,
    document.body,
  );
}
