import { Fragment, useEffect, useRef, useState, type KeyboardEvent, type RefObject } from "react";
import { createPortal, flushSync } from "react-dom";
import { useTranslation } from "react-i18next";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import type { PropertyType } from "@/lib/types";
import { PropertyIcon } from "./PropertyIcon";
import { propertyNameButtonClass, PropertyTypeIcon } from "./PropertyTypeIcon";
import { propertyTypesInParts } from "@/lib/menuChoiceParts";
import { MenuPartTitle, type MenuPartName } from "../MenuPartTitle";
import { ROW_PAGE_MENU_EDGE } from "./RowPagePropertyMenu";
import { propertyTypeFound, propertyTypeLabel, propertyTypeNamed } from "./propertyTypes";
import { useNewPropertyTypeRule } from "./newPropertyTypeRule";
import type { NewPropertySource } from "./tableAddPropertyModel";
import styles from "./PageLayoutAddMenu.module.css";
import heldStyles from "./typeSearchHeld.module.css";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import type { IconPickerAnchor } from "../page/AnchoredEmojiPicker";
import { menuIconButtonProps } from "./menuIconButton";
import { PropertyIconPicker, propertyIconPickerAnchor } from "./PropertyIconPicker";
import { firstNewPropertyOpening, markNewPropertyOpened } from "./newPropertyOpening";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { useTypeListKeys } from "./typeListKeys";
import { PropertyTypeInfo, usePropertyTypeTip } from "./PropertyTypeInfo";
import { PropertyTypeSearchToggle } from "./PropertyTypeSearchToggle";
import { useEnglishAlsoRead } from "@/i18n/englishAlsoRead";
import { focusOpenedField } from "@/components/editor/openedFieldCaret";
import { pointerTakes } from "@/lib/pointerHover";

/**
 * A new property in one column: a "속성 이름" field beside a 28px tile
 * showing the text type, then "유형" with its 🔍 over the types. Nothing is
 * marked until the keys, the pointer or a name typed mark one — a name that
 * is a type's whole name marks that type and brings it into sight, any other
 * name none again: the arrows move the mark
 * from the name or the tile, which keep the keys, and from the search,
 * which hands them to the list; Enter makes the one marked, or the type a
 * name typed is the name of; the pointer marks the type it moves onto,
 * after the arrows only once it moves into another type. A type picked
 * makes a property named as typed, else for its type, with the icon its
 * tile picked. Escape or a press outside makes nothing.
 *
 * It is one window wherever it opens — under a database page's properties
 * and in a layout's title or property group: 1px under its button, or 1px
 * over it where only that side holds it whole; with room on neither, under
 * it moved up to the window's foot over it. It is placed so again at each
 * new height, so a list a search narrows stands over a button low in the
 * window once it no longer fits under it. Its tile is a button that picks the icon as the
 * table's new column's does, named "아이콘 바꾸기" ("Change icon"), with no hover
 * tip. Where the keys go is one rule, by when it opens (newPropertyOpening):
 * the first new property since the document loaded leaves the name
 * unfocused and a key typed opens the types' search with it, the list
 * narrowing and the window placed again at its new height ("d" in "유형 검색
 * 중…" leaving 날짜 …); every later one puts the keys in the name. That search
 * holds the keys from the start, undrawn until something is typed in it: an
 * input method composes only where a field has the focus already, so with the
 * focus on the tile and moved at the first key, "날짜" on a Mac came with its
 * first letter apart. Meanwhile its keys are the tile's.
 */
