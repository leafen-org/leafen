import { useMemo, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import { useTranslation } from "react-i18next";
import type { PropertyType } from "@/lib/types";
import { PropertyTypeIcon } from "./PropertyTypeIcon";
import { propertyTypesInParts } from "@/lib/menuChoiceParts";
import { MenuPartTitle } from "../MenuPartTitle";
import { propertyTypeFound, propertyTypeLabel, propertyTypeNamed } from "./propertyTypes";
import { useNewPropertyTypeRule } from "./newPropertyTypeRule";
import {
  TABLE_ADD_PROPERTY_GROUPS,
  tableAddPropertyRows,
  tableAddPropertyStep,
  type NewPropertySource,
  type TableAddPropertySpot,
} from "./tableAddPropertyModel";
import { keysMovedHighlight, pointerTakenRow, pointerTakes } from "@/lib/pointerHover";
import { scrollKeyWalkedRow } from "@/lib/menuKeyScroll";
import styles from "./TableAddProperty.module.css";
import heldStyles from "./typeSearchHeld.module.css";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { PropertyTypeInfo, usePropertyTypeTip } from "./PropertyTypeInfo";
import { PropertyTypeSearchToggle } from "./PropertyTypeSearchToggle";
import { focusOpenedField } from "@/components/editor/openedFieldCaret";
import { arrowAlongRow } from "@/lib/readingDirection";

// The types a new table property is chosen from, as the header "+" and
// its column menu's "insert left" and "insert right" offer them: two columns
// by group, a search, and the arrow keys moving the one Enter chooses.

const NONE: readonly PropertyType[] = [];

export type TablePropertyTypeChoice = ReturnType<typeof useTablePropertyTypeChoice>;

const ID_DIMMED: readonly PropertyType[] = ["unique_id"];

/**
 * The types to choose from, as the type lists' rule offers them
 * (useNewPropertyTypeRule): "ID" dimmed where the data source has one
 * already or is a wiki's (`idDimmed`, why), "Verification" left out where it
 * shows one or its pair's Owner, or is a wiki's.
 */
export function useTablePropertyTypeChoice(omit: readonly PropertyType[] = NONE, idSource?: NewPropertySource, open = true) {
  const rule = useNewPropertyTypeRule(idSource, open && Boolean(idSource), true);
  const idDimmed = rule.idDimmed;
  const dimmed = idDimmed ? ID_DIMMED : NONE;
  const leftOut = rule.leftOut;
  const [search, setSearch] = useState<string | null>(null);
  // The type marked, or none: the open search's own stop among the keys.
  const [at, setAt] = useState<TableAddPropertySpot | null>({ row: 0, column: 0 });
  // Words in the search keep the types they find in their groups, each group
  // after the first still under its line ("자" finds 숫자 over a line and 생성자 ·
  // 최종 편집자 under it) — so the keys walk the rows the list shows. They find
  // by the names shown only ("u" finds URL there, no type by its
  // English name).
  // With none it lists every type in the parts every list of them has (propertyTypesInParts).
  const { groups, firsts, titles } = useMemo(() => {
    const words = (search ?? "").trim(), offered = (type: PropertyType) => !omit.includes(type) && !leftOut.includes(type);
    if (!words) {
      const parts = propertyTypesInParts(TABLE_ADD_PROPERTY_GROUPS.flat().filter(offered), (type) => type);
      return { groups: parts.map((part) => part.rows), firsts: parts.map((_part, index) => index === 0), titles: parts.map((part) => part.title) };
    }
    const shown = TABLE_ADD_PROPERTY_GROUPS.map((group) => group.filter((type) => offered(type) && propertyTypeFound(type, words, { shownOnly: true })));
    const kept = shown.flatMap((group, index) => group.length ? [{ group, first: index === 0 }] : []);
    return { groups: kept.map(({ group }) => group), firsts: kept.map(({ first }) => first), titles: [] };
  }, [leftOut, omit, search]);
  const rows = useMemo(() => tableAddPropertyRows(groups), [groups]);
  const flatRows = useMemo(() => rows.flat(), [rows]);
  const chosen = at ? flatRows[at.row]?.[at.column] ?? null : null;
  const listRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);

  function reset() {
    setSearch(null);
    setAt({ row: 0, column: 0 });
  }

  // The keys move the mark (`tableAddPropertyStep`), which the pointer then
  // takes only as it moves into another type, the list scrolling as the
  // menus do to keep it in sight; `takeKeys` hands the keys to the list, out
  // of the field typed in — while the search is closed, to that search
  // undrawn, so an input method's first key opens it too (typeSearchHeld.module.css).
  function mark(next: TableAddPropertySpot | null, takeKeys: boolean) {
    keysMovedHighlight(listRef.current);
    setAt(next);
    if (takeKeys) (search === null && fieldFocusOnOpen() ? searchRef : listRef).current?.focus({ preventScroll: true });
    window.requestAnimationFrame(() => {
      const list = listRef.current;
      scrollKeyWalkedRow(list?.querySelector<HTMLElement>('[data-active="true"]'), list?.parentElement ?? null);
    });
  }

  // In the name or the search: Escape chooses nothing. Enter chooses the type
  // a name typed is the name of ("숫자" makes a number), else the type marked —
  // the search's first find once words are in it, nothing while it is empty.
  // ← and → are the field's own. In the search, empty at its stop, ↓ marks
  // the first type and ↑ the last; with words in it the arrows move on from
  // the find marked; either way the keys leave it for the list, its ring
  // falling to its faint line. In the name ↓ moves the mark on and hands the
  // keys to the list too, while ↑ moves it back and the name keeps them.
  function onFieldKeyDown(event: KeyboardEvent<HTMLInputElement>, finish: (type: PropertyType | null) => void,
    field: "name" | "search", name = "") {
    if (imeComposing(event)) return;
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      finish(null);
    } else if (fieldEnter(event)) {
      event.preventDefault();
      if (field === "search" && !(search ?? "").trim()) return;
      const named = propertyTypeNamed(name, TABLE_ADD_PROPERTY_GROUPS.flat().filter((type) => !omit.includes(type) && !leftOut.includes(type)));
      const type = named ?? chosen;
      if (type && !dimmed.includes(type)) finish(type);
    } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      // The search's words have marked a find, which ↓ moves on from (URL to the next
      // find); empty, it sits at its stop.
      const from = field === "search" && !(search ?? "").trim() ? null : at;
      mark(tableAddPropertyStep(flatRows, from, event.key, search !== null),
        field === "search" || event.key === "ArrowDown");
    }
  }

  // The keys in the list: the arrows move the mark, Enter chooses it, Escape
  // chooses nothing; a letter opens the search with it while the search is
  // closed, and goes nowhere while it is open.
  function onListKeyDown(event: KeyboardEvent<HTMLElement>, finish: (type: PropertyType | null) => void) {
    if (event.target !== event.currentTarget || imeComposing(event)) return;
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      finish(null);
    } else if (fieldEnter(event)) {
      event.preventDefault();
      if (chosen && !dimmed.includes(chosen)) finish(chosen);
    } else if (["ArrowDown", "ArrowUp", "ArrowLeft", "ArrowRight"].includes(event.key)) {
      event.preventDefault();
      // ← and → as the screen shows the two columns.
      mark(tableAddPropertyStep(flatRows, at, arrowAlongRow(event.key, event.currentTarget), search !== null), false);
    } else if (search === null && event.key.length === 1 && event.key.trim() && !event.metaKey && !event.ctrlKey && !event.altKey) {
      // The undrawn search takes the letter itself.
      if (event.currentTarget === searchRef.current) return;
      event.preventDefault();
      setSearch(event.key);
      setAt({ row: 0, column: 0 });
      focusOpenedField(() => searchRef.current);
    } else if (event.key === " " && event.currentTarget === searchRef.current) {
      event.preventDefault();
    }
  }

  // The pointer marks the type it moves onto, after the keys only once it
  // moves into another type.
  function onPointerMove(event: PointerEvent<HTMLDivElement>) {
    const type = pointerTakenRow(event);
    const row = type === null ? -1 : flatRows.findIndex((types) => types.includes(type as PropertyType));
    if (row < 0) return;
    const column = flatRows[row].indexOf(type as PropertyType);
    setAt((current) => current !== null && current.row === row && current.column === column ? current : { row, column });
  }

  // A name typed: the type it names marked and brought into sight, any other name the first type again, as it opened.
  function markNamed(name: string) {
    const type = propertyTypeNamed(name, flatRows.flat());
    const row = type ? flatRows.findIndex((types) => types.includes(type)) : -1;
    if (type && row >= 0) mark({ row, column: flatRows[row].indexOf(type) }, false);
    else setAt({ row: 0, column: 0 });
  }

  return { search, setSearch, at, setAt, rows, firsts, titles, reset, markNamed, onFieldKeyDown, onListKeyDown, dimmed, idDimmed, listRef, searchRef, onPointerMove };
}

