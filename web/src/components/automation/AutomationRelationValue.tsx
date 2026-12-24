import { memo, useCallback, useContext, useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { CheckIcon, RelationIcon, X, XCircleIcon } from "@/icons/leafen";
import { PageIcon } from "@/components/page/PageIcon";
import { PageNamedIcon, pageNamedTitle } from "@/components/page/PageNamed";
import { pageIconSource, usePageNames } from "@/lib/pageNames";
import type { AutomationAction, AutomationValueExpression, DbProperty, EditPropertyAutomationAction, Page } from "@/lib/types";
import type { AutomationEditorSurface } from "./automationActionModel";
import { AutomationAddedPageWords } from "./AutomationAddedPageChoices";
import type { AutomationVariableList } from "./automationFormulaNames";
import { AutomationSearchNone } from "./AutomationSearchNone";
import { AutomationStepMark } from "./AutomationStepMark";
import { AutomationStepsContext } from "./automationStepsContext";
import { ListedItems, ValueModeButton, automationLiteralInMode, automationValueModeOf } from "./AutomationPersonValue";
import { useAutomationRelationPages, useAutomationRelationPagesNamed } from "./automationRelationRows";
import { useRelationPagesFound, useRelationRowsInOrder } from "@/components/database/relationPageOrder";
import personStyles from "./AutomationPersonValue.module.css";
import styles from "./AutomationRelationValue.module.css";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { useLitLineScroll } from "@/lib/menuKeyScroll";
import { type PickerWindowLine, pickerWindowBox, pickerWindowLine, usePickerWindow } from "@/lib/usePickerWindow";

/**
 * What a relation value names on each run rather than by its ID: the page the run starts from, "페이지 실행", or
 * the page an earlier step adds, "❶ 페이지 추가됨", by that step's ID.
 */
export type AutomationRelationSource = { source: "trigger_page" } | { source: "added_page"; actionId: string };
/** A relation value's pages: one by its ID, or one named so. */
export type AutomationRelationItem = string | AutomationRelationSource;

const itemKey = (item: AutomationRelationItem) => typeof item === "string" ? `page:${item}`
  : item.source === "added_page" ? `source:${item.source}:${item.actionId}` : `source:${item.source}`;
/** The window's "페이지 실행" row, one item for every drawing so its row is drawn again only when it changes. */
const TRIGGER_PAGE: AutomationRelationSource = { source: "trigger_page" };

/** A relation value's pages as written, those named by what they are on each run among them, in the order picked. */
export function automationRelationItemsOf(value: AutomationValueExpression): AutomationRelationItem[] {
  if (value.kind !== "literal" || !Array.isArray(value.value)) return [];
  return value.value.flatMap((item): AutomationRelationItem[] => {
    if (typeof item === "string") return [item];
    const { source, actionId } = (item ?? {}) as { source?: unknown; actionId?: unknown };
    if (source === "trigger_page") return [{ source }];
    return source === "added_page" && typeof actionId === "string" ? [{ source, actionId }] : [];
  });
}

/**
 * Whether a relation value may name the page a run starts from: where a run has a page — a database's
 * automation or button — and the relation points to the database it is in.
 */
export function relationTakesTriggerPage(property: DbProperty, surface: AutomationEditorSurface | undefined) {
  const target = property.config?.relationDatabaseId ?? property.databaseId;
  return (surface === "event_automation" || surface === "database_button") && target === property.databaseId;
}

const relationTargetOf = (property: DbProperty) => property.config?.relationDatabaseId ?? property.databaseId;

/** The pages a relation's value names, found by their IDs (useAutomationRelationPagesNamed), and each one's name (pageNamedTitle). */
function useChosenPages(items: readonly AutomationRelationItem[], property: DbProperty) {
  const names = usePageNames();
  const ids = useMemo(() => items.filter((item): item is string => typeof item === "string"), [items]);
  const page = useAutomationRelationPagesNamed(relationTargetOf(property), ids);
  const name = useCallback((id: string) => pageNamedTitle(page(id), names), [names, page]);
  return { page, name };
}

/**
 * A relation value in a card's sentence: each page by its 18px icon 6 before its name in 500, the page
 * a run starts from in a blue tag with a 14px ↗ and the one an earlier step adds in one with that step's
 * place, "❶ 페이지 추가됨", gone with the step; in the order picked, with
 * the language's list words between them; `small` as a line's field shows
 * them, 14px icons in 12px words.
 */
export function RelationValueChips({ items, property, small = false }: {
  items: readonly AutomationRelationItem[]; property: DbProperty; small?: boolean;
}) {
  const { t } = useTranslation("databaseView");
  const chosen = useChosenPages(items, property);
  const steps = useContext(AutomationStepsContext);
  const chips: ReactNode[] = items.flatMap((item): ReactNode[] => {
    if (typeof item === "string") {
      return [<span key={itemKey(item)} className={styles.page} data-small={small || undefined} data-automation-relation-page={item}>
        <span className={styles.pageIcon} aria-hidden="true"><PageNamedIcon page={chosen.page(item)} size={small ? 14 : 18} box={small ? 16 : 20} /></span>
        <span className={styles.pageName}>{chosen.name(item)}</span></span>];
    }
    const step = item.source === "added_page" ? stepPlaceOf(steps?.actions, item.actionId) : null;
    return step === 0 ? [] : [<span key={itemKey(item)} className={step ? `${personStyles.source} ${styles.addedChip}` : personStyles.source}
      data-small={small || undefined} data-automation-relation-added={step ?? undefined}>
      {step ? <AutomationAddedPageWords step={step} /> : <><RelationIcon size="tiny" aria-hidden="true" />{t("messageNames.triggerPage")}</>}</span>];
  });
  if (small) return <span className={personStyles.smallChips}>{chips}</span>;
  return <ListedItems items={chips} />;
}

/** The place of the step of this ID among the steps, from 1; 0 for one that isn't there. */
function stepPlaceOf(actions: readonly AutomationAction[] | undefined, actionId: string) {
  return (actions?.findIndex((action) => action.id === actionId) ?? -1) + 1;
}

/**
 * A relation property's value: a field holding the pages picked — each by its 14px icon
 * and name in 12px 500 with "×", the page a run starts from in a blue tag,
 * "⊗" taking all back — and "하나 이상의 페이지 검색"; under it "다음으로
 * 교체… ⌄" ("추가…", "제거…", "토글…"); then "↗ 페이지 실행" where the run
 * has a page in the database related to, "❶ 페이지 추가됨" with "〈its database〉에" under it for each page an
 * earlier step adds there, and the related database's pages, each by its 18px icon, a picked one ticked at its end and kept in the list.
 * A row picks or takes back; Enter picks the lit one, Backspace takes back the
 * last. A page line's (`line`) has no mode.
 */
export function AutomationRelationValues({ action, property, surface, variables = [], line = false, onChange }: {
  action: EditPropertyAutomationAction; property: DbProperty; surface?: AutomationEditorSurface; line?: boolean;
  /** What the steps before this one give it: among them the pages they add (earlierAutomationVariables). */
  variables?: AutomationVariableList;
  onChange(action: AutomationAction): void;
}) {
  const { t } = useTranslation("databaseView");
  const names = usePageNames();
  const target = relationTargetOf(property);
  const read = useAutomationRelationPages(target);
  // In the relation picker's order, the last edited first, as its cell's picker lists them.
  const pages = useRelationRowsInOrder(read, read?.[0]?.workspaceId);
  const [query, setQuery] = useState("");
  const [lit, setLit] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  const items = useMemo(() => automationRelationItemsOf(action.value), [action.value]);
  const mode = automationValueModeOf(action.value);
  const latest = useRef({ action, items, mode });
  latest.current = { action, items, mode };
  // A page whose step isn't before this one any more isn't shown, and goes with the first change made here.
  const set = (next: AutomationRelationItem[], nextMode = latest.current.mode) => onChange({ ...latest.current.action,
    value: automationLiteralInMode(next.filter((item) => addedStepOf(item) === null || offered.has(itemKey(item))), nextMode) });
  const chosenKeys = useMemo(() => new Set(items.map(itemKey)), [items]);
  const toggle = (item: AutomationRelationItem) => {
    const current = latest.current.items;
    set(current.some((candidate) => itemKey(candidate) === itemKey(item))
      ? current.filter((candidate) => itemKey(candidate) !== itemKey(item)) : [...current, item]);
    setQuery("");
    input.current?.focus({ preventScroll: true });
  };
  const chosen = useChosenPages(items, property);
  const steps = useContext(AutomationStepsContext);
  const addedKey = JSON.stringify(variables.flatMap((entry) => typeof entry === "object" && "addedPage" in entry && entry.databaseId === target
    ? [entry.actionId] : []));
  const added = useMemo(() => (JSON.parse(addedKey) as string[]).map((actionId): AutomationRelationSource => ({ source: "added_page", actionId })), [addedKey]);
  const offered = useMemo(() => new Set(added.map(itemKey)), [added]);
  const addedInto = added.length ? t("addedPageInto", { database: steps?.databaseTitle(target) ?? "" }) : "";
  const nameOf = useCallback((row: RelationLine) => "source" in row
    ? t(row.source === "added_page" ? "messageNames.addedPage" : "messageNames.triggerPage") : names.title(row), [names, t]);
  const takesTriggerPage = relationTakesTriggerPage(property, surface);
  const words = query.trim();
  // Found as the relation picker finds them (useRelationPagesFound), the best
  // first: read again only as the pages, the words or the names change, not
  // as the highlight moves; each line drawn is named as it is drawn.
  const lines = useMemo((): readonly RelationLine[] => takesTriggerPage || added.length ? [...(takesTriggerPage ? [TRIGGER_PAGE] : []), ...added, ...pages] : pages,
    [takesTriggerPage, added, pages]);
  const rows = useRelationPagesFound(lines, words, nameOf, true);
  const shownLit = Math.min(lit, Math.max(0, rows.length - 1));
  useEffect(() => { setLit(0); }, [words]);
  // A row's handlers are the same at each drawing, so a row the highlight leaves alone is not drawn again.
  const toggleNow = useRef(toggle);
  toggleNow.current = toggle;
  const pick = useCallback((item: AutomationRelationItem) => toggleNow.current(item), []);
  const hover = useCallback((index: number) => setLit(index), []);
  const keyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (imeComposing(event)) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (rows.length) setLit((shownLit + (event.key === "ArrowDown" ? 1 : rows.length - 1)) % rows.length);
    } else if (fieldEnter(event)) {
      event.preventDefault();
      if (rows[shownLit]) toggle(itemOf(rows[shownLit]));
    } else if (event.key === "Backspace" && !query && items.length) {
      event.preventDefault();
      set(items.slice(0, -1));
    }
  };
  const token = (item: AutomationRelationItem) => {
    const name = typeof item === "string" ? chosen.name(item) : nameOf(item);
    const remove = <button type="button" aria-label={t("removeRecipient", { name })} onClick={() => toggle(item)}>
      <X size="micro" aria-hidden="true" /></button>;
    if (typeof item !== "string") {
      // One an earlier step adds shows while that step is before this one, as the list offers it.
      const step = item.source !== "added_page" ? null : offered.has(itemKey(item)) ? stepPlaceOf(steps?.actions, item.actionId) : 0;
      return step === 0 ? null : <span key={itemKey(item)} className={step ? `${personStyles.fieldSource} ${styles.addedChip}` : personStyles.fieldSource}>
        {step ? <AutomationStepMark step={step} chip /> : <RelationIcon size="tiny" aria-hidden="true" />}{name}{remove}</span>;
    }
    return <span key={itemKey(item)} className={`${personStyles.fieldPerson} ${styles.fieldPage}`}>
      <span className={styles.pageIcon} aria-hidden="true"><PageNamedIcon page={chosen.page(item)} size={14} box={16} /></span>{name}{remove}</span>;
  };
  const listId = `automation-relation-${action.id}`;
  // Past 100 pages only those around what the list shows are drawn, as the
  // relation cell's picker draws them (usePickerWindow): each 28 high, an added page's two lines 45, 1 apart.
  const listRef = useRef<HTMLDivElement>(null);
  const drawn = usePickerWindow({ scrollRef: listRef, open: true, count: rows.length, keyAt: (index) => itemKey(itemOf(rows[index])),
    sizeAt: (index) => addedStepOf(itemOf(rows[index])) ? 45 : 28, gap: 1, focused: shownLit });
  useLitLineScroll(listRef, shownLit);
  const drawRow = (line: PickerWindowLine) => {
    const shown = rows[line.index], item = itemOf(shown);
    const addedStep = addedStepOf(item);
    const row = <RelationRow key={line.key} item={item} index={line.index} listId={listId} lit={line.index === shownLit}
      chosen={chosenKeys.has(line.key)} name={nameOf(shown)} page={"source" in shown ? undefined : shown}
      step={addedStep ? stepPlaceOf(steps?.actions, addedStep) : undefined} into={addedStep ? addedInto : undefined}
      count={drawn.windowed ? rows.length : undefined} onHover={hover} onPick={pick} />;
    return line.top === undefined ? row : <div key={line.key} {...pickerWindowLine(line, drawn.measure)}>{row}</div>;
  };
  return <div className={`${personStyles.people} ${styles.value}`} data-automation-people={line ? "line" : ""} data-automation-relation-value="">
    <div className={`${personStyles.field} ${styles.field}`} onPointerDown={(event) => { if (event.target === event.currentTarget) event.preventDefault(); }}
      onClick={() => input.current?.focus()}>
      <span className={personStyles.tokens}>
        {items.map(token)}
        <input ref={input} className={personStyles.search} value={query} aria-label={t("automationTriggerSearchPages")} autoFocus={fieldFocusOnOpen()}
          placeholder={items.length ? undefined : t("automationTriggerSearchPages")} role="combobox" aria-expanded="true"
          aria-controls={listId} aria-activedescendant={rows[shownLit] ? `${listId}-${shownLit}` : undefined}
          onChange={(event) => setQuery(event.currentTarget.value)} onKeyDown={keyDown} />
      </span>
      {items.length ? <button type="button" className={personStyles.clear} aria-label={t("recipientsClear")} onClick={() => set([])}>
        <XCircleIcon size="small" aria-hidden="true" /></button> : null}
    </div>
    {line ? null : <div className={`${personStyles.modeRow} ${styles.modeRow}`}>
      <ValueModeButton mode={mode} onPick={(next) => set(latest.current.items, next)} />
    </div>}
    {/* A database without a page to pick, or whose pages aren't the reader's, says so as words that find none do. */}
    {read && !rows.length ? <div className={personStyles.list}><AutomationSearchNone>{t("noSearchResults")}</AutomationSearchNone></div> : null}
    <div ref={listRef} id={listId} role="listbox" aria-multiselectable="true" aria-label={t("automationTriggerSearchPages")} className={personStyles.list}
      style={rows.length ? undefined : { display: "none" }}>
      {drawn.windowed
        ? <div ref={drawn.linesRef} role="presentation" style={pickerWindowBox(drawn.height)}>{drawn.lines.map(drawRow)}</div>
        : drawn.lines.map(drawRow)}
    </div>
  </div>;
}

