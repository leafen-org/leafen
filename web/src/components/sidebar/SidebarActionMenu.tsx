import { Fragment, useLayoutEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from "react";
import { createPortal } from "react-dom";
import { CheckIcon, ChevronRight } from "@/icons/leafen";
import { focusWhenFree } from "@/lib/focusThroughWaits";
import { besideRowOffset } from "@/lib/besideRowOffset";
import { windowHeight } from "@/lib/windowHeight";
import { NativeMenuItem, useNativeMenu, useNativeSubmenu } from "@/lib/nativeMenu";
import { menuTakesFocus } from "@/lib/menuTakesFocus";
import { placeAround, placeAtPoint, placeBeside, popoverRectOf, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { dimmedRowTip } from "@/lib/dimmedRowTips";
import { SwitchMark } from "@/components/Switch";
import { useMenuEscape } from "./sidebarMenuEscape";
import { sidebarPickerSearchFirst, useSidebarPickerOpened, type SidebarPickerSearch } from "./sidebarPickerSearch";
import { styles } from "./sidebarStyles";
import { SearchClearButton } from "@/components/PageActionSearch";
import { Backdrop } from "@/lib/overlayLayer";
import { menuParted, type MenuLine } from "@/lib/menuOrder";
import { type PickerWindowLine, pickerWindowBox, pickerWindowLine, usePickerWindow } from "@/lib/usePickerWindow";
import { appReadsFromRight } from "@/lib/textDirection";

export type SidebarMenuChoice = {
  key: string; label: string; icon?: ReactNode; checked?: boolean; disabled?: boolean;
  data?: Record<string, string>; run(): void;
};
export type SidebarMenuSubmenu = {
  label: string; width?: number; gap?: number; data?: Record<string, string>; radio?: boolean;
  choices?: SidebarMenuChoice[];
  /** A search over the choices, with no magnifier, 8 in from the list's top and sides, its clear button at its end
   *  once typed in;
   *  `remembers`, the picker whose openings it counts (sidebarPickerSearchFirst); `first`, it takes the focus however
   *  the list opens (a database's views);
   *  `empty`, said under the search once no choice is left (without it the menu ends under its search). */
  search?: { label: string; query: string; onQuery(query: string): void; remembers?: SidebarPickerSearch; first?: boolean; empty?: string };
  /** Content that is not a choice list (a name field, another picker). */
  custom?: (place: SidebarBesidePlace) => ReactNode;
};
export type SidebarMenuRow = {
  key: string; label: string; icon?: ReactNode; value?: string; disabled?: boolean; separatorBefore?: boolean;
  /** A line under the label saying what it does; title, why it is dim, in
   *  the dark tip before the row (a lit row's stays the browser's). */
  description?: string; title?: string;
  data?: Record<string, string>; checked?: boolean; run?: () => void; submenu?: SidebarMenuSubmenu;
  /** Draws "checked" as a switch at the row's end. */
  asSwitch?: boolean;
  /** A row that removes or revokes, in red. */
  danger?: boolean;
  /** A row that opens something further, its "›" at its end. */
  next?: boolean;
  /** A quiet word right after the label, set off by a dash. */
  note?: string;
};
/** A row named by its line among the menus' (menuOrder), which places it. */
export type SidebarOrderedRow = SidebarMenuRow & { key: MenuLine };
/** Rows as the sidebar's own menus list them, a section's, a shortcut's, a teamspace's: the menus' order, a line between the parts. */
export function sidebarRowsInOrder(rows: readonly SidebarOrderedRow[]): SidebarOrderedRow[] {
  return menuParted("section", rows, (row) => row.key, (row, separatorBefore) => ({ ...row, separatorBefore }));
}
/** Where a submenu opens beside its row; `byKeys`, opened from the keyboard rather than by the pointer. */
export type SidebarBesidePlace = { main: RefObject<HTMLDivElement | null>; trigger: RefObject<HTMLButtonElement | null>; back(): void; byKeys: boolean };

/**
 * A sidebar "…" menu: rows, some opening their choices
 * beside the row. Aria owns the menu's and submenus' focus, keys and hover;
 * the open menu keeps DOM focus and moves its highlight. Escape closes what
 * opened last wherever the keys are (before a peek or selection hears it).
 */
/**
 * A menu's width, grown by up to FONT_SLACK for a row whose words the
 * product's own typefaces draw wider (their few pixels are allowed, but not
 * a cut value — "다음에서 열기 · 전체 페이지 보기" fills a 240px menu
 * exactly). A menu with a search keeps its width; one as wide as its rows
 * (fit) follows them as they are typed down to, at least SEARCH_MIN wide.
 */
const FONT_SLACK = 24;
const SEARCH_MIN = 180;
function menuWidth(width: number | undefined, search: boolean, fit?: number, content?: boolean) {
  if (content && !search) return { width: "max-content", maxWidth: "calc(100vw - 24px)" };
  if (fit !== undefined) return { width: "max-content", maxWidth: fit, ...(search ? { minWidth: SEARCH_MIN } : {}) };
  return width === undefined || search ? { width } : { minWidth: width, width: "max-content", maxWidth: width + FONT_SLACK };
}

export function SidebarActionMenu({ button, label, width, fit, contentWidth = false, rows, close, search,
  shift = 0, gap = 4, heading, highlightFirst = false, current, pastWindow = false, data, at: pressedAt }: {
  button: RefObject<HTMLButtonElement | null>; label: string; width?: number; rows: SidebarMenuRow[];
  /** As wide as its rows, up to this (a person's teamspaces, 350px). */
  fit?: number;
  /** As wide as its rows, laid out: each at least
   * 200px, its icon 8px from the words, a row's note at least 230px wide. */
  contentWidth?: boolean;
  close(restoreFocus?: boolean): void;
  /** A question over the rows, not a row. */
  heading?: string;
  /** Its first row lit as it opens, however it was opened. */
  highlightFirst?: boolean;
  data?: Record<string, string>;
  /** A list of any length gets a search above it and scrolls; `empty`, said
   * on a row's line once no row is left (without it the menu ends under its search);
   * `clears`, "입력 값 지우기" at the field's end while it holds words (a page search's). */
  search?: { label: string; query: string; onQuery(query: string): void; empty?: string; clears?: boolean };
  /** How far before the button's start the menu starts, so "더 보기" lines its rows' icons up with the button's. */
  shift?: number;
  /** How far from the button it opens: 4px, as the menus; its "더 보기" stands 6px over it. */
  gap?: number;
  /** The row standing for what is chosen now, lit as it opens. */
  current?: string;
  /** Opens from the button's start even past its window's edge, to the screen's. */
  pastWindow?: boolean;
  /** Opens at this point, a row's right press, rather than by its button. */
  at?: { x: number; y: number; pressed?: boolean } | null;
}) {
  const menu = useRef<HTMLDivElement>(null), shade = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null), list = useRef<HTMLDivElement>(null);
  // Its shade is its own: a press outside a picker beside it closes it too (sidebarPickerBesideRow).
  // A list with a search scrolls within 70% of the window's height wherever
  // it stands, its place never stretching it on to the window's foot.
  const searching = Boolean(search);
  const position = usePopoverPlacement(menu, (size, viewport) => {
    const cap = searching ? viewport.height * 0.7 : undefined;
    if (pressedAt) return placeAtPoint(pressedAt, size, viewport, { cap });
    const at = popoverRectOf(button.current)!;
    // In a window (the settings window's tables) the menu stays inside it:
    // where it would run past the window's far edge it ends at the
    // button's end instead, as that window's other menus do.
    const holder = button.current?.closest<HTMLElement>('[role="dialog"], [role="alertdialog"]')?.getBoundingClientRect();
    const rtl = appReadsFromRight();
    const past = holder && (rtl ? at.right + shift - size.width < holder.left + 8 : at.left - shift + size.width > holder.right - 8);
    const align = !pastWindow && past ? "end" : "start", ends = align === "end" ? 0 : shift;
    return placeAround({ ...at, ...(rtl ? { left: at.left + ends, right: at.right + shift } : { left: at.left - shift, right: at.right - ends }) },
      size, viewport, { gap, align, cap });
  }, [gap, pastWindow, pressedAt, searching], undefined, { kind: "menu", restoreFocus: false, modalOwned: () => [shade.current] });
  // The open menu takes focus, so what is typed goes to it
  // and not to the page behind (2026-10-16: typing with the new-page menu open
  // went into the editor).
  const disabledKeys = useMemo(() => rows.filter((row) => row.disabled).map((row) => row.key), [rows]);
  const picker = useNativeMenu({ items: rows, open: position !== null, menuRef: menu, label,
    // Opened with the pointer it lights no row, from the keyboard its first.
    ...(search ? { focusOnOpen: true, highlightOnOpen: false, focusOwnerRef: searchRef }
      : highlightFirst || current !== undefined ? { focusOnOpen: true, highlightOnOpen: true, firstKey: current }
        : { focusOnOpen: true, quietOnPointer: true }),
    disabledKeys,
    keyOf: (row) => row.key, textOf: (row) => row.label, onAction: (row) => row.run?.() });
  // A list with a search, as long as a database's pages (the layout builder's "미리보기"), draws only the rows
  // around what it shows past 100, as a long picker does (usePickerWindow): each 28 high, two lines 44, 1 apart,
  // in the list that scrolls under its search, the lit one always — before it is placed too, as it is measured to be.
  const lit = picker.state.selectionManager.focusedKey;
  const lines = usePickerWindow({ scrollRef: list, open: Boolean(search), count: rows.length, lines: rows,
    keyAt: (index) => rows[index].key, sizeAt: (index) => rows[index].description ? 44 : 28, gap: 1,
    focused: lit == null ? -1 : rows.findIndex((row) => row.key === lit) });
  // In a window, a menu that closes gives the focus back to its button —
  // once its action frees it, unless what it did took the
  // focus on (a field, a window); else the window's keeper gave it to the
  // first control near the menu (2026-11-06: a server user's "기기 등록 코드"
  // left it on the users' search). On the page a closed menu leaves it to
  // what its caller says (close(restoreFocus)).
  useLayoutEffect(() => {
    const opener = button.current;
    if (!opener?.closest("[role=dialog], dialog")) return undefined;
    const root = menu.current;
    return () => {
      queueMicrotask(() => {
        const active = document.activeElement;
        const lost = !active || active === document.body || active === document.documentElement || Boolean(root?.contains(active));
        if (lost && opener.isConnected) focusWhenFree(opener);
      });
    };
  }, [button]);
  useMenuEscape(true, () => {
    const expanded = picker.rootTrigger.expandedKeysStack[0];
    if (expanded === undefined) { close(); return; }
    picker.rootTrigger.closeSubmenu(expanded, 0);
    menuTakesFocus(menu.current);
  });
  // A row as it draws: its separator above it, then its item, or its row whose choices open beside it.
  const drawn = (row: SidebarMenuRow) => <>
    {row.separatorBefore ? <div className={styles.sectionMenuSeparator} role="separator" /> : null}
    {row.submenu ? <SidebarSubmenuRow row={row} picker={picker} main={menu} /> : (
      <NativeMenuItem state={picker.state} itemKey={row.key} className={styles.sectionMenuItem} {...row.data}
        role={row.checked === undefined ? undefined : "menuitemcheckbox"} aria-checked={row.checked}
        title={row.disabled ? undefined : row.title}
        // Why a dim row is dim, beside it and wrapped at its width (dimmedRowTips.ts).
        {...(row.disabled ? dimmedRowTip(row.title, "row") : {})}
        data-described={row.description ? "true" : undefined} data-danger={row.danger ? "true" : undefined}>
        {({ labelProps, descriptionProps }) => <>
          {row.icon}
          {row.description ? <span className={styles.sectionMenuLabelStack}>
            <span {...labelProps} className={styles.sectionMenuLabel}>{row.label}</span>
            <span {...descriptionProps} className={styles.sectionMenuDescription}>{row.description}</span>
          </span> : <span {...labelProps} className={styles.sectionMenuLabel}>{row.label}</span>}
          {row.note ? <span className={styles.sectionMenuNote}>{row.note}</span> : null}
          {row.value ? <span className={styles.sectionMenuValue}>{row.value}</span> : null}
          {row.asSwitch ? <SwitchMark on={row.checked} /> : row.checked ? <CheckIcon size="small" aria-hidden="true" /> : null}
          {row.next ? <ChevronRight size="small" className={styles.sectionMenuNext} aria-hidden="true" /> : null}
        </>}
      </NativeMenuItem>
    )}
  </>;
  return (
    <>
      <Backdrop under="menu" ref={shade} className={styles.moreMenuBackdrop} onClick={() => close()} />
      <div {...picker.menuProps} ref={menu} className={styles.sectionMenu} {...data} data-content-width={contentWidth ? "" : undefined}
        data-searched={search ? "" : undefined}
        style={{ ...popoverPlacementStyle(position), ...menuWidth(width, Boolean(search), fit, contentWidth), ...(search ? { maxHeight: windowHeight(70) } : {}) }}>
        {search ? <>
          <label className={`${styles.viewChoiceSearch} ${styles.sectionMenuSearch}`}>
            <input ref={searchRef} value={search.query} placeholder={search.label} aria-label={search.label}
              {...picker.ownerProps} onKeyDown={picker.ownerProps.onKeyDown} onChange={(event) => search.onQuery(event.target.value)} />
            {search.clears ? <SearchClearButton value={search.query} inputRef={searchRef} onClear={() => search.onQuery("")} /> : null}
          </label>
          {/* Only the list under the search scrolls: the field keeps its place and its width, a scroll bar the
              system always shows taking its room from the rows alone. With nothing to say under it, no list. */}
          {heading || rows.length > 0 || search.empty ? <div ref={list} className={styles.sectionMenuList} role="presentation">
            {heading ? <div className={styles.sectionMenuHeading} role="presentation">{heading}</div> : null}
            {lines.windowed ? <div ref={lines.linesRef} role="presentation" style={pickerWindowBox(lines.height)}>
              {lines.lines.map((line: PickerWindowLine) => <div key={rows[line.index].key} {...pickerWindowLine(line, lines.measure)}>{drawn(rows[line.index])}</div>)}
            </div> : rows.map((row) => <Fragment key={row.key}>{drawn(row)}</Fragment>)}
            {search.empty && rows.length === 0 ? <div className={styles.sectionMenuEmpty} role="presentation">{search.empty}</div> : null}
          </div> : null}
        </> : <>
          {heading ? <div className={styles.sectionMenuHeading} role="presentation">{heading}</div> : null}
          {rows.map((row) => <Fragment key={row.key}>{drawn(row)}</Fragment>)}
        </>}
      </div>
    </>
  );
}

/** A row and the choices it opens beside the menu. The row owns its Aria
 * submenu trigger, so a menu's rows may vary without reordering hooks. */
export function SidebarSubmenuRow<T extends SidebarMenuRow>({ row, picker, main }: {
  row: T; picker: Pick<ReturnType<typeof useNativeMenu<T>>, "state" | "rootTrigger">; main: RefObject<HTMLDivElement | null>;
}) {
  const trigger = useRef<HTMLButtonElement>(null), side = useRef<HTMLDivElement>(null);
  // The menu itself takes the focus a list beside the row held, as the list closes (menuTakesFocus).
  const focusBack = () => menuTakesFocus(main.current);
  const submenu = useNativeSubmenu({ triggerKey: row.key, rootTrigger: picker.rootTrigger, parentMenuRef: main,
    submenuRef: side, triggerRef: trigger, focusBack, besideList: row.submenu?.custom ? customPicker : undefined });
  const spec = row.submenu!;
  // Before the picker goes: its layer, closing with the focus in it, gave the focus back to the menu's search.
  const back = () => { focusBack(); submenu.state.close(); };
  return (
    <>
      <NativeMenuItem state={picker.state} itemKey={row.key} buttonRef={trigger} className={styles.sectionMenuItem} {...row.data}
        itemOptions={{ ...submenu.submenuTriggerProps, onPress: (event) => {
          submenu.submenuTriggerProps.onPress?.(event);
          // A list with its own search, pressed open, takes the focus on
          // itself with nothing lit (SidebarChoiceMenu); others light their first.
          if (event.pointerType !== "mouse" && event.pointerType !== "touch") return;
          submenu.state.open(spec.search || spec.custom ? null : "first");
          // The row pressed is the lit one, whichever the keys had lit: Escape closing its list leaves it lit.
          picker.state.selectionManager.setFocused(true); picker.state.selectionManager.setFocusedKey(row.key);
        } }}>
        {({ labelProps }) => <>
          {row.icon}
          <span {...labelProps} className={styles.sectionMenuLabel}>{row.label}</span>
          {row.value ? <span className={styles.sectionMenuValue}>{row.value}</span> : null}
          <ChevronRight size="small" aria-hidden="true" />
        </>}
      </NativeMenuItem>
      {submenu.state.isOpen ? createPortal(spec.custom
        ? spec.custom({ main, trigger, back, byKeys: submenu.state.focusStrategy !== null })
        : <SidebarChoiceMenu spec={spec} main={main} trigger={trigger} menuRef={side}
          menuOptions={submenu.submenuProps} focusOnOpen={submenu.state.focusStrategy !== null} />, document.body) : null}
    </>
  );
}

/** A custom picker beside a sidebar menu's row (SidebarPagePicker, SidebarViewPicker), drawn on its own. */
function customPicker() {
  return document.querySelector("[data-sidebar-page-picker], [data-sidebar-view-picker]");
}

/** Where a beside part sits: level with its row, beside the menu; a list of
 * choices `aroundRow`, centred on its row as a menu's choices are (besideRowOffset). */
export function useSidebarBesidePlacement(element: RefObject<HTMLElement | null>, { main, trigger }: Pick<SidebarBesidePlace, "main" | "trigger">, gap = 4, aroundRow = false) {
  return usePopoverPlacement(element, (size, viewport) => {
    const box = popoverRectOf(main.current)!, row = trigger.current?.getBoundingClientRect();
    if (aroundRow && row) return placeBeside({ ...box, top: row.top, bottom: row.bottom }, size, viewport, { gap, offsetTop: besideRowOffset(row, size, viewport) });
    const top = (row?.top ?? box.top) - 4;
    return placeBeside({ ...box, top, bottom: top }, size, viewport, { gap });
  }, [], undefined, { kind: "submenu", restoreFocus: false, closesHost: false });
}

function SidebarChoiceMenu({ spec, main, trigger, menuRef, menuOptions, focusOnOpen }: {
  spec: SidebarMenuSubmenu; main: RefObject<HTMLDivElement | null>; trigger: RefObject<HTMLButtonElement | null>;
  menuRef: RefObject<HTMLDivElement | null>; menuOptions: NonNullable<Parameters<typeof useNativeMenu>[0]["menuOptions"]>;
  focusOnOpen: boolean;
}) {
  const choices = spec.choices ?? [];
  const searchRef = useRef<HTMLInputElement>(null);
  const remembers = spec.search?.remembers;
  // Read once as it opens: opened before, pressed open it takes its search too.
  const [searchFirst] = useState(() => focusOnOpen || Boolean(spec.search?.first || (remembers && sidebarPickerSearchFirst(remembers, false))));
  useSidebarPickerOpened(remembers);
  // A list with a search grows and shrinks as it is typed in: it stays level with its row.
  const place = useSidebarBesidePlacement(menuRef, { main, trigger }, spec.gap, !spec.search);
  const picker = useNativeMenu({ items: choices, open: place !== null, menuRef, label: spec.label, menuOptions,
    // A list with a search starts with no highlight. Opened from the keys it
    // takes the focus in its search, arrows entering the results; opened by
    // the pointer it takes the focus on itself, a letter typed going nowhere
    // until the search is pressed — the sidebar's "섹션 추가" › "팀스페이스"
    // and "데이터베이스 보기" (SidebarViewPicker). One that `remembers` takes its search
    // pressed open too once it has opened before (sidebarPickerSearchFirst), one
    // whose search is `first` — a database's views — always.
    // Holding the focus itself it lights no row (quietOnPointer), the checked
    // one neither: lit as the list took the focus, a letter typed ringed it.
    focusOnOpen: focusOnOpen || Boolean(spec.search), highlightOnOpen: focusOnOpen && !spec.search, quietOnPointer: Boolean(spec.search),
    focusOwnerRef: spec.search && searchFirst ? searchRef : undefined,
    firstKey: spec.search ? undefined : choices.find((choice) => choice.checked)?.key, disabledKeys: choices.filter((choice) => choice.disabled).map((choice) => choice.key),
    keyOf: (choice) => choice.key, textOf: (choice) => choice.label, onAction: (choice) => choice.run() });
  return (
    <div {...picker.menuProps} ref={menuRef} className={styles.sectionMenu} {...spec.data}
      style={place ? { ...popoverPlacementStyle(place), ...menuWidth(spec.width ?? 220, Boolean(spec.search)) } : { visibility: "hidden" }}>
      {spec.search ? (
        <label className={`${styles.viewChoiceSearch} ${styles.besideSearch}`}>
          <input ref={searchRef} value={spec.search.query} placeholder={spec.search.label} aria-label={spec.search.label}
            {...picker.ownerProps} onKeyDown={picker.ownerProps.onKeyDown} onChange={(event) => spec.search!.onQuery(event.target.value)} />
          <SearchClearButton value={spec.search.query} inputRef={searchRef} onClear={() => spec.search!.onQuery("")} />
        </label>
      ) : null}
      {choices.map((choice) => (
        <NativeMenuItem key={choice.key} state={picker.state} itemKey={choice.key} className={styles.sectionMenuItem} {...choice.data}
          role={spec.radio ? "menuitemradio" : "menuitem"} aria-checked={spec.radio ? Boolean(choice.checked) : undefined}>
          {({ labelProps }) => <>
            {choice.icon}
            <span {...labelProps} className={styles.sectionMenuLabel}>{choice.label}</span>
            {choice.checked ? <CheckIcon size="small" aria-hidden="true" /> : null}
          </>}
        </NativeMenuItem>
      ))}
      {spec.search?.empty && choices.length === 0 ? <div className={styles.sectionSubmenuEmpty} role="presentation">{spec.search.empty}</div> : null}
    </div>
  );
}

