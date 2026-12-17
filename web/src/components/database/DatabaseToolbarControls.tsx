import { useContext, type RefObject } from "react";
import { flushSync } from "react-dom";
import { useDatabaseInTrash } from "./useDatabaseInTrash";
import { usePageLayoutTabMode } from "./pageLayoutTabEnvironment";
import { useTranslation } from "react-i18next";
import {
  DoubleChevronLeft,
  DoubleChevronRight,
  FilterIcon,
  ExpandDiagonalIcon,
  LightningIcon,
  Search,
  SlidersIcon,
  SortIcon,
} from "@/icons/leafen";
import { SearchClearButton } from "@/components/PageActionSearch";
import { useRouter } from "@/lib/router";
import { TopBarLock } from "../page/TopBarLock";
import { useDatabaseFullPageLink } from "./databaseFullPageLink";
import { useDatabaseLock } from "./databaseStructureLock";
import { databaseViewLabels } from "./databaseViewLabels";
import { DatabaseSearchableContext } from "./databaseNewRowControl";
import inertStyles from "./DatabaseToolbarInert.module.css";
import phoneSearchStyles from "./DatabaseToolbarPhoneSearch.module.css";
import type { DatabaseToolbarMenu } from "./databaseToolbarModel";
import styles from "./databaseSheet";
import { fieldEscape } from "@/lib/fieldKeyBoundary";

// The toolbar's buttons: filter, sort, automations and search, then
// "Settings", which opens the view's layout, properties, grouping,
// conditional color and data source settings in a panel. Each icon names
// itself in a tip above it — "»", the filter, sort, automations, search,
// the full page, settings and "«" alike; "새로 만들기" and its "⌄" have none.
type ControlsProps = {
  filterCount: number;
  /**
   * Whether a filter rows go by is set: one still waiting for its value
   * leaves the icon grey (its orange dot kept while unsaved). Without it,
   * any filter.
   */
  filtersApplied?: boolean;
  openMenu: DatabaseToolbarMenu | null;
  /** Whether the viewer can't edit the view: they see its filters, sorts and search alone. */
  readOnly: boolean;
  /** Whether filters and sorts the viewer can't save apply for them alone. */
  ownQuery: boolean;
  /** Whether the viewer's own filters and sorts apply now, not yet the view's: a phone's "필터 및 정렬" carries an orange dot. */
  unsavedQuery?: boolean;
  /** On a computer, whether the viewer's own filters, or sorts, differ from the view's: an orange dot on "필터" or "정렬". */
  unsavedFilters?: boolean;
  unsavedSorts?: boolean;
  /** Whether the viewer can edit the database though its lock keeps its views: its settings and automations stay. */
  settingsWritable?: boolean;
  /**
   * A signed-in viewer who can only comment or read: the settings open to be
   * looked at, the rows they can't change dimmed.
   */
  readerSettings?: boolean;
  search: string;
  searchOpen: boolean;
  searchRef: RefObject<HTMLInputElement | null>;
  sortCount: number;
  onSearchChange(value: string): void;
  onSearchOpenChange(open: boolean): void;
  onToggleMenu(menu: DatabaseToolbarMenu, trigger: HTMLElement, modality: "pointer" | "keyboard"): void;
  /**
   * The row is too narrow for the filter, sort, automations and search: the
   * full page and settings alone (a 307px row beside an open sidebar keeps
   * "⤢ ⚙ 새로 만들기").
   */
  narrow?: boolean;
  /** Narrower still, settings alone: the full page goes too. */
  cramped?: boolean;
  /**
   * Whether the viewer folded the tools away ("최소화하기"): pointing at a row
   * with its tools shows "»" before them, which leaves "«" ("펼치기", while
   * pointed at) and settings — New too goes. Without it the row has no "»".
   */
  minimized?: boolean;
  onMinimizedChange?(minimized: boolean): void;
  /**
   * Where a view's own controls go (a date view's "날짜 없음(N)", a map's "위치
   * 없음(N개)"): after "»" and before the filter, put away with the tools
   * while they are folded (calendar and timeline), and while the row is
   * too narrow for them (a 399px timeline row keeping "⤢ ⚙ 새로 만들기").
   */
  viewControlsSlotRef?(element: HTMLElement | null): void;
  /**
   * A form view keeps its settings alone; on a touch screen, where its
   * builder edits nothing, no settings — a phone's row keeps its search and
   * "필터 및 정렬" instead, a tablet's its automations.
   */
  form?: boolean;
  /** The tools the kind of view keeps, all unless said otherwise. */
  viewTools?: { filter?: boolean; sort?: boolean; automations?: boolean; search?: boolean; settings?: boolean; openFullPage?: boolean };
  /**
   * A phone's row: search, one "필터 및 정렬", then settings, however narrow
   * the row.
   */
  phone?: boolean;
  /** A touch screen's, a phone's or a tablet's: its tools are 20px icons in 32px buttons. */
  touch?: boolean;
  /** The database has automations to show (People's are its own, PeopleDatabaseView). */
  automations?: boolean;
  /** It has one or more, on or off: "⚡" is blue. */
  automated?: boolean;
  /** The database's page and source, to read whether it shows from the trash: "⚡" is dim there, saying why. */
  trashCheck?: Parameters<typeof useDatabaseInTrash>[0];
};