export function TablePropertyTypeList({ choice, onFinish }: {
  choice: TablePropertyTypeChoice;
  onFinish(type: PropertyType | null): void;
}) {
  const { t } = useTranslation(["tableView", "rowProperties", "pageLayout"]);
  const { searchRef } = choice;
  const typeTip = usePropertyTypeTip();
  // A type the data source can't take more of shows dimmed, its "?" telling
  // why, as "ID" where the database has one or is a wiki's.

  // The 🔍 hands the keys to its search.
  function openSearch() {
    choice.setSearch("");
    focusOpenedField(() => searchRef.current);
  }

  let rowIndex = -1;
  return (
    <>
      <div className={styles.label}>
        <span>{t("chooseType")}</span>
        <PropertyTypeSearchToggle label={t("rowProperties:searchPropertyTypes")} open={choice.search !== null} onClick={openSearch} />
      </div>
      <input ref={searchRef} className={choice.search === null ? heldStyles.held : styles.search} value={choice.search ?? ""}
        placeholder={t("pageLayout:searchingTypes")} data-alone={choice.rows.length === 0 || undefined}
        tabIndex={choice.search === null ? -1 : undefined} data-type-keys-held={choice.search === null || undefined}
        aria-label={t("rowProperties:searchPropertyTypes")}
        onChange={(event) => { choice.setSearch(event.target.value); choice.setAt({ row: 0, column: 0 }); }}
        onKeyDown={(event) => choice.search === null ? choice.onListKeyDown(event, onFinish) : choice.onFieldKeyDown(event, onFinish, "search")} />
      {/* The groups as one list the pointer moves over, which takes the keys
          from the fields. */}
      <div ref={choice.listRef} className={styles.groups} tabIndex={-1} {...pointerTakes(choice.onPointerMove)}
        onKeyDown={(event) => choice.onListKeyDown(event, onFinish)}>
      {choice.rows.map((group, groupIndex) => (
        <div key={groupIndex} className={styles.group} role="group" data-later-group={!choice.firsts[groupIndex] || undefined}>
          {choice.titles[groupIndex] ? <MenuPartTitle name={choice.titles[groupIndex]!} className={styles.partTitle} /> : null}
          {group.map((row) => {
            rowIndex += 1;
            const current = rowIndex;
            return row.map((type, column) => (
              <button key={type} type="button" className={styles.type} role="menuitem" aria-disabled={choice.dimmed.includes(type) || undefined}
                data-key={type} data-property-type={type} data-active={(choice.at !== null && current === choice.at.row && column === choice.at.column) || undefined}
                onClick={() => { if (!choice.dimmed.includes(type)) onFinish(type); }}>
                <PropertyTypeIcon type={type} size="regular" />
                <span>{propertyTypeLabel(type)}</span>
                <PropertyTypeInfo type={type} dimmed={choice.dimmed.includes(type) && choice.idDimmed} tip={typeTip} />
              </button>
            ));
          })}
        </div>
      ))}
      </div>
      {typeTip.tip}
    </>
  );
}
