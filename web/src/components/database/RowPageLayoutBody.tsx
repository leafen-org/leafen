import { createContext, Fragment, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { DoubleChevronRight } from "@/icons/leafen";
import { matchesKeyboardShortcut, shortcutCompactLabel } from "@/lib/keyboardShortcuts";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { OPEN_PAGE_LAYOUT_EVENT, type DatabasePageLayout, type PageLayoutModule } from "@/lib/databasePageLayout";
import { PhoneSheet } from "../shell/PhoneSheet";
import { propertyGroupItems, relationShownAs } from "./pageLayoutModel";
import { FilesCardStyleContext } from "./filesCardStyle";
import { fileCardStyle, NumberCardStyleContext, numberCardStyle } from "./pageLayoutCardStyle";
import { RelationSectionContext } from "./relationSection";
import { useDetailsFloat } from "./rowPageDetailsFloat";
import styles from "./RowPageLayout.module.css";
import panelStyles from "./RowPageDetailsPanel.module.css";
import cardStyles from "./RowPageLayoutCards.module.css";

/** Whether a property is drawn as a relations group's minimized line, "↗ 작업 추가". */
export const RelationLineContext = createContext(false);

/** Whether the layout pins a property the page shows under its title (RowPagePinnedProperties). */
export function pinnedShown(pinned: readonly string[], properties: readonly { id: string }[]) {
  return pinned.some((id) => properties.some((property) => property.id === id));
}

/** Whether a page's details panel is open: closed as the page opens, then
 * as the person opens or closes it — from "세부 정보 보기" under the title or
 * the panel's "»". In a side peek the window has no room to widen by its
 * column, it `floats`: a box under the bar's "페이지 정보" (useDetailsFloat). */
export type RowPageDetails = { panel: boolean; open: boolean; floats: boolean; setOpen(open: boolean): void };

/**
 * A page's details panel, there while it holds something: given the
 * database's properties, a panel whose property group lists none (every
 * property pinned under the title or in a module of its own) is none, and
 * "세부 정보 보기" isn't offered.
 */
export function useRowPageDetails(layout: DatabasePageLayout | null, propertyIds?: readonly string[], sidePeekWidth?: number): RowPageDetails {
  const [open, setOpen] = useState<boolean>();
  const floats = useDetailsFloat(sidePeekWidth);
  return { panel: layoutHasDetailsPanel(layout, propertyIds), open: open ?? false, floats, setOpen };
}

/** Whether a layout's details panel holds something to show (useRowPageDetails), which the layout builder's title shows too. */
export function layoutHasDetailsPanel(layout: DatabasePageLayout | null, propertyIds?: readonly string[]) {
  const listed = !layout || !propertyIds || propertyGroupItems(layout, propertyIds).some((item) => item.kind === "property");
  return Boolean(layout?.panel.some((module) => module.kind !== "properties" || listed));
}

/**
 * A database page's modules in its layout's order: the page's down the page,
 * the details panel's beside it on the right, folded by its "»", and after the
 * page's where the page is narrow. On a phone the panel is a whole screen,
 * "페이지 정보" with "완료", for a member and a published page's visitor alike.
 */
export function RowPageLayoutBody({ layout, details, properties = [], frameMode, valueOf, renderModule }: {
  layout: DatabasePageLayout;
  details: RowPageDetails;
  /** The page's properties: one pinned under the title names the page's property group (RowPagePinnedProperties). */
  properties?: readonly { id: string; type: string }[];
  /** Where the page is drawn: on the page or in a side peek the panel is a column of its frame; a published
   *  page at its own address ("window") a column of the window; on a phone a whole screen; else it opens in place. */
  frameMode?: string;
  /** The page's value of a property: a relation shown as a section draws as one only while it holds pages. */
  valueOf?(propertyId: string): unknown;
  renderModule(module: PageLayoutModule, place: "page" | "panel"): ReactNode;
}) {
  const { t } = useTranslation(["rowProperties", "pageLayout", "common", "topBar"]);
  const panelOpen = details.panel && details.open;
  // Not on a phone, whose page stays unnamed under its pinned properties.
  const pinned = frameMode !== "phone" && pinnedShown(layout.heading.pinned, properties);
  const anchorRef = useRef<HTMLDivElement>(null);
  const [frame, setFrame] = useState<HTMLElement | null>(null);
  const windowed = frameMode === "window";
  // A published page's window is its site, whose theme the panel takes, or the page alone.
  useLayoutEffect(() => setFrame(windowed ? anchorRef.current?.closest<HTMLElement>("[data-site-slug]") ?? document.body
    : anchorRef.current?.closest<HTMLElement>("[data-row-peek-panel]") ?? null), [windowed]);
  // A peek's panel, beside the page or over its middle, is a 280 column under its bar (RowPageDetailsPanel.module.css).
  const peek = frameMode === "side" || frameMode === "center";
  const framed = Boolean(frame) && (peek || frameMode === "full" || windowed);
  // A side peek with no room to widen keeps its width, its panel a window over the page under the bar's "페이지 정보":
  // a press beside it or Escape closes it, as the bar's button and "세부 정보 보기" under the title do.
  const floating = frameMode === "side" && details.floats, floatRef = useRef<HTMLDivElement>(null), closeDetails = () => details.setOpen(false);
  const floatLayer = useOverlayLayer(framed && panelOpen && floating, { kind: "popover", ref: floatRef, onEscape: closeDetails, onOutsidePress: closeDetails,
    inside: () => [...(frame?.querySelectorAll("[data-row-peek-details], [data-row-details-toggle]") ?? [])] });
  // The frame makes room for its panel: the page's column narrows, a side peek widens.
  useEffect(() => {
    if (!frame || !framed || !panelOpen || floating) return undefined;
    const key = windowed ? "publicDetailsPanel" : "detailsPanel";
    frame.dataset[key] = "open";
    return () => { delete frame.dataset[key]; };
  }, [frame, framed, panelOpen, windowed, floating]);
  // "레이아웃 사용자 지정" chosen in a phone's "페이지 정보" closes it as the builder opens over the page, and the builder's
  // "취소" goes back to the page.
  const phoneSheetOpen = frameMode === "phone" && panelOpen, setDetailsOpen = details.setOpen;
  useEffect(() => {
    if (!phoneSheetOpen) return undefined;
    const close = (event: Event) => queueMicrotask(() => { if (event.defaultPrevented) setDetailsOpen(false); });
    window.addEventListener(OPEN_PAGE_LAYOUT_EVENT, close);
    return () => window.removeEventListener(OPEN_PAGE_LAYOUT_EVENT, close);
  }, [phoneSheetOpen, setDetailsOpen]);
  // Its "»" is "패널 닫기", whose ⌘⇧\ closes it too.
  const framedOpen = framed && panelOpen;
  useEffect(() => {
    if (!framedOpen) return undefined;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || !matchesKeyboardShortcut("closeSidePanel", event)) return;
      event.preventDefault();
      setDetailsOpen(false);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [framedOpen, setDetailsOpen]);
  // The property group starts with a named section (its head is then the panel's first line).
  const sectionFirst = propertyGroupItems(layout, properties.map((property) => property.id))[0]?.kind === "section";
  // Nothing between the title and the page's first module: no tabs, no pinned properties, no "세부 정보 보기".
  const underTitle = layout.structure !== "tabbed" && !details.panel && !pinnedShown(layout.heading.pinned, properties);
  // "세부 정보 보기" alone between them (RowPageLayoutCards.module.css lays a discussion there).
  const underDetails = layout.structure !== "tabbed" && details.panel && !pinnedShown(layout.heading.pinned, properties);
  const modules = (list: readonly PageLayoutModule[], place: "page" | "panel") => { let drawnAbove = false; return list.map((module) => {
    // A relations group: "관계형" over its minimized relations, each drawn as a property of its own, a page
    // section under its own name.
    const shown = module.kind === "relations"
      ? module.relations.map((relation) => ({ ...relation, display: relationShownAs(relation.display, valueOf?.(relation.propertyId) ?? [null]) })) : [];
    // A relation that is a card of its own is a page section, empty too — its name, its pages, then "↗ 기존 항목
    // 연결 · + 새 페이지 추가하기" — as a relations group's.
    const relationCard = module.kind === "property" && properties.some((property) => property.id === module.propertyId && property.type === "relation");
    // A files property's card lays its files out as tiles in its style, landscape where unset (PropertyFilesGallery).
    const filesStyle = module.kind === "property" && properties.some((property) => property.id === module.propertyId && property.type === "files")
      ? fileCardStyle(module.style) : null;
    // A number's card draws it large, or at a value's own size (NumberValueDisplay.module.css).
    const numberStyle = module.kind === "property" && properties.some((property) => property.id === module.propertyId && property.type === "number")
      ? numberCardStyle(module.style) : undefined;
    const own = module.kind === "relations" ? null : renderModule(module, place);
    const rendered = module.kind === "relations" ? <>
      {shown.some(({ display }) => display === "minimized") ? <div className={styles.groupLabel} data-relations-heading>{t("pageLayout:relationsHeading")}</div> : null}
      {shown.map((relation) => <RelationLineContext.Provider key={relation.propertyId} value={relation.display === "minimized"}>
        <RelationSectionContext.Provider value={relation.display === "section"}>
          <div data-relation-line={relation.display}>
            {renderModule({ id: `${module.id}:${relation.propertyId}`, kind: "property", propertyId: relation.propertyId }, place)}
          </div>
        </RelationSectionContext.Provider>
      </RelationLineContext.Provider>)}
    </> : relationCard && own !== null ? (
      <RelationSectionContext.Provider value><div data-relation-line="section">{own}</div></RelationSectionContext.Provider>
    ) : filesStyle && own !== null ? <FilesCardStyleContext.Provider value={{ style: filesStyle }}>{own}</FilesCardStyleContext.Provider>
      : numberStyle && own !== null ? <NumberCardStyleContext.Provider value={numberStyle}>{own}</NumberCardStyleContext.Provider> : own;
    const below = drawnAbove;
    if (rendered !== null) drawnAbove = true;
    return rendered === null ? <Fragment key={module.id} /> : (
      <div key={module.id} className={`${styles.module} ${module.kind === "properties" ? cardStyles.group : module.kind === "property" && !relationCard ? cardStyles.card : ""}`}
        data-row-layout-module={relationCard ? "relations" : module.kind}
        data-row-layout-relation-card={relationCard ? "true" : undefined} data-number-card={numberStyle}
        data-under-title={place === "page" && !below && underTitle ? "true" : undefined}
        data-under-details={place === "page" && !below && underDetails ? "true" : undefined}
        data-page-text-card={place === "page" && module.kind === "property" && properties.some((property) => property.id === module.propertyId && property.type === "rich_text") ? "true" : undefined}>
        {/* A tabbed layout names its property group, as do the panel, a page with properties pinned under its title,
            and a page with a card over the group. A panel whose group starts with a section, on a computer and in a
            phone's "페이지 정보", has that section's head on top instead. */}
        {module.kind === "properties" && (place === "panel" ? !sectionFirst : layout.structure === "tabbed" || pinned || below) ? (
          <div className={place === "panel" ? `${styles.groupLabel} ${panelStyles.panelLabel}` : styles.groupLabel}
            data-row-layout-properties-heading={layout.structure !== "tabbed" && place === "page" ? (pinned ? "pinned" : "card") : ""}>{t("properties")}</div>
        ) : null}
        {rendered}
      </div>
    );
  }); };
  if (frameMode === "phone") {
    return (
      <div ref={anchorRef} className={styles.frame}>
        {panelOpen ? (
          <PhoneSheet size="screen" title={t("rowProperties:pageInfo")} onClose={() => details.setOpen(false)}
            action={{ label: t("common:actions.done"), onPress: () => details.setOpen(false) }} data={{ "data-row-details-sheet": "true" }}>
            <div className={panelStyles.detailsSheetBody} data-row-layout-panel>{modules(layout.panel, "panel")}</div>
          </PhoneSheet>
        ) : null}
        <div>{modules(layout.page, "page")}</div>
      </div>
    );
  }
  const framePanel = panelOpen && framed && frame ? createPortal(
    <div ref={floatRef} className={panelStyles.framePanel} data-place={peek ? "peek" : frameMode}
      data-float={floating ? "true" : undefined} data-row-layout-panel
      onKeyDown={floating ? floatLayer.onKeyDown : undefined}>
      {/* A peek's "»" is in its bar, before "공유" (DatabaseRowPageActions, RowPagePanelClose). */}
      {peek ? null : <RowPagePanelClose className={panelStyles.framePanelClose} onClose={() => details.setOpen(false)} />}
      <aside className={panelStyles.framePanelBody} aria-label={t("layoutPanel")}>{modules(layout.panel, "panel")}</aside>
    </div>, frame) : null;
  return (
    <div ref={anchorRef} className={styles.frame}>
      {framePanel}
      <div className={styles.columns} data-panel={panelOpen && !framed ? "true" : "false"}>
        <div>{modules(layout.page, "page")}</div>
        {panelOpen && !framed ? (
          <aside className={styles.panel} aria-label={t("layoutPanel")} data-row-layout-panel>
            <div className={styles.panelToggle}>
              <button type="button" aria-label={t("layoutPanelHide")} onClick={() => details.setOpen(false)} data-row-layout-panel-toggle>
                <DoubleChevronRight size="small" aria-hidden="true" />
              </button>
            </div>
            {modules(layout.panel, "panel")}
          </aside>
        ) : null}
      </div>
    </div>
  );
}

/** The details panel's "»", "패널 닫기" with its ⌘⇧\ in its tip (RowPageDetailsPanel.module.css). */
export function RowPagePanelClose({ className, onClose }: { className?: string; onClose(): void }) {
  const { t } = useTranslation("topBar");
  return (
    <button type="button" className={className ?? panelStyles.peekClose} aria-label={t("closePanel")} title={t("closePanel")}
      data-tip-keys={shortcutCompactLabel("closeSidePanel")} onClick={onClose} data-row-layout-panel-toggle>
      <DoubleChevronRight size="regular" aria-hidden="true" />
    </button>
  );
}
