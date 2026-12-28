"use client";
import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { ArrowUpRightIcon, CheckIcon, DotsHorizontal, FileText, GlobeIcon } from "@/icons/leafen";
import { useHoverTip } from "@/components/IconTipButton";
import { CellMenuPortal } from "@/components/database/PropertyCellMenu";
import type { RowPageMentionCandidate } from "@/components/editor/blockPickerModel";
import { useLibraryPages, usePageVisitsNow } from "@/components/library/useLibraryData";
import { PageIconGlyph } from "@/components/page/PageIcon";
import { PageTitleText } from "@/components/page/TitleWithCustomEmoji";
import { usePageNames } from "@/lib/pageNames";
import type { Place } from "@/lib/pagePath";
import { usePagePathsAbove, usePathsAboveShown } from "@/lib/usePagePathsAbove";
import type { AutomationAction } from "@/lib/types";
import type { Page, Session } from "@/types";
import { PlaceLine } from "../PlaceLine";
import { AutomationAddedPageOptions, addedPagesShown } from "./AutomationAddedPageChoices";
import { AutomationTargetSearch } from "./AutomationTargetSearch";
import type { AutomationAddedPage } from "./automationStepResults";
import {
  OPEN_TARGETS_AT_FIRST, OPEN_TARGETS_MORE, openTargetPlace, openTargetsShown, orderOpenTargetChoices, searchedRowChoice, visitedRowChoice, visitTimes,
  type OpenTargetChoice,
} from "./automationOpenTargetChoices";
import menuStyles from "./automationTargetMenu.module.css";
import { ownWords } from "@/lib/textDirection";
import { useEnterOnceFound } from "@/lib/enterOnceFound";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { useLitLineScroll } from "@/lib/menuKeyScroll";
import { nameHoldsSearch } from "@/lib/pageSearchRank";

/**
 * Whether the step at this place may open a link: the first alone. A later one saved so before still runs as it was.
 */
const opensLink = (number: number) => number === 1;

/** As many database rows as a search asks for: what twenty shown and twenty more may hold. */
const ROWS_SEARCHED = OPEN_TARGETS_MORE * 2;

/**
 * The open list of "페이지, 양식 또는 URL 열기" (AutomationOpenTargetPicker),
 * drawn while it is open: a field to search or, on a first step, paste a link
 * into, a link pasted offered first — faded on a later step (opensLink) —
 * "이 페이지" where the action has one, the pages under "페이지" and the forms under "폼" — the pages earlier
 * steps add with "이 페이지" (AutomationAddedPageOptions). The pages are the
 * reader's, the databases their bodies hold and database rows — those a search finds, those
 * visited lately with nothing typed — in one order (orderOpenTargetChoices),
 * five shown with nothing typed and twenty for a search, then twenty more a
 * press of "N개 더 보기". The forms are those the reader opened lately with
 * nothing typed, five shown and twenty more a press of their own "N개 더 보기",
 * and those found for the words typed.
 */