function MenuButton({
  active,
  applied,
  unsaved,
  icon,
  label,
  tip = label,
  menu,
  openMenu,
  onToggleMenu,
  refused,
}: {
  active?: boolean;
  /** On a phone, filters or sorts apply: the icon blue, with an orange dot while they are the viewer's own. */
  applied?: boolean;
  unsaved?: boolean;
  icon: React.ReactNode;
  label: string;
  /** Its name in the tip above it, without the count its label carries: "필터". */
  tip?: string;
  menu: DatabaseToolbarMenu;
  openMenu: DatabaseToolbarMenu | null;
  onToggleMenu: ControlsProps["onToggleMenu"];
  /**
   * Why it can't open, said on it: dim to 0.4 with the default pointer, its
   * press doing nothing, as "⚡" on a database in the trash.
   */
  refused?: string;
}) {
  return (
    <button
      type="button"
      className={`${styles.toolbarBtn} ${styles.iconToolbarBtn}`}
      data-active={!refused && (active || openMenu === menu) ? "true" : undefined}
      data-applied={applied ? "true" : undefined}
      data-database-toolbar-menu={menu}
      aria-label={refused ?? label}
      aria-haspopup={refused ? undefined : "dialog"}
      aria-expanded={refused ? undefined : openMenu === menu}
      aria-disabled={refused ? "true" : undefined}
      style={refused ? { opacity: 0.4, cursor: "default", background: "transparent", color: "var(--text-secondary)" } : undefined}
      data-icon-tip={refused ?? tip}
      data-tip-side="top"
      onClick={(event) => refused ? undefined : onToggleMenu(
        menu,
        event.currentTarget,
        event.detail === 0 ? "keyboard" : "pointer",
      )}
    >
      {icon}
      {unsaved ? <span className={styles.toolbarUnsaved} aria-hidden="true" data-unsaved /> : null}
      <span className={styles.toolbarLabel}>{label}</span>
    </button>
  );
}