export function NewPropertyMenu({ anchor, label, types, idSource, onCreate, onClose, data }: {
  anchor: RefObject<HTMLElement | null>;
  label: string;
  types: readonly PropertyType[];
  /** The data source, whose ID property dims "ID" and Verification leaves it out (useNewPropertyTypeRule). */
  idSource?: NewPropertySource;
  onCreate(type: PropertyType, name: string, icon?: string): void;
  onClose(): void;
  data?: Record<string, string>;
}) {
  const { t } = useTranslation(["pageLayout", "tableView"]);
  // The first new property since the document loaded keeps the keys for the types' search.
  const [typeKeys] = useState(firstNewPropertyOpening);
  useEffect(() => markNewPropertyOpened(), []);
  const [name, setName] = useState("");
  const [icon, setIcon] = useState<string | null>(null);
  const [iconAnchor, setIconAnchor] = useState<IconPickerAnchor | null>(null);
  const [typeQuery, setTypeQuery] = useState<string | null>(null);
  const menu = useRef<HTMLDivElement>(null);
  const nameRef = useRef<HTMLInputElement>(null);
  const iconRef = useRef<HTMLButtonElement>(null);
  const typeSearchRef = useRef<HTMLInputElement>(null);
  const typesRef = useRef<HTMLDivElement>(null);
  // On a touch screen, where a field raises the keyboard, the tile holds the keys itself.
  useEffect(() => {
    if (typeKeys) (fieldFocusOnOpen() ? typeSearchRef : iconRef).current?.focus({ preventScroll: true });
  }, [typeKeys]);
  // The tile keeps its keyboard look where the keys opened the window, the undrawn search holding them for it.
  const [byKeys] = useState(() => anchor.current?.matches(":focus-visible") ?? false);
  // By its button as the page's property menus are by a property's name (RowPagePropertyMenu): whole up to
  // 80% of the window, scrolling past that; moved up by whole pixels till it stands wholly 10.5 over the
  // window's foot (wholeInside: at a 723px window its 578.4 list from a button whose foot is at 466 stands at 134).
  const place = usePopoverPlacement(menu, (size, viewport) => {
    const button = popoverRectOf(anchor.current) ?? { top: 0, bottom: 0, left: 0, right: 0 };
    return placeAround(button, size, viewport,
      { gap: 1, minHeight: 160, whole: true, marginY: ROW_PAGE_MENU_EDGE, cap: viewport.height * 0.8, wholeInside: true });
  }, [], undefined, { kind: "menu", onEscape: onClose, onOutsidePress: onClose,
    inside: () => [anchor.current, document.querySelector<HTMLElement>("[data-new-property-icon-picker]")] });
  const rule = useNewPropertyTypeRule(idSource, Boolean(idSource));
  const offered = types.filter((type) => !rule.leftOut.includes(type));
  const idDimmed = rule.idDimmed;
  // The types' English names (propertyTypeFound), asked for as a search is typed: it is drawn again as they come.
  useEnglishAlsoRead(Boolean(typeQuery?.trim()));
  // In their parts (propertyTypesInParts); those a search finds in one list, as it finds them.
  const parts: { title?: MenuPartName; rows: readonly PropertyType[] }[] = typeQuery ? [{ rows: offered.filter((type) => propertyTypeFound(type, typeQuery)) }]
    : propertyTypesInParts(offered, (type) => type);
  const shown = parts.flatMap((part) => part.rows);
  // Nothing is marked as it opens; the keys move the mark (typeListKeys).
  const keys = useTypeListKeys({ keys: shown, searchOpen: typeQuery !== null, searchWords: Boolean(typeQuery?.trim()),
    listRef: typesRef, menuRef: menu, onChoose: (type) => create(type as PropertyType) });
  // Each type's "ⓘ" on the row under the pointer, its words in a tip beside it (PropertyTypeInfo).
  const typeTip = usePropertyTypeTip();

  function create(type: PropertyType) {
    if (idDimmed && type === "unique_id") return;
    onCreate(type, name, icon ?? undefined);
  }

  // A name that is a type's name marks that type, in sight; any other name the opening mark (none).
  function named(value: string) {
    setName(value);
    keys.markName(propertyTypeNamed(value, shown));
  }

  // Words typed in the search mark the first type they find.
  function search(value: string) {
    setTypeQuery(value);
    keys.setMarked((value ? offered.find((type) => propertyTypeFound(type, value)) : propertyTypesInParts(offered, (type) => type)[0]?.rows[0]) ?? null);
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>, field: "name" | "search") {
    if (imeComposing(event)) return;
    if (field === "name" ? keys.onNameKeyDown(event) : keys.onSearchKeyDown(event)) return;
    if (fieldEnter(event)) {
      event.preventDefault();
      const type = propertyTypeNamed(name, offered) ?? (keys.at === null ? undefined : shown[keys.at]);
      if (type) create(type);
    }
  }

  // The undrawn search's keys, the tile's: Enter and Space press it, Tab goes on from it, the arrows move the mark.
  function onHeldKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (imeComposing(event) || keys.onNameKeyDown(event)) return;
    if (fieldEnter(event) || event.key === " ") {
      event.preventDefault();
      iconRef.current?.click();
    } else if (event.key === "Tab") {
      iconRef.current?.focus({ preventScroll: true });
    }
  }

  function toggleSearch() {
    flushSync(() => setTypeQuery((current) => current === null ? "" : null));
    if (typeQuery === null && fieldFocusOnOpen()) typeSearchRef.current?.focus({ preventScroll: true });
  }

  // The keys the list holds once the search hands them over (the menu itself
  // focused); the tile's arrows move the mark, the tile keeping the keys; a
  // key typed with no field focused goes to the types' search, opened for it
  // before the key lands, so a composition starts there too.
  function onMenuKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    if (event.defaultPrevented || event.target instanceof HTMLInputElement) return;
    if (keys.onListKeyDown(event) || keys.onNameKeyDown(event)) return;
    if (!typeKeys || event.metaKey || event.ctrlKey || event.altKey) return;
    if (event.key.length !== 1 && !imeComposing(event)) return;
    if (event.key === " " && event.target instanceof HTMLButtonElement) return;
    flushSync(() => { setTypeQuery((current) => current ?? ""); keys.setMarked(shown[0] ?? null); });
    typeSearchRef.current?.focus({ preventScroll: true });
  }

  function closeIconPicker() {
    setIconAnchor(null);
    focusOpenedField(() => nameRef.current);
  }

  return createPortal(
    <>
      <div ref={menu} className={`${styles.menu} ${styles.newProperty}`} role="dialog" aria-label={label} style={popoverPlacementStyle(place)}
        tabIndex={-1} onKeyDown={onMenuKeyDown} data-new-property-menu {...data}>
        <div className={styles.nameRow}>
          {/* The new property's mark, the text type's or the icon picked, drawn
              as by any property's name field (propertyNameButtonClass). */}
          <button ref={iconRef} type="button" className={`${styles.nameType} ${propertyNameButtonClass}`}
            {...menuIconButtonProps(t("tableView:changePropertyIcon"), iconAnchor !== null)} data-new-property-icon-button data-by-keys={byKeys || undefined}
            onClick={(event) => {
              setIconAnchor(propertyIconPickerAnchor(event.currentTarget));
            }}>
            <PropertyIcon property={{ type: "rich_text", config: icon ? { icon } : undefined }} size="regular" />
          </button>
          <input ref={nameRef} autoFocus={!typeKeys} className={styles.nameField} value={name} placeholder={t("propertyName")} aria-label={t("propertyName")}
            onChange={(event) => named(event.target.value)} onKeyDown={(event) => onKeyDown(event, "name")} data-layout-new-property-name />
        </div>
        <div className={styles.typeHead}>
          <span>{t("propertyType")}</span>
          <PropertyTypeSearchToggle label={t("searchTypes")} open={typeQuery !== null}
            onClick={toggleSearch} data={{ "data-layout-type-search-button": "" }} />
        </div>
        {typeQuery === null && !typeKeys ? null : (
          <input ref={typeSearchRef} className={typeQuery === null ? heldStyles.held : styles.typeSearch} value={typeQuery ?? ""}
            placeholder={t("searchingTypes")} aria-label={t("searchTypes")} tabIndex={typeQuery === null ? -1 : undefined}
            onChange={(event) => search(event.target.value)} onKeyDown={(event) => typeQuery === null ? onHeldKeyDown(event) : onKeyDown(event, "search")}
            data-layout-type-search={typeQuery === null ? undefined : ""} data-type-keys-held={typeQuery === null || undefined} />
        )}
        <div ref={typesRef} className={styles.typeRows} {...pointerTakes(keys.onPointerMove)}>
          {parts.map((part) => <Fragment key={part.title ?? ""}>
          {part.title ? <MenuPartTitle name={part.title} line={part !== parts[0]} /> : null}
          {part.rows.map((type) => (
            <button key={type} type="button" className={styles.typeRow} data-active={type === keys.marked || undefined}
              aria-disabled={(idDimmed && type === "unique_id") || undefined}
              onClick={() => create(type)} data-key={type} data-layout-add-type={type}>
              <PropertyTypeIcon type={type} size="regular" /><span>{propertyTypeLabel(type)}</span>
              <PropertyTypeInfo type={type} dimmed={type === "unique_id" && idDimmed} tip={typeTip} />
            </button>
          ))}
          </Fragment>)}
        </div>
      </div>
      {typeTip.tip}
      {iconAnchor ? (
        <PropertyIconPicker anchor={iconAnchor} marker="new-property-icon-picker" onClose={closeIconPicker}
          picker={{
            label: t("tableView:changePropertyIcon"),
            onPickBuiltInIcon: (picked) => { setIcon(picked); closeIconPicker(); },
            onRemove: () => { setIcon(null); closeIconPicker(); },
          }} />
      ) : null}
    </>,
    document.body,
  );
}