/** A line of the window's list: one named by where it comes from, or a page of the database. */
type RelationLine = AutomationRelationSource | Page;
const itemOf = (line: RelationLine): AutomationRelationItem => "source" in line ? line : line.id;

/** The step whose page an item names, or null. */
const addedStepOf = (item: AutomationRelationItem | undefined) => typeof item === "object" && item.source === "added_page" ? item.actionId : null;

/**
 * One page of the window's list: drawn again only when what it shows
 * changes — lit, picked, named — not each time the pointer lights another,
 * which drew all 5,000 of a database's pages again (2026-11-22: 161 ms a
 * row; redraw only what changed).
 */
const RelationRow = memo(function RelationRow({ item, index, listId, lit, chosen, name, page, step, into, count, onHover, onPick }: {
  item: AutomationRelationItem; index: number; listId: string; lit: boolean; chosen: boolean; name: string; page: Page | undefined;
  /** The place of the step that adds it, and the line under its name saying where. */
  step?: number; into?: string;
  /** How many the list holds while it draws only some of them. */
  count?: number;
  onHover(index: number): void; onPick(item: AutomationRelationItem): void;
}) {
  return <div id={`${listId}-${index}`} role="option" aria-selected={chosen} className={step ? `${personStyles.row} ${styles.addedRow}` : personStyles.row} data-lit={lit || undefined}
    aria-setsize={count} aria-posinset={count === undefined ? undefined : index + 1}
    data-automation-relation={typeof item === "string" ? item : item.source}
    onPointerMove={() => { if (!lit) onHover(index); }}
    onPointerDown={(event) => event.preventDefault()} onClick={() => onPick(item)}>
    {page
      ? <span className={styles.rowIcon}><PageIcon emojiBox={20} page={pageIconSource(page)} size={18} /></span>
      : step ? <span className={styles.rowIcon}><AutomationStepMark step={step} /></span> : <RelationIcon size="regular" aria-hidden="true" />}
    {into ? <span className={styles.addedWords}><span>{name}</span><span className={styles.addedInto}>{into}</span></span>
      : <span className={personStyles.name}>{name}</span>}
    {chosen ? <CheckIcon size="small" aria-hidden="true" /> : null}
  </div>;
});