export function DatabaseToolbarControls({
  filterCount,
  filtersApplied = filterCount > 0,
  openMenu,
  readOnly,
  ownQuery,
  unsavedQuery = false,
  unsavedFilters = false,
  unsavedSorts = false,
  settingsWritable,
  readerSettings = false,
  search,
  searchOpen,
  searchRef,
  sortCount,
  onSearchChange,
  onSearchOpenChange,
  onToggleMenu,
  narrow = false,
  cramped = false,
  form = false,
  viewTools = {},
  phone = false,
  touch = false,
  automations = true,
  automated = false,
  trashCheck = {},
  minimized = false,
  onMinimizedChange,
  viewControlsSlotRef,
}: ControlsProps) {
  const labels = databaseViewLabels();
  const { t } = useTranslation("common");
  const automationsRefused = useDatabaseInTrash(trashCheck) ? t("databaseView:automationsInTrash") : undefined;
  const router = useRouter();
  // An inline database opens alone as a page from here.
  const fullPageHref = useDatabaseFullPageLink();
  // A locked inline database shows "잠금" before its buttons, and keeps its
  // automations and settings, whose screens then change only what the lock
  // allows.
  const lock = useDatabaseLock();
  // A database page's layout tab keeps filter, sort, search and new; its settings are the layout builder's.
  const tabMode = usePageLayoutTabMode(), pageTab = tabMode === "page";
  const settingsOpen = !pageTab && (!readOnly || Boolean(settingsWritable));
  const formOnly = !pageTab && form && !phone;
  // Where "»" folds them is DatabaseToolbar's to decide (onMinimizedChange): a row page's data tab folds as an inline database does.
  const minimizable = Boolean(onMinimizedChange) && !phone && !form;
  const folded = minimizable && minimized;
  const settingsOnly = (!pageTab && narrow && !phone) || formOnly || folded;
  // A narrow row page's data tab keeps "»" and "새로 만들기 ⌄" alone: its filter, sort and search go as an inline
  // database's do, but it has no full page or settings to keep, and "»" still shows in its tools' share.
  const toolsAway = settingsOnly || (pageTab && narrow && !phone);
  const queryable = !toolsAway && (!readOnly || ownQuery);
  const searchable = useContext(DatabaseSearchableContext);
  // A touch screen's tools draw 20px icons, a phone's three and a tablet's
  // row.
  const toolIcon = phone || touch ? "regular" : "small";
  // A phone's search, open, is the row's alone after the view's picker, its
  // name kept: "필터 및 정렬", settings and "+ ⌄" put away until it closes.
  const phoneSearching = phone && searchOpen;
  return (
    <>
      <div className={styles.dbToolbarGroup}>
        {/* Narrowed to its few tools, its lock alone (TopBarLock wordless); a line before it while the peek beside shows it. */}
        {lock?.locked && !lock.page && !lock.topBar && (<>
          {lock.peekedBeside ? <span className={styles.dbToolbarLockLine} aria-hidden="true" data-toolbar-lock-line /> : null}
          <TopBarLock unlockedForMe={lock.unlockedForMe} onLockAgain={lock.relock} markSize="regular" wordless={narrow && !phone}
            onUnlockForMe={lock.unlockForMe} onUnlockForEveryone={lock.unlockForEveryone} />
        </>)}
        {minimizable && !settingsOnly ? (
          <button type="button" className={`${styles.toolbarBtn} ${styles.iconToolbarBtn} ${styles.toolbarMinimize}`}
            aria-label={labels.minimizeToolbar} title={labels.minimizeToolbar} data-tip-side="top" data-toolbar-fold onClick={() => onMinimizedChange?.(true)}>
            <DoubleChevronRight size="small" aria-hidden="true" />
          </button>
        ) : null}
        <div ref={viewControlsSlotRef} className={styles.dbToolbarGroup} hidden={toolsAway || undefined}
          style={toolsAway ? { display: "none" } : undefined} data-view-controls-slot />
        {queryable && !phone && (
          <>
            {viewTools.filter !== false && <MenuButton applied={filtersApplied} unsaved={unsavedFilters} icon={<FilterIcon size={toolIcon} />}
              label={filterCount ? `${labels.filter} ${filterCount}` : labels.filter} tip={labels.filter}
              menu="filter" openMenu={openMenu} onToggleMenu={onToggleMenu} />}
            {viewTools.sort !== false && <MenuButton applied={sortCount > 0} unsaved={unsavedSorts} icon={<SortIcon size={toolIcon} />}
              label={sortCount ? `${labels.sort} ${sortCount}` : labels.sort} tip={labels.sort}
              menu="sort" openMenu={openMenu} onToggleMenu={onToggleMenu} />}
          </>
        )}
        {/* A reader sees the automations too, to read them. */}
        {/* A form's builder keeps them too, before "전체 페이지로 열기", till its row narrows under 480 as the other tools go. */}
        {(!settingsOnly || (formOnly && !folded && !narrow)) && !phone && !tabMode && automations && viewTools.automations !== false && (settingsOpen || readerSettings) && (
          <MenuButton applied={automated} icon={<LightningIcon size={toolIcon} />} label={labels.automations}
            menu="automations" openMenu={openMenu} onToggleMenu={onToggleMenu} refused={automationsRefused} />
        )}
      </div>
      <div className={styles.dbToolbarSpacer} />
      <div className={styles.dbToolbarGroup}>
        {/* The search: the magnifier stays as the box's head and puts the
            box away, the words still searching; the box is bare, 146px of 14px
            words, and a filled "x" clears and closes it once there are words. */}
        {(toolsAway && !search) || viewTools.search === false ? null : (
          <span className={`${styles.dbSearch} ${phoneSearching ? phoneSearchStyles.search : ""}`}>
            {/* Its field is drawn and focused within the press, so a phone's keyboard comes up with it: iOS Safari raises
                the keyboard only for a focus inside the gesture, not one a frame later. */}
            <button type="button" className={`${styles.toolbarBtn} ${styles.iconToolbarBtn} ${inertStyles.inert}`} disabled={!searchable}
              aria-label={t("actions.search")} aria-expanded={searchOpen} data-icon-tip={t("actions.search")} data-tip-side="top" onClick={() => {
                if (searchOpen) { onSearchOpenChange(false); return; }
                flushSync(() => onSearchOpenChange(true));
                searchRef.current?.focus({ preventScroll: true });
              }}>
              <Search size={toolIcon} /><span className={styles.toolbarLabel}>{t("actions.search")}</span>
            </button>
            {searchOpen ? (
              <span className={styles.dbSearchBox}>
                <input
                  ref={searchRef}
                  data-view-search-field
                  value={search}
                  aria-label={labels.searchDatabaseRows}
                  // A phone's box is the phone app's: its words without the trailing "…".
                  placeholder={phone ? t("databaseView:viewSearchPhone") : labels.searchPlaceholder}
                  onChange={(event) => onSearchChange(event.currentTarget.value)}
                  // Escape clears the words and puts the box away, every row
                  // back and the focus on the page.
                  onKeyDown={(event) => {
                    if (!fieldEscape(event)) return;
                    event.preventDefault();
                    event.stopPropagation();
                    onSearchChange("");
                    onSearchOpenChange(false);
                  }}
                />
                {/* The shared "입력 값 지우기": it empties the search and puts
                    the box away, as Escape does. */}
                <SearchClearButton value={search} onClear={() => {
                  onSearchChange("");
                  onSearchOpenChange(false);
                }} />
              </span>
            ) : null}
          </span>
        )}
        {/* Named for what its sheet holds: "필터" where the view doesn't sort, "필터 및 정렬" where it does. */}
        {queryable && phone && !phoneSearching && viewTools.filter !== false ? (
          <MenuButton applied={filtersApplied || sortCount > 0} unsaved={unsavedQuery} icon={<FilterIcon size={toolIcon} />}
            label={viewTools.sort === false ? labels.filter : labels.filterAndSort}
            menu="filter" openMenu={openMenu} onToggleMenu={onToggleMenu} />
        ) : null}
        {fullPageHref && !folded && !phone && !cramped && viewTools.openFullPage !== false ? (
          <a className={`${styles.toolbarBtn} ${styles.iconToolbarBtn}`} href={fullPageHref}
            aria-label={labels.openAsFullPage} title={labels.openAsFullPage} data-tip-side="top" data-database-open-full-page
            onClick={(event) => {
              if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return;
              event.preventDefault();
              router.push(fullPageHref);
            }}>
            <ExpandDiagonalIcon size={toolIcon} aria-hidden="true" />
          </a>
        ) : null}
        {folded ? (
          <button type="button" className={`${styles.toolbarBtn} ${styles.iconToolbarBtn} ${styles.toolbarMinimize}`}
            aria-label={labels.expandToolbar} title={labels.expandToolbar} data-tip-side="top" data-toolbar-unfold onClick={() => onMinimizedChange?.(false)}>
            <DoubleChevronLeft size="small" aria-hidden="true" />
          </button>
        ) : null}
        {!pageTab && !phoneSearching && !((phone || touch) && form) && viewTools.settings !== false && (settingsOpen || readerSettings) && (
          // A layout builder's tab opens them from its pill (PageLayoutCanvas), the button unseen.
          <button type="button" className={`${styles.toolbarBtn} ${styles.iconToolbarBtn}`} hidden={tabMode === "builder" || undefined}
            style={tabMode === "builder" ? { display: "none" } : undefined}
            aria-label={labels.settings} aria-haspopup="dialog" aria-expanded={openMenu === "view"} data-icon-tip={labels.settings} data-tip-side="top"
            // Shaded while its panel shows, its "새 보기" too.
            data-active={openMenu === "view" || openMenu === "newView" ? "true" : undefined}
            data-database-settings-trigger onClick={(event) => onToggleMenu(
              "view", event.currentTarget, event.detail === 0 ? "keyboard" : "pointer",
            )}>
            <SlidersIcon size={toolIcon} /><span className={styles.toolbarLabel}>{labels.settings}</span>
          </button>
        )}
      </div>
    </>
  );
}