export function AutomationOpenTargetList({
  session, workspaceId, triggerRef, number, label, listed, pagesById, query, onQuery, url, thisPage, added, databaseTitle, forms, action, id,
  onChoose, onClose,
}: {
  session: Session;
  workspaceId: string;
  triggerRef: RefObject<HTMLButtonElement | null>;
  number: number;
  label: string;
  /** The reader's pages and the databases they hold, out of the trash, in their list's order. */
  listed: readonly Page[];
  pagesById: Readonly<Record<string, Page>>;
  query: string;
  onQuery(query: string): void;
  url: string;
  /** "이 페이지", where the action's database has one and the search finds it. */
  thisPage: string;
  /** The pages the steps before this one add, the one it opens if it opens one, and a database's name. */
  added: { pages: readonly AutomationAddedPage[]; chosen?: string; onPick(page: AutomationAddedPage): void };
  databaseTitle(databaseId: string): string;
  forms: ReadonlyArray<{ viewId: string; name: string; databaseId: string; where: Place }>;
  action: AutomationAction;
  /** The ID the action chosen keeps. */
  id: string;
  /** A choice made, with the row's page where a row is chosen. */
  onChoose(next: AutomationAction, rowPage?: Page): void;
  onClose(): void;
}) {
  const { t } = useTranslation("databaseView");
  const pageNames = usePageNames();
  const linkOpens = opensLink(number);
  const searchWords = t(linkOpens ? "searchOrPasteLink" : "searchOpenTarget");
  const linkTip = useHoverTip();
  const needle = query.trim().toLowerCase();
  const [more, setMore] = useState({ query: needle, presses: 0 });
  const presses = more.query === needle ? more.presses : 0;
  const visits = usePageVisitsNow(session, workspaceId);
  const visitedAt = useMemo(() => visitTimes(visits), [visits]);
  // The rows a search finds, as the "@" menu finds them, read a moment after the typing stops.
  const [searched, setSearched] = useState<{ query: string; rows: RowPageMentionCandidate[] }>({ query: "", rows: [] });
  useEffect(() => {
    if (!needle) return undefined;
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      api.searchRowPageMentions(session, workspaceId, query.trim(), { signal: controller.signal, limit: ROWS_SEARCHED })
        .then((result) => { if (!controller.signal.aborted) setSearched({ query: needle, rows: result.items }); },
          () => { if (!controller.signal.aborted) setSearched({ query: needle, rows: [] }); });
    }, 150);
    return () => { controller.abort(); window.clearTimeout(timer); };
  }, [needle, query, session, workspaceId]);
  const listedIds = useMemo(() => new Set(listed.map((page) => page.id)), [listed]);
  // With nothing typed, the rows among the pages last visited that could be shown, read for their names.
  const visitedOthers = useMemo(() => needle ? [] : [...new Set(visits.map((visit) => visit.pageId))]
    .slice(0, OPEN_TARGETS_AT_FIRST.empty + presses * OPEN_TARGETS_MORE)
    .filter((id) => !pagesById[id] && !listedIds.has(id)), [listedIds, needle, pagesById, presses, visits]);
  const { pages: visitedRead } = useLibraryPages(session, workspaceId, visitedOthers);
  const choices = useMemo(() => {
    const title = (page: Page) => pageNames.title(page);
    const rows = needle
      ? (searched.query === needle ? searched.rows : []).filter((row) => !pagesById[row.rowId] && !listedIds.has(row.rowId))
        .map((row) => searchedRowChoice(row, workspaceId, title))
      : visitedOthers.map((id) => visitedRead.get(id)).map((detail) => detail ? visitedRowChoice(detail, workspaceId, title) : null);
    const all: OpenTargetChoice[] = [...listed.map((page) => ({ page, title: title(page) })), ...rows.filter((row): row is OpenTargetChoice => Boolean(row))];
    return orderOpenTargetChoices(all, needle, visitedAt);
  }, [listed, listedIds, needle, pageNames, pagesById, searched, visitedAt, visitedOthers, visitedRead, workspaceId]);
  const { shown: count, more: moreCount } = openTargetsShown(choices.length, Boolean(needle), presses);
  const shown = choices.slice(0, count);
  // The forms opened lately go five at first, as the pages visited do; those found for words all at once.
  const [formMore, setFormMore] = useState({ query: needle, presses: 0 });
  const formPresses = formMore.query === needle ? formMore.presses : 0;
  const formsShown = needle ? { shown: forms.length, more: 0 } : openTargetsShown(forms.length, false, formPresses);
  const listedForms = forms.slice(0, formsShown.shown);
  const moreForms = () => setFormMore({ query: needle, presses: formPresses + 1 });
  usePathsAboveShown(shown.filter((choice) => !choice.row).map((choice) => choice.page), pagesById);
  // A row's path names its database's source, as the server reads it (databasePagePlace).
  usePagePathsAbove(shown.filter((choice) => choice.row).map((choice) => ({ id: choice.page.id, workspaceId })));
  // One row is lit: the first as it opens and as the search changes, then the one the pointer or ↑↓ is on; Enter
  // picks it, the search keeping the focus. A link a later step can't open is passed over.
  const addedShown = addedPagesShown(added.pages, query, t("messageNames.addedPage")) ? added.pages : [];
  const rows: { key: string; name?: string; pick(): void }[] = [
    ...(url && linkOpens ? [{ key: "url", pick: () => onChoose({ id, type: "open_url", url }) }] : []),
    ...(thisPage ? [{ key: "this-page", pick: () => onChoose({ id, type: "open_page", pageId: "", target: "trigger_page" }) }] : []),
    ...addedShown.map((page) => ({ key: `step:${page.actionId}`, pick: () => added.onPick(page) })),
    ...shown.map((choice) => ({ key: `page:${choice.page.id}`, name: choice.title,
      pick: () => onChoose({ id, type: "open_page", pageId: choice.page.id }, choice.row ? choice.page : undefined) })),
    ...(moreCount > 0 ? [{ key: "more", pick: () => setMore({ query: needle, presses: presses + 1 }) }] : []),
    ...listedForms.map((form) => ({ key: `form:${form.viewId}`, pick: () => onChoose({ id, type: "open_form", databaseId: form.databaseId, viewId: form.viewId }) })),
    ...(formsShown.more > 0 ? [{ key: "forms-more", pick: moreForms }] : []),
  ];
  const [litAt, setLitAt] = useState({ query: needle, at: 0 });
  const lit = litAt.query === needle ? Math.min(litAt.at, rows.length - 1) : 0;
  const litKey = rows[lit]?.key;
  const onceFound = useEnterOnceFound({ query: needle, lit: rows[lit] ?? null, litByList: litAt.query !== needle || litAt.at === 0, keyOf: (row) => row.key,
    finding: { going: Boolean(needle) && searched.query !== needle, answers: (row) => row.name === undefined || nameHoldsSearch(row.name, needle) },
    pick: () => rows[lit]?.pick() });
  const menuRef = useRef<HTMLDivElement>(null);
  useLitLineScroll(menuRef, litKey);
  const light = (key: string) => () => { if (key === litKey) return; const at = rows.findIndex((row) => row.key === key); if (at >= 0) setLitAt({ query: needle, at }); };
  const keys = (event: KeyboardEvent<HTMLDivElement>) => {
    if (imeComposing(event)) return;
    if (fieldEnter(event) && onceFound.waits()) { event.preventDefault(); return; }
    if (!rows.length) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const next = event.key === "ArrowDown" ? lit + 1 : lit - 1;
      setLitAt({ query: needle, at: (next + rows.length) % rows.length });
    } else if (fieldEnter(event)) {
      event.preventDefault();
      rows[lit]?.pick();
    }
  };
  const check = (chosen: boolean) => chosen ? <CheckIcon size="small" aria-hidden="true" /> : null;
  // A "더 보기" row's ⋯ stands where the rows' icons do, in the icons' second grey.
  const moreMark = <span className={menuStyles.targetMark} data-faint-mark><DotsHorizontal size="regular" aria-hidden="true" /></span>;
  return <CellMenuPortal triggerRef={triggerRef} popoverRef={menuRef} ariaLabel={label} className={`${menuStyles.targetMenu} ${menuStyles.litRows}`} width={280} rise
    onClose={onClose} onKeyDown={keys}>
    {/* Its search says a link may be pasted on a first step, a database's button's too, and only asks for words on a
        later one. */}
    <AutomationTargetSearch label={searchWords} value={query} onValue={onQuery} />
    <div role="listbox" aria-label={t("openTargetForAction", { number })}>
      {/* A typed address under "링크". Only a first step opens a link: on a
          later one the address is there faded, not to be chosen, its tip saying why (opensLink). */}
      {url ? <div className={menuStyles.targetSection}>{t("openTargetLinks")}</div> : null}
      {url ? <button type="button" role="option" aria-selected={linkOpens && action.type === "open_url" && action.url === url}
        aria-disabled={linkOpens ? undefined : true} className={menuStyles.targetOption} data-open-target-url data-lit={litKey === "url" || undefined}
        onClick={() => { if (linkOpens) onChoose({ id, type: "open_url", url }); }}
        onPointerMove={linkOpens ? light("url") : undefined}
        onPointerEnter={linkOpens ? undefined : (event) => linkTip.enter(event.currentTarget, t("openTargetLinkFirstStepOnly"))}
        onPointerLeave={linkOpens ? undefined : linkTip.leave}>
        <span className={menuStyles.targetMark}><GlobeIcon size="small" aria-hidden="true" /></span><span><span className={menuStyles.targetTitle}>{url}</span></span>
        {check(linkOpens && action.type === "open_url" && action.url === url)}
      </button> : null}
      {linkTip.tip}
      {/* What the automation itself has, first. */}
      {thisPage || addedPagesShown(added.pages, query, t("messageNames.addedPage")) ? <div className={menuStyles.targetSection}>{t("openTargetFromAutomation")}</div> : null}
      {thisPage ? <button type="button" role="option" aria-selected={action.type === "open_page" && action.target === "trigger_page"}
        className={menuStyles.targetOption} data-open-target-this-page data-lit={litKey === "this-page" || undefined} onPointerMove={light("this-page")}
        onClick={() => onChoose({ id, type: "open_page", pageId: "", target: "trigger_page" })}>
        <span className={menuStyles.targetMark}><ArrowUpRightIcon size="small" aria-hidden="true" /></span><span><span className={menuStyles.targetTitle}>{thisPage}</span></span>
        {check(action.type === "open_page" && action.target === "trigger_page")}
      </button> : null}
      <AutomationAddedPageOptions pages={added.pages} query={query} chosen={added.chosen} databaseTitle={databaseTitle} check
        lit={litKey?.startsWith("step:") ? litKey.slice(5) : undefined} onLight={(page) => light(`step:${page.actionId}`)()} onPick={added.onPick} />
      {shown.length ? <div className={menuStyles.targetSection}>{t("openTargetPages")}</div> : null}
      {shown.map((choice) => {
        const path = openTargetPlace(choice, pagesById);
        return <button key={choice.page.id} type="button" role="option" aria-selected={action.type === "open_page" && action.pageId === choice.page.id}
          className={menuStyles.targetOption} data-open-target-page={choice.page.id} {...(choice.row ? { "data-open-target-row": "" } : {})}
          data-lit={litKey === `page:${choice.page.id}` || undefined} onPointerMove={light(`page:${choice.page.id}`)}
          onClick={() => onChoose({ id, type: "open_page", pageId: choice.page.id }, choice.row ? choice.page : undefined)}>
          <span className={menuStyles.targetMark}><PageIconGlyph emojiBox={20} page={choice.page} size={16} /></span>
          <span>
            <span className={menuStyles.targetTitle}><PageTitleText page={choice.page} /></span>
            {path.length ? <span className={menuStyles.targetPath}><PlaceLine place={path} /></span> : null}
          </span>
          {check(action.type === "open_page" && action.target !== "trigger_page" && action.pageId === choice.page.id)}
        </button>;
      })}
      {moreCount > 0 ? <button type="button" className={menuStyles.targetMore} data-open-target-more data-lit={litKey === "more" || undefined}
        onPointerMove={light("more")} onClick={() => setMore({ query: needle, presses: presses + 1 })}>{moreMark}{t("showMoreDataSources", { count: moreCount })}</button> : null}
      {listedForms.length ? <div className={menuStyles.targetSection}>{t("openTargetForms")}</div> : null}
      {listedForms.map((form) => <button key={form.viewId} type="button" role="option"
        aria-selected={action.type === "open_form" && action.viewId === form.viewId} className={menuStyles.targetOption} data-open-target-form={form.viewId}
        data-lit={litKey === `form:${form.viewId}` || undefined} onPointerMove={light(`form:${form.viewId}`)}
        onClick={() => onChoose({ id, type: "open_form", databaseId: form.databaseId, viewId: form.viewId })}>
        {/* A form is a page to fill: its document's mark. */}
        <span className={menuStyles.targetMark}><FileText size="small" aria-hidden="true" /></span>
        <span>
          <span className={menuStyles.targetTitle} {...ownWords()}>{form.name}</span>
          {form.where.length ? <span className={menuStyles.targetPath}><PlaceLine place={form.where} /></span> : null}
        </span>
        {check(action.type === "open_form" && action.viewId === form.viewId)}
      </button>)}
      {formsShown.more > 0 ? <button type="button" className={menuStyles.targetMore} data-open-target-forms-more data-lit={litKey === "forms-more" || undefined}
        onPointerMove={light("forms-more")} onClick={moreForms}>{moreMark}{t("showMoreDataSources", { count: formsShown.more })}</button> : null}
      {!url && !thisPage && !addedPagesShown(added.pages, query, t("messageNames.addedPage")) && !shown.length && !forms.length ? <p className={menuStyles.targetEmpty}>{t("openTargetNone")}</p> : null}
    </div>
  </CellMenuPortal>;
}
