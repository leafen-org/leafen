import { PageIconGlyph, type PageIconSource } from "@/components/page/PageIcon";
import { pagesByIdOf } from "@/lib/pageIndex";
"use client";

import { useContext, useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import { ArrowUpRightIcon, CheckIcon, ChevronDown, DatabaseCylinderIcon, DotsHorizontal } from "@/icons/leafen";
import { WarningFillIcon } from "@/icons/leafen/automationIcons";
import { CellMenuPortal } from "@/components/database/PropertyCellMenu";
import { useProductPages } from "@/components/product/productPagesContext";
import { databaseSourcePlace } from "@/lib/pagePath";
import { PlaceLine } from "../PlaceLine";
import { usePageNames } from "@/lib/pageNames";
import type { RelationDatabaseOption } from "@/lib/relationPropertyCreationModel";
import type { Page } from "@/lib/types";
import { EXISTING_COUNTED } from "@/components/database/linkableSources";
import type { AutomationTargets } from "./automationTargetDatabases";
import styles from "./automationActionEditor.module.css";
import chipStyles from "./automationHeadChip.module.css";
import menuStyles from "./automationTargetMenu.module.css";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { useLitLineScroll } from "@/lib/menuKeyScroll";
import { PhoneSheetMenu, PhoneSheetRow, phoneSheetStyles as sheetStyles } from "../shell/PhoneSheet";
import { AutomationPhoneSheets } from "./AutomationActionMenus";
import { PhoneSheetSearch } from "@/components/shell/PhoneSheetSearch";
import type { DatabaseSourceTitle } from "@/components/editor/databaseTitles";
import { AutomationAddedPageOptions, AutomationAddedPageWords, addedPagesShown, useAutomationDatabaseTitle } from "./AutomationAddedPageChoices";
import { AutomationStepMark } from "./AutomationStepMark";
import { AutomationTargetSearch } from "./AutomationTargetSearch";
import type { AutomationAddedPage } from "./automationStepResults";

// Five, or a
// search's first twenty, then "⋯ N개 더 보기" naming the twenty more a press
// shows, or the fewer left.
const SHOWN_AT_FIRST = 5, SEARCH_SHOWN_AT_FIRST = 20, SHOWN_MORE = 20;
const SEARCH_DELAY = 150;
// Its side is chosen by the height its list has as it opens, while its sources are read (about 290), not
// by the rows shown before the search answers: those fit under a chip low in the window, and the list then grew there
// cut to one row, or turned over as its pointer came.
const SIDE_BY = 290;

type Option = { id: string; title: string; pageId?: string; sourceTitles?: DatabaseSourceTitle[]; databaseTitle?: string; icon?: PageIconSource };

/** Whether a source shows an icon of its own: an emoji, a picture or a built-in icon given to its database. */
const ownIcon = (option: Option) => Boolean(option.icon?.icon) && option.icon?.iconType !== "none";

const named = (needle: string) => (option: { title: string }) => !needle || option.title.toLowerCase().includes(needle);

/**
 * A search's answer laid over the rows already shown for the words typed: those it holds again keep their
 * places, the rest of it coming after them, so an answer landing as a row is pressed moves no row from under
 * the pointer.
 */
function keepingPlaces(shown: readonly RelationDatabaseOption[], answer: readonly RelationDatabaseOption[]) {
  const answered = new Map(answer.map((option) => [option.id, option]));
  const kept = shown.flatMap((option) => answered.get(option.id) ?? []);
  const keptIds = new Set(kept.map(({ id }) => id));
  return [...kept, ...answer.filter(({ id }) => !keptIds.has(id))];
}

/**
 * Where an action adds or edits pages: a search of the
 * workspace's databases, each under the path of the page holding it, the
 * first five shown, twenty more a press, from
 * the hundred read at once (EXISTING_COUNTED) or all a search finds.
 */
export function AutomationTargetDatabasePicker({ number, value, warnEmpty = false, invalidTip, databases, targets, search, onChange, thisPage, steps }: {
  number: number;
  /** Whether no choice yet is shown as a warning: on an action saved so. */
  warnEmpty?: boolean;
  /**
   * What the chip says while a data source chosen is gone. A red card's head
   * tips its lack itself, over this chip too (AutomationActionCard's problemTip).
   */
  invalidTip?: string;
  value: string;
  databases: readonly Page[];
  targets: AutomationTargets;
  search?: (query: string, signal: AbortSignal, upTo?: number) => Promise<RelationDatabaseOption[]>;
  onChange: (databaseId: string) => void;
  /**
   * A button's edit may aim at its own row: above the data sources, "이 페이지";
   * an automation's archive at the page that set it off, labelled "페이지 실행".
   */
  thisPage?: { chosen: boolean; onPick(): void; label?: string };
  /** An edit may aim at the page an earlier step adds, "❶ 페이지 추가됨", listed with "이 페이지" (automationStepResults.ts). */
  steps?: { pages: readonly AutomationAddedPage[]; chosen?: AutomationAddedPage; onPick(page: AutomationAddedPage): void };
}) {
  const pageNames = usePageNames();
  const { t } = useTranslation("databaseView");
  const pages = useProductPages()?.pages;
  const button = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  // The last answer and the words it answered: until the answer to the words now typed comes, its rows
  // that don't name them are left out at once.
  const [found, setFound] = useState<RelationDatabaseOption[]>([]);
  const [foundFor, setFoundFor] = useState("");
  const [searched, setSearched] = useState(false);
  const [shownCount, setShownCount] = useState(SHOWN_AT_FIRST);
  useEffect(() => {
    if (!open || !search) return;
    const controller = new AbortController();
    const words = query.trim(), needle = words.toLowerCase();
    const timer = window.setTimeout(() => {
      search(words, controller.signal, EXISTING_COUNTED).then(
        result => { if (!controller.signal.aborted) {
          setFound(before => keepingPlaces(before.filter(named(needle)), result)); setFoundFor(needle); setSearched(true);
        } },
        () => { if (!controller.signal.aborted) { setFound([]); setFoundFor(needle); setSearched(true); } },
      );
    }, SEARCH_DELAY);
    return () => { controller.abort(); window.clearTimeout(timer); };
  }, [open, query, search]);
  const pagesById = pagesByIdOf(pages ?? []);
  const thisPageLabel = thisPage?.label ?? t("openTargetThisPage");
  const options = useMemo(() => {
    const needle = query.trim().toLowerCase();
    const answered = foundFor === needle ? found : found.filter(named(needle));
    const seen = new Set<string>();
    const local: Option[] = databases.filter(database => !needle || database.title.toLowerCase().includes(needle))
      // A database here shows its path too: the page holding it.
      .map(database => { const twin = answered.find(item => item.id === database.id);
        return { id: database.id, title: database.title,
          pageId: twin?.pageId ?? (pagesById[database.id] ? database.id : database.parentId ?? undefined),
          sourceTitles: twin?.sourceTitles, databaseTitle: twin?.databaseTitle,
          icon: { icon: database.icon ?? "", iconType: database.iconType } }; });
    return [...local, ...answered].filter(option => !seen.has(option.id) && Boolean(seen.add(option.id)));
  }, [databases, found, foundFor, pagesById, query]);
  const local = databases.find(database => database.id === value);
  const target = targets[value];
  const databaseTitle = useAutomationDatabaseTitle(databases, targets);
  const fromRun = (words: string) => (thisPage && (!words.trim() || thisPageLabel.toLowerCase().includes(words.trim().toLowerCase())))
    || addedPagesShown(steps?.pages ?? [], words, t("messageNames.addedPage"));
  const own = thisPage?.chosen || Boolean(steps?.chosen);
  // One the server says isn't theirs to change, though the page shows it: a relation reaches it and they read it.
  const unavailable = !own && Boolean(value) && target === null;
  const label = thisPage?.chosen ? thisPageLabel : !value ? t("chooseDataSource")
    : unavailable ? t("automationTargetUnavailable")
      : local ? pageNames.title({ title: local.title, kind: "database" })
        : target ? pageNames.title({ title: target.title, kind: "database" }) : "…";
  const invalid = (warnEmpty && !value) || unavailable;
  const close = () => { setOpen(false); setQuery(""); setShownCount(SHOWN_AT_FIRST); setSearched(false); setFound([]); setFoundFor(""); setLit(0); };
  // "없음" waits for the answer to the words typed now, which may find more than the names already shown.
  const answeredNow = searched && foundFor === query.trim().toLowerCase();
  const shown = options.slice(0, shownCount);
  const phone = useContext(AutomationPhoneSheets);
  const typed = (words: string) => { setQuery(words); setShownCount(words.trim() ? SEARCH_SHOWN_AT_FIRST : SHOWN_AT_FIRST); setLit(0); };
  // One row is lit: the first as it opens and as the
  // search changes, then the one the pointer or ↑↓ is on; Enter picks it, the search keeping the focus.
  const [lit, setLit] = useState(0);
  const thisPageShown = Boolean(thisPage) && (!query.trim() || thisPageLabel.toLowerCase().includes(query.trim().toLowerCase()));
  const stepPagesShown = steps && addedPagesShown(steps.pages, query, t("messageNames.addedPage")) ? steps.pages : [];
  const rows: { key: string; pick(): void }[] = [
    ...(thisPageShown && thisPage ? [{ key: "this-page", pick: () => { thisPage.onPick(); close(); } }] : []),
    ...stepPagesShown.map(page => ({ key: `step:${page.actionId}`, pick: () => { steps!.onPick(page); close(); } })),
    ...shown.map(option => ({ key: `source:${option.id}`, pick: () => { onChange(option.id); close(); } })),
    ...(options.length > shownCount ? [{ key: "more", pick: () => setShownCount(count => count + SHOWN_MORE) }] : []),
  ];
  const litKey = rows[Math.min(lit, rows.length - 1)]?.key;
  const menuRef = useRef<HTMLDivElement>(null);
  useLitLineScroll(menuRef, litKey);
  const light = (key: string) => () => { if (key === litKey) return; const at = rows.findIndex(row => row.key === key); if (at >= 0) setLit(at); };
  const keys = (event: KeyboardEvent<HTMLDivElement>) => {
    if (!rows.length || imeComposing(event)) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const at = Math.min(lit, rows.length - 1), next = event.key === "ArrowDown" ? at + 1 : at - 1;
      setLit((next + rows.length) % rows.length);
    } else if (fieldEnter(event)) {
      event.preventDefault();
      rows[Math.min(lit, rows.length - 1)]?.pick();
    }
  };
  // A source's mark: its own icon, 16px on the desktop's list and 24 on a phone's. On the desktop one with no icon
  // of its own is a database's cylinder filling the row's 20px box, in the icons' second grey (targetMark).
  const markOf = (option: Option, onPhone = false) => onPhone
    ? "icon" in option && option.icon
      ? <PageIconGlyph page={option.icon} size={24} emojiBox={24} box={24} fallback="database" />
      : <DatabaseCylinderIcon size="large" aria-hidden="true" />
    : ownIcon(option)
      ? <PageIconGlyph page={option.icon!} size={16} emojiBox={18} fallback="database" />
      : <DatabaseCylinderIcon size="regular" aria-hidden="true" />;
  return <>
    <button ref={button} type="button" className={`${styles.targetButton} ${chipStyles.chip}`} aria-label={t("targetDatabaseForAction", { number })}
      aria-haspopup="dialog" aria-expanded={open} aria-invalid={invalid} data-icon-tip={unavailable ? invalidTip : undefined}
      data-unset={!value && !own && !invalid ? true : undefined}
      onClick={() => open ? close() : setOpen(true)}>
      {invalid ? <WarningFillIcon size="tiny" aria-hidden="true" /> : null}{thisPage?.chosen ? <ArrowUpRightIcon size="small" aria-hidden="true" /> : null}
      {steps?.chosen ? <AutomationAddedPageWords step={steps.chosen.step} /> : <span>{label}</span>}<ChevronDown size="tiny" aria-hidden="true" />
    </button>
    {/* On a phone a list rising from the screen's foot, its search first with no keyboard up, a row per source with
        its 24px mark and the page holding it in the third grey under its name, then "⋯ N개 더 보기" with its 22px ⋯.
        */}
    {open && phone ? <PhoneSheetMenu label={t("targetDatabaseForAction", { number })} marks="pages" onClose={close}>
      <PhoneSheetSearch autoFocus={fieldFocusOnOpen()} aria-label={t("searchDataSources")} placeholder={t("searchDataSources")}
        value={query} onValueChange={typed} />
      {thisPage && (!query.trim() || thisPageLabel.toLowerCase().includes(query.trim().toLowerCase())) ? <PhoneSheetRow
        icon={<ArrowUpRightIcon size="wide" aria-hidden="true" />} label={thisPageLabel} more={false} value={thisPage.chosen ? <CheckIcon size="small" /> : undefined}
        onPress={() => { close(); thisPage.onPick(); }} data={{ "data-automation-target-this-page": "" }} /> : null}
      {addedPagesShown(steps?.pages ?? [], query, t("messageNames.addedPage")) ? steps!.pages.map(page => <PhoneSheetRow key={page.actionId}
        icon={<AutomationStepMark step={page.step} />} label={t("messageNames.addedPage")} more={false}
        description={<span className={menuStyles.phonePath}>{t("addedPageInto", { database: databaseTitle(page.databaseId) })}</span>}
        value={steps!.chosen?.actionId === page.actionId ? <CheckIcon size="small" /> : undefined}
        onPress={() => { close(); steps!.onPick(page); }} data={{ "data-automation-added-page": String(page.step) }} />) : null}
      {shown.map(option => {
        const path = databaseSourcePlace(option.pageId, pagesById, option.sourceTitles, option.databaseTitle);
        return <PhoneSheetRow key={option.id} icon={markOf(option, true)} label={pageNames.title({ title: option.title, kind: "database" })} more={false}
          description={path?.length ? <span className={menuStyles.phonePath}><PlaceLine place={path} /></span> : undefined}
          value={!own && option.id === value ? <CheckIcon size="small" /> : undefined}
          onPress={() => { close(); onChange(option.id); }} data={{ "data-automation-target-option": option.id }} />;
      })}
      {!options.length && (answeredNow || !search) ? <p className={sheetStyles.groupLabel}>{t("noDataSourcesFound")}</p> : null}
      {options.length > shownCount ? <PhoneSheetRow muted icon={<DotsHorizontal size="wide" />} more={false}
        label={t("showMoreDataSources", { count: Math.min(SHOWN_MORE, options.length - shownCount) })}
        onPress={() => setShownCount(count => count + SHOWN_MORE)} /> : null}
    </PhoneSheetMenu> : null}
    {/* 280 wide, centred on its chip and right on it, under it or over it where the room below is short of SIDE_BY. */}
    {open && !phone && <CellMenuPortal triggerRef={button} popoverRef={menuRef} ariaLabel={t("targetDatabaseForAction", { number })}
      className={`${menuStyles.targetMenu} ${menuStyles.litRows}`} width={280} align="center" gap={0} sideBy={SIDE_BY} onClose={close} onKeyDown={keys}>
      <AutomationTargetSearch label={t("searchDataSources")} value={query} onValue={typed} />
      {fromRun(query) ? <div className={menuStyles.targetSection}>{t("openTargetFromAutomation")}</div> : null}
      {thisPage && thisPageShown ? <>
        <button type="button" role="option" aria-selected={thisPage.chosen} className={menuStyles.targetOption}
          data-lit={litKey === "this-page" || undefined} onPointerMove={light("this-page")}
          onClick={() => { thisPage.onPick(); close(); }} data-automation-target-this-page>
          <span className={menuStyles.targetMark}><ArrowUpRightIcon size="small" aria-hidden="true" /></span><span><span className={menuStyles.targetTitle}>{thisPageLabel}</span></span>
          {thisPage.chosen ? <CheckIcon size="small" aria-hidden="true" /> : null}
        </button>
      </> : null}
      {steps ? <AutomationAddedPageOptions pages={steps.pages} query={query} chosen={steps.chosen?.actionId} databaseTitle={databaseTitle} check
        lit={litKey?.startsWith("step:") ? litKey.slice(5) : undefined} onLight={(page) => light(`step:${page.actionId}`)()}
        onPick={page => { steps.onPick(page); close(); }} /> : null}
      <div className={menuStyles.targetSection}>{t("dataSourcesSection")}</div>
      <div role="listbox" aria-label={t("dataSourcesSection")}>
        {shown.map(option => {
          const path = databaseSourcePlace(option.pageId, pagesById, option.sourceTitles, option.databaseTitle);
          return <button key={option.id} type="button" role="option" aria-selected={!own && option.id === value}
            data-lit={litKey === `source:${option.id}` || undefined} onPointerMove={light(`source:${option.id}`)}
            className={menuStyles.targetOption} onClick={() => { onChange(option.id); close(); }}>
            {/* Each by its own icon. */}
            <span className={menuStyles.targetMark} data-faint-mark={!ownIcon(option) || undefined}>{markOf(option)}</span>
            <span>
              <span className={menuStyles.targetTitle}>{pageNames.title({ title: option.title, kind: "database" })}</span>
              {path?.length ? <span className={menuStyles.targetPath}><PlaceLine place={path} /></span> : null}
            </span>
            {!own && option.id === value ? <CheckIcon size="small" aria-hidden="true" /> : null}
          </button>;
        })}
        {!options.length && (answeredNow || !search) ? <p className={menuStyles.targetEmpty}>{t("noDataSourcesFound")}</p> : null}
      </div>
      {options.length > shownCount ? <button type="button" className={menuStyles.targetMore}
        data-lit={litKey === "more" || undefined} onPointerMove={light("more")}
        onClick={() => setShownCount(count => count + SHOWN_MORE)}><span className={menuStyles.targetMark} data-faint-mark>
          <DotsHorizontal size="regular" aria-hidden="true" /></span>{t("showMoreDataSources", { count: Math.min(SHOWN_MORE, options.length - shownCount) })}</button> : null}
    </CellMenuPortal>}
  </>;
}
