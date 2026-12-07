import { useLayoutEffect, useId, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  ActivityIcon, ClockIcon, IconFoodIcon, IconObjectsIcon, IconShapesIcon, IconSymbolsIcon, NatureIcon, Search, ShuffleIcon, SmileyIcon, TravelIcon,
} from "@/icons/leafen";
import { GROUP_BAR_TIP } from "@/lib/tipPlacement";
import { SearchClearButton } from "@/components/PageActionSearch";
import { type PopoverRect, popoverRectOf } from "@/lib/popoverPlacement";
import { CaretPickerCell, useCaretPicker } from "@/lib/caretPicker";
import { GridCellTip, IconTipButton } from "@/components/IconTipButton";
import type { useBuiltInIconChoice } from "./builtInIconChoice";
import { BuiltInIconGlyph } from "./PageIcon";
import { drawNativeIconsAhead } from "./nativeIconDrawing";
import { filteredNativeIcons, nativeIconCellLabel, nativeIconLabel } from "./nativeIcons";
import { NATIVE_ICON_GROUPS, nativeIconsByGroup, nativeIconsInGroupOrder, type NativeIconGroup } from "./nativeIconGroups";
import { IconColorDot, IconColorPalette, IconColorRow } from "./PageIconColorPalette";
import { usePickerCellsDrawn } from "./pickerCellsDrawn";
import { RECENT_BUILT_IN_ICON_ROWS, readRecentBuiltInIcons } from "./builtInIconRecent";
// The filter row is the emoji tab's, as Notion's two tabs share one (seen 2026-11-06).
import topStyles from "./EmojiPickerTop.module.css";
import colorStyles from "./PageIconColor.module.css";
import styles from "./PageIconPicker.module.css";
// The group bar is the emoji tab's, as Notion's two tabs share one (seen 2026-12-06).
import barStyles from "./EmojiCatalogPanel.module.css";
import phoneList from "./PhonePickerList.module.css";
import { fieldFocusOnOpen } from "@/lib/screenKind";

type BuiltInIconChoice = ReturnType<typeof useBuiltInIconChoice>;
/** The grid's twelve 32px cells a row (PageIconPicker.module.css .grid; on a phone fewer 44px ones, PhonePickerList, measured once it is drawn). */
const GRID_COLUMNS = 12, CELL_PX = 32;
/**
 * The tab's list, as Notion's (measured 2026-11-16 at 1440; 2026-12-06 with
 * its group bar under it): 249px down to the bar, each group 4px in, its name
 * block 33.9px over its first row (6 over a 14.9px name, 9 under it) and 4
 * under its last.
 */
const LIST_PX = 249, GROUP_HEAD_PX = 33.9, GROUP_END_PX = 4;
const GROUP_MARKS = {
  recent: ClockIcon, people: SmileyIcon, nature: NatureIcon, food: IconFoodIcon, activity: ActivityIcon,
  travel: TravelIcon, objects: IconObjectsIcon, shapes: IconShapesIcon, symbols: IconSymbolsIcon,
} as const;
type IconGroupKey = NativeIconGroup | "recent";

/** The icon rows the list shows as it opens, under the recent ones' group: drawn first (pickerCellsDrawn.ts). */
function firstIconRows(recentCount: number, columns: number, filtered: boolean) {
  const recentRows = Math.ceil(recentCount / columns);
  const above = recentRows ? GROUP_HEAD_PX + recentRows * CELL_PX + GROUP_END_PX : 0;
  return Math.ceil((LIST_PX - above - (filtered ? GROUP_END_PX : GROUP_HEAD_PX)) / CELL_PX);
}

// What the tab shows as it opens — its recent icons and its first rows, as
// many as twelve a row show with no recent group above them — is worked out
// ahead, once the page's start has settled (nativeIconDrawing.tsx).
drawNativeIconsAhead(() => [...readRecentBuiltInIcons(),
  ...nativeIconsInGroupOrder.slice(0, firstIconRows(0, GRID_COLUMNS, false) * GRID_COLUMNS)]);

/** Catalog/native values stay here; the public grid owns transient focus,
 * spatial navigation, option press and the real search caret relationship. */
