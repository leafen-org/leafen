import { SwitchMark } from "@/components/Switch";
import { OptionInfoTip } from "@/components/IconTipButton";
import { Fragment, useRef, useState, type MouseEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { GraphProperty } from "@/contentGraph";
import { SidebarActionMenu } from "@/components/sidebar/SidebarActionMenu";
import { ArrowDown, ArrowLeft, ArrowRight, ArrowUp, ChevronRight, DragHandleIcon, EyeClosedIcon, EyeIcon, EyeSlashIcon, PinIcon, Plus, Search, X } from "@/icons/leafen";
import { PhoneSheet, PhoneSheetGroup, PhoneSheetRow } from "@/components/shell/PhoneSheet";
import { PAGE_LAYOUT_MAX_PINNED, type DatabasePageLayout } from "@/lib/databasePageLayout";
import type { DatabasePropertyEditing } from "./DatabasePropertyEditPanel";
import { PageLayoutSectionRow } from "./PageLayoutSectionRow";
import { PropertyIcon } from "./PropertyIcon";
import {
  addSection, canMoveModule, dropGroupItem, dropPinned, layoutPropertyOrder, moduleLocation, moveModule, moveModuleTo, moveSection, pageLayoutId, pinProperty, propertyGroupBlocks,
  propertyGroupItems, removeSection, renameSection, unpinProperty,
} from "./pageLayoutModel";
import { usePageLayoutDrag } from "./usePageLayoutDrag";
import { canHideWhenEmpty } from "./rowPropertiesModel";
import type { DbProperty } from "@/lib/types";
import { TAB_SELECTION, type PageLayoutSelection } from "./PageLayoutCanvas";
import { removeLayoutTab, removeLayoutTabs } from "./pageLayoutTabOrder";
import styles from "./DatabasePageLayoutBuilder.module.css";
import moduleStyles from "./DatabasePageLayoutModules.module.css";
import phoneStyles from "./PhonePageLayoutBuilder.module.css";
import popoverStyles from "./PageLayoutCardPopover.module.css";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import { SearchClearButton } from "@/components/PageActionSearch";
import { ownWords } from "@/lib/textDirection";
import { PageLayoutFindEnd, usePageLayoutFind, findStyles } from "./PageLayoutFind";
import { keysFocusHolder } from "@/lib/lastPress";
import { revealMovedCard } from "./pageLayoutReveal";

// A list row is ringed while the keys' focus is on its name (data-keys-within).
keysFocusHolder(moduleStyles.listMenuRow, { part: moduleStyles.listName });

type Visibility = "always" | "whenEmpty" | "hidden";

function visibilityOf(property: GraphProperty): Visibility {
  if (property.config.hideInPagePanel) return "hidden";
  return property.config.hideWhenEmpty ? "whenEmpty" : "always";
}

/**
 * The builder's settings: in its right column "페이지 설정" (구조 and 옵션), whatever
 * is chosen; beside a chosen card the title's pinned and unpinned properties
 * with "속성 라벨", or the property group's sections, order and visibility, and
 * "패널로 옮기기"; on a phone a tab's sheet too.
 */
export function PageLayoutSidebar({ layout, properties, selected, editing, onLayout, onNewProperty, onPropertyMenu, onSelect, phone = false, popover = false }: {
  layout: DatabasePageLayout;
  properties: readonly GraphProperty[];
  selected: PageLayoutSelection;
  editing?: DatabasePropertyEditing;
  onLayout(next: DatabasePageLayout): void;
  /** Asks for a new property's name and type, under the button; the title's is pinned. Where the database's properties can change. */
  onNewProperty?(button: HTMLElement, pin: boolean, section?: string | null): void;
  /** Opens a property's menu under its row of the group's list (usePageLayoutMadeProperty). */
  onPropertyMenu?(propertyId: string, row: HTMLElement): void;
  onSelect(selection: PageLayoutSelection): void;
  /**
   * In a phone's sheet, which names it: its rows in white groups under grey
   * names (at 375px), "섹션 추가" a row of its own and two options saying
   * more.
   */
  phone?: boolean;
  /** In the popover beside the chosen card, its search taking the keys. */
  popover?: boolean;
}) {
  const { t } = useTranslation(["pageLayout", "rowProperties"]);
  const [query, setQuery] = useState("");
  const searchRef = useRef<HTMLInputElement>(null);
  const sideRef = useRef<HTMLDivElement>(null);
  // The section whose name is asked, and what has the focus back after.
  const [renaming, setRenaming] = useState<{ id: string; returnTo: HTMLElement | null } | null>(null);
  const [visibilityFor, setVisibilityFor] = useState<{ id: string; button: HTMLButtonElement } | null>(null);
  const [inlineMenu, setInlineMenu] = useState(false);
  const inlineButton = useRef<HTMLButtonElement>(null);
  const visibilityButton = useRef<HTMLButtonElement | null>(null);
  // In the pages' order, as the canvas card and the page list them.
  const listed = layoutPropertyOrder(properties);
  const byId = (id: string) => listed.find((property) => property.id === id);
  // The search lights what it finds in place, beside the chosen card and in a phone's sheet alike
  // (usePageLayoutFind): the group's rows stepped through as listed, the title's from the end of the list.
  const groupChosen = selected && selected !== "heading" ? moduleLocation(layout, selected) : null;
  const findOrder = selected === "heading" ? [...listed].reverse()
    : groupChosen && layout[groupChosen.place][groupChosen.index].kind === "properties"
      ? propertyGroupBlocks(propertyGroupItems(layout, listed.map((property) => property.id)))
        .flatMap((block) => block.rows.flatMap(({ item }) => byId(item.propertyId) ?? []))
      : [];
  const find = usePageLayoutFind(query, findOrder, sideRef);
  // What an option does: on a phone a line under its name, elsewhere its name's ⓘ.
  const switchRow = (label: string, on: boolean, change: (on: boolean) => void, data: string, note?: string) => (
    <button type="button" role="switch" aria-checked={on} className={styles.optionRow} onClick={() => change(!on)} data-layout-option={data}
      aria-description={note && !phone ? note : undefined}>
      {note && phone ? <span className={phoneStyles.optionText}><span>{label}</span><small>{note}</small></span>
        : note ? <span className={styles.optionName}>{label}<OptionInfoTip label={note} className={styles.optionTip} /></span> : <span>{label}</span>}
      <SwitchMark on={on} />
    </button>
  );
  const group = (key: string, children: ReactNode) => phone
    ? <div key={key} className={phoneStyles.group}>{children}</div> : <Fragment key={key}>{children}</Fragment>;
  const sideClass = popover ? popoverStyles.side : phone ? `${styles.side} ${phoneStyles.side}` : styles.side;
  const labelClass = popover ? popoverStyles.label : phone ? `${styles.sideLabel} ${phoneStyles.label}` : styles.sideLabel;
  // Beside the card the lists alone scroll, the name and the search keeping their place over them.
  const lists = (children: ReactNode) => popover ? <div className={popoverStyles.lists} data-layout-side-lists>{children}</div> : children;
  const groupIds = listed.map((property) => property.id);
  const groupDrag = usePageLayoutDrag(propertyGroupItems(layout, groupIds).map((_, index) => index),
    (from, to, after) => onLayout(dropGroupItem(layout, groupIds, from, to, after)));
  const pinnedDrag = usePageLayoutDrag(layout.heading.pinned.map((_, index) => index),
    (from, to, after) => onLayout(dropPinned(layout, from, to, after)));
  // A row's "⠿" drags it among the rows of its list.
  const handle = (name: string, props: ReturnType<typeof groupDrag.handle>, size: "tiny" | "small" = "tiny") => (
    <span role="button" tabIndex={0} className={`${styles.dragHandle} ${moduleStyles.dragHandle}`} aria-label={t("dragRow", { name })} {...props}>
      <DragHandleIcon size={size} aria-hidden="true" />
    </span>
  );
  const propertyRow = (property: GraphProperty, action: ReactNode, drag?: { handle: ReturnType<typeof groupDrag.handle>; target: ReturnType<typeof groupDrag.target> },
    menu = false) => (
    <div key={property.id} className={menu && onPropertyMenu ? `${styles.listRow} ${moduleStyles.listMenuRow}` : styles.listRow}
      data-layout-list-property={property.id} {...drag?.target} onClick={menu && onPropertyMenu ? (event) => openPropertyMenu(event, property.id) : undefined}>
      {drag ? handle(property.name, drag.handle) : null}
      <PropertyIcon property={property} size="regular" />
      {menu && onPropertyMenu ? (
        <button type="button" className={moduleStyles.listName} aria-haspopup="menu" data-layout-list-property-name {...ownWords()}>
          {find.name(property.id, property.name)}</button>
      ) : <span {...ownWords()}>{find.name(property.id, property.name)}</span>}{action}
    </div>
  );
  // A row of the group's or the title's lists opens its property's menu, its eye, pin and "⠿" keeping their own
  // presses; the name takes the focus, which the menu's keys pass through, as a page's property name does.
  const openPropertyMenu = (event: MouseEvent<HTMLElement>, propertyId: string) => {
    const control = event.target instanceof Element ? event.target.closest("button, [role='button']") : null;
    if (control && !control.matches("[data-layout-list-property-name]")) return;
    event.currentTarget.querySelector<HTMLElement>("[data-layout-list-property-name]")?.focus({ preventScroll: true });
    onPropertyMenu?.(propertyId, event.currentTarget);
  };
  const searchClass = popover ? popoverStyles.searchInput : phone ? phoneStyles.search : styles.search;
  const searchField = (
    <input ref={searchRef} className={searchClass} value={query} placeholder={t("searchProperties")}
      aria-label={t("searchProperties")} autoFocus={popover && fieldFocusOnOpen()} onChange={(event) => setQuery(event.target.value)}
      onKeyDown={find.onKeyDown} />
  );
  // Its end: while it finds, the count and its steps (PageLayoutFindEnd), then the shared "입력 값 지우기".
  const search = phone ? <label className={`${phoneStyles.searchRow} ${phoneStyles.sideSearch} ${findStyles.phoneField}`}>
    <Search size="page" aria-hidden="true" />{searchField}<PageLayoutFindEnd find={find} phone />
    <SearchClearButton value={query} inputRef={searchRef} onClear={() => setQuery("")} /></label>
    : popover ? <label className={popoverStyles.search}><Search size="micro" aria-hidden="true" />{searchField}<PageLayoutFindEnd find={find} />
      <SearchClearButton value={query} inputRef={searchRef} onClear={() => setQuery("")} /></label> : searchField;

  if (selected === "heading") {
    const pinned = layout.heading.pinned.flatMap((id) => (byId(id) ? [byId(id)!] : []));
    const unpinned = listed.filter((property) => !layout.heading.pinned.includes(property.id));
    return (
      <div ref={sideRef} className={sideClass} data-layout-side="heading">
        {phone ? null : <div className={popover ? popoverStyles.head : styles.sideHead}><span>{t("modules.heading")}</span></div>}
        {group("search", search)}
        {lists(<>
        <div className={labelClass}>{t("pinnedProperties")}</div>
        {/* Fifteen at most: told as it comes near, and why pinning stops at it. */}
        {pinned.length >= PAGE_LAYOUT_MAX_PINNED - 3 ? (
          <p className={styles.sideNote} role="status" data-layout-pinned-limit={pinned.length >= PAGE_LAYOUT_MAX_PINNED ? "full" : "near"}>
            {pinned.length >= PAGE_LAYOUT_MAX_PINNED
              ? t("pinnedFull", { count: PAGE_LAYOUT_MAX_PINNED, max: PAGE_LAYOUT_MAX_PINNED })
              : t("pinnedNear", { count: pinned.length, max: PAGE_LAYOUT_MAX_PINNED })}
          </p>
        ) : null}
        {group("pinned", <>{pinned.map((property) => propertyRow(property, (
          <button type="button" aria-label={t("unpin", { name: property.name })} aria-pressed="true"
            onClick={() => onLayout(unpinProperty(layout, property.id))}><PinIcon size="small" weight="fill" aria-hidden="true" /></button>
        ), { handle: pinnedDrag.handle(layout.heading.pinned.indexOf(property.id)), target: pinnedDrag.target(layout.heading.pinned.indexOf(property.id)) }, true))}
        {onNewProperty && pinned.length < PAGE_LAYOUT_MAX_PINNED ? (
          <button type="button" className={styles.textButton} onClick={(event) => onNewProperty(event.currentTarget, true)} data-layout-new-property-button>
            <Plus size="small" aria-hidden="true" />{t("rowProperties:addProperty")}
          </button>
        ) : null}</>)}
        <div className={labelClass}>{t("unpinnedProperties")}</div>
        {group("unpinned", unpinned.map((property) => propertyRow(property, (
          <button type="button" aria-label={t("pin", { name: property.name })} aria-pressed="false" disabled={pinned.length >= PAGE_LAYOUT_MAX_PINNED}
            title={pinned.length >= PAGE_LAYOUT_MAX_PINNED ? t("pinnedFull", { count: PAGE_LAYOUT_MAX_PINNED, max: PAGE_LAYOUT_MAX_PINNED }) : undefined}
            onClick={() => onLayout(pinProperty(layout, property.id))}><PinIcon size="small" aria-hidden="true" /></button>
        ), undefined, true)))}
        <div className={labelClass}>{t("options")}</div>
        {group("options", switchRow(t("propertyLabels"), layout.heading.labels, (labels) => onLayout({ ...layout, heading: { ...layout.heading, labels } }), "labels"))}
        </>)}
      </div>
    );
  }

  // A phone's tab sheet: its data source and relation, and "탭 삭제".
  const tab = typeof selected === "string" && selected.startsWith(TAB_SELECTION)
    ? layout.tabs.find((candidate) => `${TAB_SELECTION}${candidate.id}` === selected) : undefined;
  if (tab) {
    const relation = tab.relationPropertyId ? byId(tab.relationPropertyId) : undefined;
    return (
      <div className={styles.side} data-layout-side="tab">
        <div className={styles.sideHead}><span>{tab.name || t("untitled")}</span></div>
        {relation ? <>
          <div className={labelClass}>{t("tabRelation")}</div>
          {propertyRow(relation, null)}
        </> : <>
          <div className={labelClass}>{t("tabSource")}</div>
          <div className={styles.listRow}><span>{tab.name || t("untitled")}</span></div>
        </>}
        <div className={styles.divider} />
        <button type="button" className={styles.textButton} data-layout-remove-tab onClick={() => {
          onLayout(removeLayoutTab(layout, tab.id));
          onSelect(null);
        }}><X size="small" aria-hidden="true" />{t("removeTab")}</button>
      </div>
    );
  }

  const groupModule = selected ? moduleLocation(layout, selected) : null;
  if (selected && groupModule && layout[groupModule.place][groupModule.index].kind === "properties") {
    const ids = listed.map((property) => property.id);
    const items = propertyGroupItems(layout, ids);
    const visibility = visibilityFor ? listed.find((property) => property.id === visibilityFor.id) : undefined;
    // A phone sheet's section moves, each where a section is that way.
    const moves = (id: string) => {
      const [up, down] = [moveSection(items, id, -1), moveSection(items, id, 1)];
      return { up: up ? () => onLayout({ ...layout, propertyGroup: up }) : undefined, down: down ? () => onLayout({ ...layout, propertyGroup: down }) : undefined };
    };
    // Beside the card its moves are the card menu's rows.
    const moveClass = popover ? popoverStyles.action : styles.textButton;
    const newSection = (event: MouseEvent<HTMLElement>) => {
      const id = pageLayoutId("section");
      onLayout(addSection(layout, ids, { id, name: t("newSection") }, phone));
      setRenaming({ id, returnTo: event.currentTarget });
    };
    return (
      <div ref={sideRef} className={sideClass} data-layout-side="properties">
        {phone ? null : (
          <div className={popover ? popoverStyles.head : styles.sideHead}>
            <span>{t("modules.properties")}</span>
            <button type="button" onClick={newSection} data-layout-add-section><Plus size="tiny" aria-hidden="true" />{t("addSection")}</button>
          </div>
        )}
        {group("search", search)}
        {lists(propertyGroupBlocks(items).map((block) => {
          const section = block.section;
          const head = section ? (
            <PageLayoutSectionRow key={section.id} name={section.name} label={section.name || t("newSection")} renaming={renaming?.id === section.id ? renaming : null}
              phone={phone} handle={handle(section.name || t("newSection"), groupDrag.handle(block.at), "small")} target={groupDrag.target(block.at)}
              data={{ "data-layout-list-section": section.id }} onRenameOpen={(returnTo) => setRenaming({ id: section.id, returnTo })}
              onRenameClose={() => setRenaming(null)} onRename={(name) => onLayout(renameSection(layout, section.id, name))}
              onRemove={() => onLayout(removeSection(layout, section.id))} onMove={phone ? moves(section.id) : undefined} />
          ) : null;
          const rows = <>{block.rows.map(({ item, index }) => {
            const property = byId(item.propertyId);
            if (!property) return null;
            const shown = visibilityOf(property);
            return propertyRow(property, <>
              {editing ? (
                <button type="button" aria-label={t("rowProperties:propertyVisibility")} aria-haspopup="menu"
                  onClick={(event) => { visibilityButton.current = event.currentTarget; setVisibilityFor({ id: property.id, button: event.currentTarget }); }}
                  data-layout-visibility={shown}>
                  {/* The sheet's own marks: an eye, an outlined slash, a shut eye. */}
                  {shown === "always" ? <EyeIcon size="small" aria-hidden="true" /> : shown === "whenEmpty"
                    ? <EyeSlashIcon size="small" weight="regular" aria-hidden="true" /> : <EyeClosedIcon size="small" aria-hidden="true" />}
                </button>
              ) : null}
            </>, { handle: groupDrag.handle(index), target: groupDrag.target(index) }, true);
          })}
          {onNewProperty ? (
            <button type="button" className={styles.textButton} onClick={(event) => onNewProperty(event.currentTarget, false, section?.id ?? null)}
              data-layout-new-property-button>
              <Plus size="small" aria-hidden="true" />{t("rowProperties:addProperty")}
            </button>
          ) : null}</>;
          // A phone's section names its white group from over it; elsewhere it heads its part of the list.
          return phone ? <Fragment key={section?.id ?? "rows"}>{head}{group(`rows-${section?.id ?? ""}`, rows)}</Fragment>
            : <div key={section?.id ?? "rows"} className={popover ? popoverStyles.groupBlock : undefined} data-layout-group-block>{head}{rows}</div>;
        }))}
        {phone ? group("section", (
          <button type="button" className={styles.textButton} onClick={newSection} data-layout-add-section>
            <Plus size="small" aria-hidden="true" />{t("addSection")}
          </button>
        )) : <div className={popover ? popoverStyles.divider : styles.divider} />}
        {/* Its moves among the cards, those it can make, over "패널로 옮기기"; each closes the sheet or menu, the card no longer
            chosen. */}
        {group("move", <>
          {([-1, 1] as const).map((step) => canMoveModule(layout, selected, step) ? (
            <button key={step} type="button" className={moveClass} data-layout-module-action={step < 0 ? "up" : "down"}
              onClick={() => { onLayout(moveModule(layout, selected, step)); onSelect(null); if (!phone) revealMovedCard(selected); }}>
              {step < 0 ? <ArrowUp size="small" aria-hidden="true" /> : <ArrowDown size="small" aria-hidden="true" />}{t(step < 0 ? "moveUp" : "moveDown")}
            </button>
          ) : null)}
          <button type="button" className={moveClass} data-layout-move-group
            onClick={() => { onLayout(moveModuleTo(layout, selected, groupModule.place === "page" ? "panel" : "page")); onSelect(null); }}>
            {/* Toward where it goes: → to the panel, ← back to the page, as a card's menu. */}
            {groupModule.place === "page" ? <ArrowRight size="small" aria-hidden="true" /> : <ArrowLeft size="small" aria-hidden="true" />}
            {t(groupModule.place === "page" ? "moveToPanel" : "moveToPage")}
          </button>
        </>)}
        {visibility && editing ? (() => {
          const choose = (value: Visibility) => {
            editing.onCommitProperties([{ ...visibility, config: { ...visibility.config, hideInPagePanel: value === "hidden", hideWhenEmpty: value === "whenEmpty" } }]);
            setVisibilityFor(null);
          };
          const label = (value: Visibility) => t(value === "always" ? "rowProperties:visibilityAlways"
            : value === "whenEmpty" ? "rowProperties:visibilityWhenEmpty" : "rowProperties:visibilityHidden");
          // "비어있을 때 숨기기" only where it can be empty, as a page's own menu (canHideWhenEmpty).
          const presented = (property: GraphProperty) => ({ ...property, databaseId: property.dataSourceId }) as unknown as DbProperty;
          const choices = (["always", "whenEmpty", "hidden"] as const)
            .filter((value) => value !== "whenEmpty" || canHideWhenEmpty(presented(visibility), properties.map(presented)));
          // On a phone a half sheet over the group's, its head empty and no tick (at 375px).
          return phone ? (
            <PhoneSheet title="" label={t("rowProperties:propertyVisibility")} size="half" onClose={() => setVisibilityFor(null)}
              data={{ "data-layout-visibility-sheet": "" }}>
              <PhoneSheetGroup>
                {choices.map((value) => (
                  <PhoneSheetRow key={value} label={label(value)} more={false} onPress={() => choose(value)} data={{ "data-visibility": value }}
                    icon={value === "always" ? <EyeIcon size="wide" aria-hidden="true" /> : value === "whenEmpty"
                      ? <EyeSlashIcon size="wide" weight="regular" aria-hidden="true" /> : <EyeClosedIcon size="wide" aria-hidden="true" />} />
                ))}
              </PhoneSheetGroup>
            </PhoneSheet>
          ) : createPortal(
            <SidebarActionMenu button={visibilityButton} label={t("rowProperties:propertyVisibility")} width={200}
              close={() => setVisibilityFor(null)} rows={choices.map((value) => ({
                key: value, checked: visibilityOf(visibility) === value, label: label(value), run: () => choose(value),
              }))} />, document.body);
        })() : null}
      </div>
    );
  }

  return (
    <div className={phone ? sideClass : `${sideClass} ${styles.pageSide}`} data-layout-side="page">
      {phone ? null : <h2 className={styles.sideTitle}>{t("pageSettings")}</h2>}
      <div className={labelClass}>{t("structure")}</div>
      <div className={phone ? `${styles.structures} ${phoneStyles.structures}` : styles.structures}>
        {(["simple", "tabbed"] as const).map((structure) => (
          <button key={structure} type="button" className={styles.structure} aria-pressed={layout.structure === structure}
            onClick={() => onLayout(structure === "simple" ? removeLayoutTabs(layout) : { ...layout, structure })} data-layout-structure={structure}>
            <span aria-hidden="true" data-layout-structure-tile=""><StructureSketch tabbed={structure === "tabbed"} /></span>
            <span>{t(structure === "simple" ? "simple" : "tabbed")}</span>
          </button>
        ))}
      </div>
      <div className={labelClass}>{t("options")}</div>
      {group("options", <>
      <button ref={inlineButton} type="button" className={styles.optionRow} aria-haspopup="menu" aria-expanded={inlineMenu}
        onClick={() => setInlineMenu(true)} data-layout-option="inlineComments">
        <span>{t("inlineComments")}</span>
        <span className={styles.optionValue}>{t(layout.options.inlineComments === "minimal" ? "inlineMinimal" : "inlineDefault")}<ChevronRight size="tiny" aria-hidden="true" /></span>
      </button>
      {inlineMenu ? createPortal(
        <SidebarActionMenu button={inlineButton} label={t("inlineComments")} width={180} close={() => setInlineMenu(false)}
          rows={(["default", "minimal"] as const).map((value) => ({
            key: value, label: t(value === "minimal" ? "inlineMinimal" : "inlineDefault"), checked: layout.options.inlineComments === value,
            run: () => { onLayout({ ...layout, options: { ...layout.options, inlineComments: value } }); setInlineMenu(false); },
          }))} />, document.body) : null}
      {switchRow(t("pageComments"), layout.options.pageComments, (pageComments) => onLayout({ ...layout, options: { ...layout.options, pageComments } }), "pageComments")}
      {switchRow(t("propertyIcons"), layout.options.propertyIcons, (propertyIcons) => onLayout({ ...layout, options: { ...layout.options, propertyIcons } }), "propertyIcons")}
      {switchRow(t("fullWidth"), layout.options.fullWidth, (fullWidth) => onLayout({ ...layout, options: { ...layout.options, fullWidth } }), "fullWidth",
        t("fullWidthNote"))}
      {switchRow(t("templates"), layout.options.templates, (templates) => onLayout({ ...layout, options: { ...layout.options, templates } }), "templates",
        t("templatesNote"))}
      </>)}
    </div>
  );
}

/**
 * A structure's picture, drawn: a narrow page from 16px down, its title's
 * line, the tabs' three pills (the first dark) and its body below — 112×80
 * at the top of the tile.
 */
function StructureSketch({ tabbed }: { tabbed: boolean }) {
  const left = tabbed ? 24 : 32;
  return (
    <svg width="112" height="80" viewBox="0 0 112 80" data-layout-structure-sketch>
      <rect x="16.5" y="16.5" width="79" height="70" rx="3.5" fill="none" stroke="currentColor" strokeOpacity="0.2" />
      <rect x={left} y="24" width="31" height="4" rx="2" fill="currentColor" fillOpacity="0.4" />
      {tabbed ? [24, 40.5, 57].map((x, index) => (
        <rect key={x} x={x} y="31" width="14.5" height="4" rx="2" fill="currentColor" fillOpacity={index === 0 ? 1 : 0.4} />
      )) : null}
      <rect x={left} y={tabbed ? 41 : 34} width={tabbed ? 64 : 48} height="50" rx="2" fill="currentColor" fillOpacity="0.2" />
    </svg>
  );
}