export function PageIconBuiltInPanel({ choice, query, onQuery, onRemove, onClose, touchCard = false }: {
  choice: BuiltInIconChoice; onRemove?: () => void; onClose(): void;
  query: string; onQuery(value: string): void;
  /**
   * In a touch screen's card (TouchPickerCard) its filter's focus waits for a
   * tap, and no icon is lit until the arrows move one, as Notion's iPad and
   * phones (seen 2026-11-17 in iPhone Safari at 402, dark and light, and iPad
   * Safari at 834: the tab opened, its filter tapped and "A" typed, no cell
   * lit; its emoji tab lights its first, as here); at a desk the first is lit
   * as the tab opens, as Notion's at 1440.
   */
  touchCard?: boolean;
}) {
  const { t } = useTranslation("emojiPicker");
  const id = useId(), listRef = useRef<HTMLDivElement>(null), gridRef = useRef<HTMLDivElement>(null), searchRef = useRef<HTMLInputElement>(null);
  const colorButtonRef = useRef<HTMLButtonElement>(null), rowTriggerRef = useRef<HTMLButtonElement>(null);
  const [colorsOpen, setColorsOpen] = useState(false);
  const [rowAnchor, setRowAnchor] = useState<PopoverRect | null>(null);
  const { color, eachTime, choosing } = choice;
  const filtered = Boolean(query.trim());
  // How many cells a row holds and how tall each is: twelve of 32px, or as many 44px ones as fit a phone's card.
  const [columns, setColumns] = useState(GRID_COLUMNS);
  const [cellPx, setCellPx] = useState(CELL_PX);
  // The icons picked last lead the list, two rows of them, until a filter is typed, as Notion's.
  const [recent] = useState(readRecentBuiltInIcons);
  const recentItems = useMemo(() => filtered ? []
    : recent.slice(0, RECENT_BUILT_IN_ICON_ROWS * columns).map(name => ({ key: `recent:${name}`, name })), [filtered, recent, columns]);
  // Under their groups in Notion's order (nativeIconGroups.ts); a filter's matches in one list by rank, with no names.
  const items = useMemo(() => (filtered ? filteredNativeIcons(query) : nativeIconsInGroupOrder).map(name => ({ key: name, name })), [filtered, query]);
  // The grid draws the rows it shows as the tab opens and the rest a step at
  // a time after that frame, as the emoji tab's (pickerCellsDrawn.ts).
  const { drawn, allDrawn, drawAll } = usePickerCellsDrawn(items.length, query, firstIconRows(recentItems.length, columns, filtered) * columns);
  const shown = useMemo(() => allDrawn ? items : items.slice(0, drawn), [items, drawn, allDrawn]);
  // The groups as far as they are drawn, and the room the rest will take.
  const groups = useMemo(() => {
    let from = 0;
    return nativeIconsByGroup.map(({ key, names }) => {
      const group = { key, at: from, total: names.length, items: shown.slice(from, from + names.length) };
      from += names.length;
      return group;
    });
  }, [shown]);
  const restPx = allDrawn ? 0 : filtered ? (Math.ceil(items.length / columns) - Math.ceil(drawn / columns)) * cellPx
    : groups.reduce((room, group) => room + (Math.ceil(group.total / columns) - Math.ceil(group.items.length / columns)) * cellPx
      + (group.items.length ? 0 : GROUP_HEAD_PX + GROUP_END_PX + 8), 0);
  // The group the bar marks: the one at the list's top, or the one it was last asked for.
  const [current, setCurrent] = useState<IconGroupKey | null>(null);
  const barKeys: readonly IconGroupKey[] = [...(recentItems.length ? ["recent" as const] : []), ...NATIVE_ICON_GROUPS];
  const pendingGroup = useRef<IconGroupKey | null>(null);
  useLayoutEffect(() => {
    const key = pendingGroup.current;
    const group = key ? listRef.current?.querySelector(`[data-icon-group="${key}"]`) : null;
    if (!group) return;
    pendingGroup.current = null;
    scrollListTo(group);
  });
  const choices = useMemo(() => [...recentItems, ...shown], [recentItems, shown]);
  // Each icon a grid cell holding no state of its own (`CaretPickerCell`),
  // its picture drawn again only when the icons or their color change.
  const glyphs = useMemo(() => new Map([...recentItems, ...items].map(({ name }) => [name, <BuiltInIconGlyph icon={{ name, color }} size={24} />])),
    [recentItems, items, color]);
  // The cell pressed, which the row of colors stands under ("choose every time").
  const pressedKey = useRef<string | null>(null);
  const picker = useCaretPicker({ items: choices, query, id, label: t("icons.gridLabel"), listRef, ownerRef: searchRef,
    layout: "grid", tab: "leave", lightFirst: !touchCard,
    keyOf: item => item.key, textOf: item => nativeIconLabel(item.name),
    onPick: item => { pressedKey.current = item.key; choice.pickIcon(item.name); }, onClose });
  useLayoutEffect(() => {
    const grid = gridRef.current;
    const tracks = grid ? getComputedStyle(grid).gridTemplateColumns.split(" ").filter(Boolean) : [];
    if (tracks.length && tracks.length !== columns) setColumns(tracks.length);
    const size = parseFloat(tracks[0] ?? "");
    if (size && size !== cellPx) setCellPx(size);
  }, [columns, cellPx]);
  // Geometry/return target reads the actual native icon row; it never builds
  // another keyboard collection or chooses an option.
  useLayoutEffect(() => {
    const option = choosing ? listRef.current?.querySelector<HTMLButtonElement>(
      `[data-native-icon-key="${CSS.escape(pressedKey.current ?? choosing)}"]`) : null;
    if (option) rowTriggerRef.current = option;
    setRowAnchor(popoverRectOf(option));
  }, [choosing]);
  /** Scrolls the list alone to a group's top, never the page around the picker. */
  function scrollListTo(group: Element) {
    const list = listRef.current;
    if (list) list.scrollTop += group.getBoundingClientRect().top - list.getBoundingClientRect().top;
  }
  /** A group from the bar: its name at the list's top, the whole list drawn first where it isn't yet. */
  function showGroup(key: IconGroupKey) {
    setCurrent(key);
    const group = listRef.current?.querySelector(`[data-icon-group="${key}"]`);
    if (group) { scrollListTo(group); return; }
    pendingGroup.current = key;
    drawAll();
  }
  /** The group at the list's top edge, which the bar marks as the list scrolls. */
  function followScroll() {
    if (choosing) choice.cancel();
    const list = listRef.current;
    if (!list || filtered) return;
    const top = list.getBoundingClientRect().top + 1;
    let key: IconGroupKey | null = null;
    for (const group of list.querySelectorAll<HTMLElement>("[data-icon-group]")) {
      if (key !== null && group.getBoundingClientRect().top > top) break;
      key = group.dataset.iconGroup as IconGroupKey;
    }
    setCurrent(key);
  }
  const groupLabel = (key: IconGroupKey) => key === "recent" ? t("icons.recentLabel") : t(`icons.groups.${key}`);
  const marked = current !== null && barKeys.includes(current) ? current : barKeys[0];
  const cell = ({ key, name }: { key: string; name: string }, index: number) => (
    <CaretPickerCell key={key} {...picker.cell(key)} className={`${styles.emoji} ${phoneList.cell}`} data-emoji-index={index}
      data-native-icon-option={name} data-native-icon-key={key}
      aria-label={nativeIconCellLabel(name, color)}>{glyphs.get(name)}</CaretPickerCell>
  );
  return <div data-icon-panel>
    <div className={topStyles.top}>
      <span className={topStyles.searchBox}>
        <Search className={topStyles.searchMark} size="small" aria-hidden="true" />
        <input ref={searchRef} className={topStyles.search} placeholder={t("emoji.searchPlaceholder")} value={query}
          aria-label={t("icons.searchLabel")} role="combobox" aria-autocomplete="list" aria-controls={id}
          aria-expanded="true" aria-activedescendant={picker.activeId}
          onChange={event => { onQuery(event.target.value); choice.cancel(); }}
          onKeyDown={event => picker.onCaretKeyDown(event.nativeEvent)} autoFocus={!touchCard && fieldFocusOnOpen()} />
        <SearchClearButton value={query} inputRef={searchRef} over onClear={() => { onQuery(""); choice.cancel(); }} />
      </span>
      {/* Random and the color name themselves in the dark tip under them, as the emoji tab's (EmojiCatalogPanel). */}
      <IconTipButton className={`${topStyles.iconButton} ${topStyles.outlined}`} disabled={!items.length} placement="bottom"
        onClick={() => { pressedKey.current = null; choice.shuffleIcon(items[Math.floor(Math.random() * items.length)].name); }} label={t("icons.randomLabel")}>
        <ShuffleIcon size="tiny" aria-hidden="true" />
      </IconTipButton>
      {/* A property's picker has no ● (builtInIconChoice). */}
      {choice.colors ? <div className={colorStyles.iconColorControl}>
        {/* Named with its color, its tip "아이콘 색상 선택" alone, as Notion's (seen 2026-11-17 at 1440). */}
        <IconTipButton ref={colorButtonRef} className={`${topStyles.iconButton} ${topStyles.outlined}`}
          aria-haspopup="dialog" aria-expanded={colorsOpen} placement="bottom" tip={t("icons.colorTip")}
          label={t("icons.colorLabel", { color: eachTime ? t("icons.noColor") : t(`icons.colors.${color}`) })}
          onClick={() => setColorsOpen(value => !value)}>
          <IconColorDot color={eachTime ? null : color} size="tiny" />
        </IconTipButton>
        {colorsOpen && <IconColorPalette choice={choice} triggerRef={colorButtonRef} onClose={() => setColorsOpen(false)} />}
      </div> : null}
      {onRemove && <button type="button" className={styles.remove} onClick={onRemove} aria-label={t("remove.ariaLabel")}>
        {t("remove.label")}</button>}
    </div>
    {/* One list down to the group bar, the groups' names scrolling with their icons, as Notion's (seen 2026-11-16;
        its groups 2026-12-06 at 1440 and on the A90 at 411: "사용자" … "기호와 컨트롤" each under its name). */}
    <div {...picker.listBoxProps} className={`${styles.iconList} ${phoneList.list} nscroll`} ref={listRef} onScroll={followScroll}>
      {recentItems.length ? <div role="group" aria-label={t("icons.recentLabel")} className={`${styles.iconGroup} ${phoneList.group}`} data-icon-group="recent">
        <div className={`${styles.sectionLabel} ${phoneList.label}`}>{t("icons.recentLabel")}</div>
        <div className={`${styles.grid} ${phoneList.band}`}>{recentItems.map(cell)}</div>
      </div> : null}
      {!items.length ? <div className={styles.iconNoMatches} role="status">{t("emoji.noMatches")}</div> : filtered ? (
        <div role="group" aria-label={t("icons.sectionLabel")} className={`${styles.iconGroup} ${phoneList.group}`}>
          <div className={`${styles.grid} ${phoneList.band}`} ref={gridRef}>{shown.map((item, index) => cell(item, index))}</div>
        </div>
      ) : groups.filter((group) => group.items.length).map((group, place) => (
        <div key={group.key} role="group" aria-label={groupLabel(group.key)} className={`${styles.iconGroup} ${phoneList.group}`} data-icon-group={group.key}>
          <div className={`${styles.sectionLabel} ${phoneList.label}`}>{groupLabel(group.key)}</div>
          <div className={`${styles.grid} ${phoneList.band}`} ref={place === 0 ? gridRef : undefined}>
            {group.items.map((item, index) => cell(item, recentItems.length + group.at + index))}
          </div>
        </div>
      ))}
      {/* The rows not drawn yet keep their room, so the list opens at its full height and its scroll bar stays put. */}
      {allDrawn ? null : <div aria-hidden="true" className={styles.gridRest} style={{ height: restPx }} />}
    </div>
    {/* The groups' bar under the list, the group in view marked, as the emoji tab's; a filter's single list keeps its room. */}
    <div className={barStyles.groups} role="toolbar" aria-label={t("icons.groupsLabel")} data-hidden={filtered ? "true" : undefined} data-icon-groups>
      {barKeys.map((key) => {
        const Mark = GROUP_MARKS[key];
        return (
          <IconTipButton key={key} className={barStyles.groupButton} label={groupLabel(key)} placement={GROUP_BAR_TIP}
            aria-pressed={key === marked} data-icon-group-button={key} onClick={() => showGroup(key)}>
            <Mark size="wide" aria-hidden="true" />
          </IconTipButton>
        );
      })}
    </div>
    {/* The lit icon's name under it once the keys or the pointer moved the highlight, as Notion's (seen 2026-11-14). */}
    <GridCellTip gridRef={listRef} cellKey={picker.tipKey}
      label={choices[picker.active] ? nativeIconLabel(choices[picker.active].name) : undefined} />
    {choosing && rowAnchor && <IconColorRow choice={choice} name={choosing} anchor={rowAnchor} triggerRef={rowTriggerRef} />}
  </div>;
}
