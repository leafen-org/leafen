import type { PopoverRect } from "@/lib/popoverPlacement";
import { type KeyboardEvent, type MouseEvent, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useRouter } from "@/lib/router";
import { buttonResultRequiresConfirmation } from "@/lib/buttonExecutionContract";
import {
  buttonActionsRefused, buttonRulesAgain, buttonExecutionCanRestart, buttonFirstLink, buttonNotAllowed, buttonPagesReadOnly, buttonPropertyClosed, buttonRunNoticeOffers, buttonRunNoticeText,
  buttonTargetMissing, dispatchButtonClientOutcomes, openButtonLinkAtPress,
} from "@/lib/buttonExecution";
import { sayButtonUnsent } from "@/lib/buttonUnsent";
import { buttonRefusedAtPress, buttonRefusedWords, useButtonRefused } from "@/lib/buttonsRefused";
import { pageHref } from "@/lib/navigation";
import { databaseButtonActions, databaseButtonLabel } from "@/lib/databaseButtonConfig";
import { useOptionalProductToast } from "@/lib/productToast";
import type { DbProperty, Page } from "@/lib/types";
import { automationActionsProblem } from "../automation/automationActionsProblem";
import { DatabaseButtonCellEditor } from "./DatabaseButtonCellEditor";
import { askButtonQuestion, readyButtonQuestion, settleButtonQuestion } from "../automation/ButtonQuestionHost";
import { evaluateFormulaRun, evaluateRollupCheckboxes, evaluateRollupWithComputedDisplay, formulaDisplay } from "./formula";
import { FormulaErrorValue } from "./FormulaErrorValue";
import { RichTextCellText } from "./RichTextCellText";
import { rollupClosed } from "@/lib/closedDatabase";
import { rolledUpPageIds, rollupHopDatabaseIds, rollupMayShowCheckboxes, rollupOptionValues, rollupPeople, unreadableRelationIds, valueAsIds } from "./rollup";
import { rollupShownFunction } from "./rollupPolicy";
import { chipStyle } from "./colors";
import { rollupShownText } from "./rollupDateDisplay";
import { rollupFormatProperty, rollupGivesNumber, rollupNumberShown, rollupNumberText } from "./rollupNumberDisplay";
import { placePropertySummary, placePropertyValue } from "./structuredPropertyValues";
import { CellMenuPortal, propertyValueCell, valueCellFoot } from "./PropertyCellMenu";
import { CellPickerHeld } from "./cellPickerHold";
import { PlacePicker } from "./PlacePicker";
import { PlaceSearchOffer } from "./PlaceSearchOffer";
import { PLACE_PICKER_LARGE_WIDTH, PLACE_PICKER_WIDTH } from "./placePickerView";
import { abortWhileRunning, capturePropertyCellRequest, type PropertyCellEnvironment } from "./propertyCellTypes";
import { useDatabaseStructureLocked } from "./databaseStructureLock";
import { FormulaEditorDialog } from "./FormulaEditorDialog";
import { formulaRelatedReady, formulaRelatedSources } from "./formulaRelatedSources";
import { computedWaits } from "./computedReach";
import { ComputedWaitMark } from "./ComputedWaitMark";
import { useDatabasesComing } from "@/lib/databasesComing";
import styles from "./databaseSheet";
import { NumberValueDisplay } from "./NumberValueDisplay";
import { usePeopleDirectoryRevision } from "@/lib/workspacePeopleDirectory";
import { untitledPageDisplayTitle } from "../../lib/pageTitle";
import { RollupPageLinks } from "./RollupPageLinks";
import { PersonBadge } from "./PersonBadge";
import { readOnlyStop, useCellReadOnly } from "./cellReadOnly";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { ButtonShutError } from "@/lib/heldThings";
import { lastPressBeganOn } from "@/lib/lastPress";
import { askHeldSteps } from "@/components/bringIn/heldSteps";
import { noteButtonRun, type ButtonRunStep } from "@/components/editor/buttonRunSteps";
import { ownWords } from "@/lib/textDirection";
import { ReadOwnWay } from "@/components/ReadOwnWay";

/**
 * A place shows as it does everywhere (placePropertySummary); pressed, its picker opens over
 * the cell, with the point picked on a map, or explicitly searched through an operator's
 * provider.
 */
export function PlaceCell({ row, prop, value, onInput, context, operations }: PropertyCellEnvironment & {
 row: Page;
  prop: DbProperty;
  value: unknown;
  onInput: (value: unknown) => void;
}) {
  const { t } = useTranslation(["propertyCell", "common"]);
  const [open, setOpen] = useState(false);
  // Its map made larger, the window widens with it and moves up to show whole, until it closes.
  const [large, setLarge] = useState(false);
  const readOnly = useCellReadOnly();
  const triggerRef = useRef<HTMLButtonElement>(null);
  const place = placePropertyValue(value);
  const shown = placePropertySummary(value);
  return (
    <div className={styles.placeCell} data-structured-property="place">
      <button ref={triggerRef} type="button" className={styles.placeCellButton} aria-label={t("propertyCell:edit", { name: prop.name })}
        aria-haspopup="dialog" aria-expanded={open} {...readOnlyStop(readOnly)} onClick={() => { setLarge(false); setOpen((current) => !current && !readOnly); }}>{shown}</button>
      {open && !readOnly ? (
        <CellMenuPortal triggerRef={triggerRef} onClose={() => setOpen(false)} ariaLabel={t("propertyCell:edit", { name: prop.name })}
          className={styles.selectMenu} backdropClassName={styles.menuBackdrop} width={large ? PLACE_PICKER_LARGE_WIDTH : PLACE_PICKER_WIDTH} rise={large} cover>
          {/* One picker while it is open: a save starts a new request
              generation, and keying it by that drew a new picker over the
              words being typed. */}
          <PlacePicker key={`${row.id}/${prop.id}`} value={place} large={large} onLarge={setLarge} offer={(onAsk) => <PlaceSearchOffer onAsk={onAsk} />}
 search={operations.searchPlaces ? (query,signal) => operations.searchPlaces!(query,signal,context) : undefined}
 onChange={onInput} onRemove={() => {
            onInput(null);
            setOpen(false);
          }} />
        </CellMenuPortal>
      ) : null}
    </div>
  );
}

type ButtonRun = { executionId: string; canUndo: boolean; opened: boolean; step: ButtonRunStep };

export function DatabaseButtonCell({ row, prop, snapshot, operations, context }: {
  row: Page;
  prop: DbProperty;
} & PropertyCellEnvironment) {
  const { t } = useTranslation(["propertyCell", "common", "blockItem"]);
  const router = useRouter();
  const toast = useOptionalProductToast();
  const [running, setRunning] = useState(false);
  // A template's button shows as the pages made from it will have it, a press running nothing: a template is
  // no page its steps may act on. Nor does one of a version or a preview run.
  const place = snapshot.templateValues ? null : operations.buttonPlace?.(row.id) ?? null, shownOnly = useCellReadOnly();
  const readOnly = snapshot.templateValues === true || shownOnly && !place;
  // The run's question is up, over the app (ButtonQuestionHost).
  const [asking, setAsking] = useState(false);
  const buttonRef = useRef<HTMLButtonElement>(null);
  // A run being made, the questions it stops for among it.
  const runStep = useRef<ButtonRun | null>(null);
  const label = databaseButtonLabel(prop);
  const actions = databaseButtonActions(prop);
  const configured = actions.length > 0;
  // One of its actions lacking what it needs: a press opens its automation, running nothing (DatabaseButtonCellEditor).
  const properties = snapshot.propertiesByDataSourceId[context.dataSourceId];
  const unfinished = configured && automationActionsProblem(actions, "database_button", properties) !== null;
  const [editing, setEditing] = useState(false);
  const structureLocked = useDatabaseStructureLocked();
  // One that can't be run is faded, its tip and a press of it saying why: its row only read, or a step of it not theirs
  // to do. A lock leaves it to run where the row's values are only shown, and so does a row's own share in a table
  // only read.
  const asked = useButtonRefused(place, prop.id, JSON.stringify(prop.config?.button ?? null));
  const lack = asked && (asked.reason !== "row" || place?.rowId || !row.editableForMe) ? asked : place && row.readOnlyForMe ? { reason: "row" as const } : null;
  const barred = lack ? buttonRefusedWords(lack) : "";

  // A run goes on whatever rows change meanwhile, the cell writing with the
  // table's latest ways (cellTakesLatestWays): it stays pressed until its
  // answer comes, and its question is asked then. Another table, page or
  // session starts it afresh.
  useEffect(() => {
    setRunning(false);
    setAsking(false);
  }, [context.dataSourceId, context.pageId, context.sessionIdentity]);

  // Pressed again by itself once a step of it is turned on, when the press before is over.
  const [again, setAgain] = useState(0);
  const pressAgain = useRef(() => {});
  pressAgain.current = () => void execute();
  useLayoutEffect(() => { if (again) pressAgain.current(); }, [again]);

  async function execute(confirmationToken?: string, cancel = false) {
    if (!configured || running) return;
    // Its first step's link opens at the press, before the server runs the rest.
    const linkAtPress = !confirmationToken && !cancel && openButtonLinkAtPress(actions);
    const request = capturePropertyCellRequest(context);
    setRunning(true);
    // One step of the page's ⌘Z from the press on, whatever is asked in between.
    const run: ButtonRun = runStep.current ??= { executionId: "", canUndo: false, opened: false, step: noteButtonRun({ pageId: context.pageId ?? row.id, busy: setRunning,
      turn: (input) => operations.turnButton(row.id, prop.id, run.executionId, input), notify: (said, tone) => toast?.notify(said, tone) }) };
    const over = () => { runStep.current = null; void run.step.done(run.canUndo); };
    const settle = () => { setAsking(false); settleButtonQuestion(run.executionId); };
    if (actions.some(({ type }) => type === "show_confirmation")) readyButtonQuestion();
    try {
      const result = await operations.runButton(row.id, prop.id, confirmationToken, { signal: request.signal, ...(cancel ? { cancel: true } : {}) }, context);
      // It says how many tasks or pages it made and changed, with the first to
      // open — the run happened even when the table was read again meanwhile.
      if (result) {
        run.executionId = result.executionId;
        run.canUndo ||= (buttonResultRequiresConfirmation(result) ? result.canUndo : result.notice?.canUndo) === true;
      }
      if (result && buttonResultRequiresConfirmation(result)) run.step.asks(); else over();
      const notice = result && !buttonResultRequiresConfirmation(result) && !result.replayed ? result.notice : undefined;
      const message = notice ? buttonRunNoticeText(notice.createdPageIds.length, notice.editedPageIds.length, notice.tasks, notice.unchanged, notice.left) : "";
      const first = notice?.createdPageIds[0] ?? notice?.editedPageIds[0];
      // One that opened a page, a form or a link says what it did alone, or with the way to the page it changed (buttonRunNoticeOffers).
      const offers = buttonRunNoticeOffers(result?.clientOutcomes ?? [], linkAtPress);
      run.opened ||= !offers.undo;
      // A webhook of it that didn't go through says the run failed in place of what it did, in a plain notice with no
      // way to open or undo; an email or a Slack message that didn't, beside it.
      const unsent = result && !result.replayed ? (buttonResultRequiresConfirmation(result) ? result.unsent : result.notice?.unsent) ?? [] : [];
      if (message && !unsent.some(({ stopped }) => stopped)) toast?.notify(message, "default", [
        // Not to the page one is on, as on the row's own page.
        ...(first && offers.open && !window.location.href.includes(first) ? [{ icon: "open" as const, label: t("blockItem:button.open"), onClick: () => router.push(pageHref(first)) }] : []),
        ...(notice?.canUndo && !run.opened && result ? [{ icon: "undo" as const, label: t("blockItem:undo"), onClick: () => void run.step.takeBack() }] : []),
      ]);
      void sayButtonUnsent(toast, unsent, actions.length);
      // What it opens opens as its notice shows: the table read again after a run that made or changed rows is that
      // run's own doing, and a page its steps added opened nowhere.
      if (result && !result.replayed) dispatchButtonClientOutcomes(result.clientOutcomes ?? [], { navigate: router.push }, linkAtPress);
      if (!result) settle();
      if (request.signal.aborted || !result) return;
      if (buttonResultRequiresConfirmation(result)) {
        setAsking(true);
        askButtonQuestion({ challenge: result, answer: (confirmed) => execute(result.confirmationToken, !confirmed) });
        return;
      }
      settle();
    } catch (error) {
      // An answer that didn't reach the server leaves its question up, to be given again.
      const ended = buttonExecutionCanRestart(error);
      if (ended || !confirmationToken) over();
      if (ended) settle();
      // A step of it came in turned off: it asks once, as the button is pressed, and goes on as it is turned on.
      if (error instanceof ButtonShutError) {
        const answer = await askHeldSteps(error.session, error.pageId, prop.config?.button, { name: label });
        if (answer === "on") setAgain((n) => n + 1);
        else if (answer === "settings" && !structureLocked) setEditing(true);
        return;
      }
      // One its server won't run says where to fix it.
      if (request.signal.aborted) return;
      operations.notify(buttonNotAllowed(error) ? await buttonRefusedAtPress(place, prop.id)
        : t(buttonPagesReadOnly(error) ? "blockItem:button.notAllowedPages" : buttonPropertyClosed(error) ? "propertyCell:buttonExecutionPropertyClosed" : buttonTargetMissing(error) ? "propertyCell:buttonExecutionTargetMissing"
        : buttonRulesAgain(error) ? "propertyCell:buttonExecutionRulesAgain" : buttonActionsRefused(error) ? "propertyCell:buttonExecutionRefused" : "propertyCell:buttonExecutionFailed"), "error");
    } finally {
      if (!request.signal.aborted) setRunning(false);
      request.abort();
    }
  }

  return (
    <>
      {/* Its name in a ringed 24px button, the same before it has
          anything to do, when pressing it does nothing — the name its
          automation's head gave it, else the property's. */}
      <button
        ref={buttonRef}
        type="button"
        className={styles.databaseButtonCell}
        aria-busy={running || undefined}
        aria-disabled={running || undefined}
        data-button-link={barred ? undefined : buttonFirstLink(actions)}
        data-database-button=""
        data-button-barred={barred ? "true" : undefined}
        data-icon-tip={barred || undefined}
        {...readOnlyStop(readOnly || Boolean(barred))}
        onClick={() => { if (running) return; if (barred) operations.notify(barred, "info"); else if (readOnly) return; else if (unfinished) setEditing(true); else void execute(); }}
      >
        <span>{label}</span>
      </button>
      {editing || asking ? <CellPickerHeld openerRef={buttonRef} /> : null}
      {editing ? <DatabaseButtonCellEditor property={prop} properties={properties ?? [prop]} pagesById={snapshot.pagesById} readOnly={structureLocked}
        onSave={(config) => void operations.updateProperty(prop.id, { config }, context)} onClose={() => setEditing(false)} /> : null}
    </>
  );
}

export function FormulaCell({ row, prop, snapshot, operations, context }: {
  row: Page;
  prop: DbProperty;
} & PropertyCellEnvironment) {
  const { t } = useTranslation(["common", "propValue"]);
  const structureLocked = useDatabaseStructureLocked();
  const [editorAnchor, setEditorAnchor] = useState<PopoverRect | null>(null);
  const opener = useRef<HTMLElement | null>(null);
  const props = snapshot.propertiesByDataSourceId[prop.databaseId] ?? [];
  usePeopleDirectoryRevision(); // A person a text cell mentions reads by their name now, drawn again as it changes.
  // The pages its relations name, with their values, asked for as a rollup's are (formulaRelatedSources.ts).
  const relatedSources = formulaRelatedSources(prop, props).join("\u0000");
  useEffect(() => {
    if (!relatedSources) return undefined;
    const request = capturePropertyCellRequest(context);
    return abortWhileRunning(request, relatedSources.split("\u0000").map((id) =>
      operations.loadRelation(id, { rows: false, values: true, signal: request.signal }, context)));
  }, [context, operations, relatedSources]);
  const relatedReady = !relatedSources || formulaRelatedReady(row, prop, props, { propsByDb: snapshot.propertiesByDataSourceId,
    pagesById: snapshot.pagesById, hydrated: snapshot.hydratedRelationTargetIds, bounds: snapshot.formulaBounds.rollup });
  const waits = computedWaits(row, prop, snapshot.propertiesByDataSourceId, useDatabasesComing(), snapshot.formulaBounds.rollup);
  const ran = evaluateFormulaRun({ row, prop, props, pagesById: snapshot.pagesById, propsByDb: snapshot.propertiesByDataSourceId, bounds: snapshot.formulaBounds });
  const display = formulaDisplay(row, prop, snapshot.formulaBounds, untitledPageDisplayTitle("page"), () => ran.value);
  // Pressing the cell opens the formula editor where the
  // database's properties may change: not when its structure is locked, nor
  // on a database page opened alone. A link in the cell still opens.
  const editable = !useCellReadOnly() && !structureLocked && !operations.addOptionsOnly;
  // It hangs from the foot of the value's cell, as the date's window does. It previews on the page it opened on, its
  // database's other pages read as the list of them opens where a page opened alone holds only its own (readRows).
  const open = (element: HTMLElement) => {
    opener.current = element;
    setEditorAnchor(valueCellFoot(propertyValueCell(element) ?? element));
  };
  // A press on the page beside it (its shade) leaves its table cell chosen, the arrows going on from there; its
  // Escape leaves no cell edged, the focus back on the value it was opened from.
  // The cell takes the focus once the editor has gone, its hold on the focus with it, before the focus would go back.
  const chosenAfter = useRef<HTMLElement | null>(null);
  const close = () => {
    chosenAfter.current = lastPressBeganOn([...document.querySelectorAll("[data-backdrop]")])
      ? opener.current?.closest<HTMLElement>("[data-table-cell]") ?? null : null;
    // Its Escape gives the focus back to the value with no ring round or over the cell, the next letters going
    // nowhere and drawing none either: the keys that led would ring it (styles.css), its cell edged by its choice
    // alone.
    if (!chosenAfter.current && opener.current) ringlessUntilLeft(opener.current);
    setEditorAnchor(null);
  };
  useLayoutEffect(() => {
    const cell = chosenAfter.current;
    chosenAfter.current = null;
    if (!editorAnchor && cell?.isConnected) cell.focus({ preventScroll: true });
  }, [editorAnchor]);
  const trigger = editable ? {
    role: "button",
    tabIndex: 0,
    "data-formula-cell-editor": "",
    onClick: (event: MouseEvent<HTMLElement>) => {
      if (!(event.target as HTMLElement).closest("a")) open(event.currentTarget);
    },
    onKeyDown: (event: KeyboardEvent<HTMLElement>) => {
      if (fieldEnter(event)) { event.preventDefault(); open(event.currentTarget); }
    },
  } : {};
  const editor = editorAnchor ? (<>
    <CellPickerHeld openerRef={opener} />
    <FormulaEditorDialog
      prop={prop}
      props={props}
      // It previews with the page it was opened on, a database template's too.
      pagesById={snapshot.pagesById[row.id] ? snapshot.pagesById : { ...snapshot.pagesById, [row.id]: row }}
      readRows={() => void operations.loadRelation(prop.databaseId, { rows: true }, context)}
      propsByDb={snapshot.propertiesByDataSourceId}
      bounds={snapshot.formulaBounds}
      rowId={row.id}
      anchor={editorAnchor}
      onSave={(formula, result) => void operations.updateProperty(prop.id, { config: { ...prop.config, formula, ...result } }, context)}
      onClose={close}
    />
  </>) : null;
  // Until the pages it reads are known, the wait mark a rollup's shows, not a value worked out without them.
  if (!relatedReady || waits) return <span className={styles.rollupValue} data-number={prop.config?.formulaResultType === "number" ? "" : undefined}
    {...trigger}><ComputedWaitMark />{editor}</span>;
  // One reading itself, by itself or through other formulas, says so on every page (FormulaErrorValue).
  if (ran.run?.key === "cycle") return <span className={styles.rollupValue} {...trigger}><FormulaErrorValue />{editor}</span>;
  // A true or false result is a checkbox a formula alone sets.
  if (display.checked !== undefined) {
    return (
      <span className={styles.cellCheck} {...trigger}>
        <input
          type="checkbox"
          checked={display.checked}
          disabled
          aria-label={t(display.checked ? "propValue:checkbox.checked" : "propValue:checkbox.unchecked")}
        />
        {editor}
      </span>
    );
  }
  // A list of true or false alone, a box each, in a row 8px apart.
  if (display.checks) {
    return (
      <span className={styles.cellCheck} data-formula-checks {...trigger}>
        {display.checks.map((checked, index) => <input key={index} type="checkbox" checked={checked} disabled readOnly
          aria-label={t(checked ? "propValue:checkbox.checked" : "propValue:checkbox.unchecked")} />)}
        {editor}
      </span>
    );
  }
  // People alone show as a person property's, pages alone as a relation's;
  // until each page is loaded, words.
  const pages = display.pages?.flatMap((id) => snapshot.pagesById[id] ? [snapshot.pagesById[id]] : []);
  if (display.people || (pages && pages.length === display.pages?.length)) {
    return (
      <span className={styles.computedPeopleOrPages} {...trigger}>
        {display.people ? <span className={styles.peopleReadonly}>
          {display.people.map((id, index) => <PersonBadge key={`${id}:${index}`} id={id} currentUserId={snapshot.userId} />)}
        </span> : <RollupPageLinks pages={pages ?? []} />}
        {editor}
      </span>
    );
  }
  return (
    <span className={styles.rollupValue} data-number={display.number !== undefined || display.numeric ? "" : undefined}
      data-computed-empty={display.number === undefined && !display.spans?.length && !display.text ? "" : undefined} {...trigger}>
      {display.number !== undefined ? <NumberValueDisplay value={display.number} property={{ config: (prop.config ?? {}) as Record<string, unknown> }} />
        : display.spans ? <ReadOwnWay><RichTextCellText spans={display.spans} interactive /></ReadOwnWay>
          : display.numeric || !display.text ? display.text || " " : <ReadOwnWay>{display.text}</ReadOwnWay>}
      {editor}
    </span>
  );
}

export function RollupCell({ row, prop, onOpenPage, snapshot, operations, context }: {
  row: Page;
  prop: DbProperty;
  /** Opens a rolled-up page as the view opens its rows (RollupPageLinks). */
  onOpenPage?: (pageId: string) => void;
} & PropertyCellEnvironment) {
  const { t } = useTranslation(["propertyCell", "common", "propValue"]);
  usePeopleDirectoryRevision(); // A person a related text cell mentions reads by their name now, drawn again as it changes.
  const coming = useDatabasesComing();
  const sourceProps = snapshot.propertiesByDataSourceId[prop.databaseId] ?? [];
  const relationProp = sourceProps.find((item) => item.id === prop.config?.rollupRelationPropertyId);
  const missingRelation = Boolean(prop.config?.rollupRelationPropertyId && !relationProp);
  const targetDbId = relationProp?.config?.relationDatabaseId ?? relationProp?.databaseId;
  const targetProps = targetDbId ? snapshot.propertiesByDataSourceId[targetDbId] ?? [] : [];
  // Every database a rollup of rollups reaches, each known once the one before it loads.
  const hopDbIds = rollupHopDatabaseIds(
    prop,
    targetProps,
    snapshot.propertiesByDataSourceId,
    snapshot.formulaBounds.rollup,
  ).join("\u0000");

  useEffect(() => {
    const request = capturePropertyCellRequest(context);
    const reads: (Promise<void> | void)[] = [];
    if (targetDbId) reads.push(operations.loadRelation(targetDbId, { rows: false, values: true, signal: request.signal }, context));
    for (const hopDbId of hopDbIds ? hopDbIds.split("\u0000") : []) {
      reads.push(operations.loadRelation(hopDbId, { rows: false, signal: request.signal }, context));
    }
    return abortWhileRunning(request, reads);
  }, [context, operations, hopDbIds, targetDbId]);

  if (missingRelation) {
    return <span className={styles.rollupValue} data-rollup-broken="relation">{t("propertyCell:unavailable")}</span>;
  }
  const relatedIds = relationProp ? valueAsIds(row.properties?.[relationProp.id], snapshot.formulaBounds.rollup) : [];
  if (rollupClosed(prop, snapshot.propertiesByDataSourceId, sourceProps, row)) return <span className={styles.rollupValue} data-computed-empty=""> </span>;
  if (unreadableRelationIds(relatedIds, snapshot.pagesById, snapshot.hydratedRelationTargetIds).length > 0) {
    return <span className={styles.rollupValue} data-rollup-no-access>{t("propertyCell:noAccess")}</span>;
  }
  const targetReady = !prop.config?.rollupTargetPropertyId
    || targetProps.some((property) => property.id === prop.config?.rollupTargetPropertyId);
  if (computedWaits(row, prop, snapshot.propertiesByDataSourceId, coming, snapshot.formulaBounds.rollup)) {
    const target = targetProps.find((property) => property.id === prop.config?.rollupTargetPropertyId);
    return <span className={styles.rollupValue} data-number={rollupGivesNumber(prop.config?.rollupFunction, target, prop.config) ? "" : undefined}><ComputedWaitMark /></span>;
  }
  // Pages shown as they are are those pages, each with its icon (rolledUpPageIds), named on one line
  // as a relation's are, each a link to its page (RollupPageLinks).
  const rolledFunction = rollupShownFunction(prop.config) ?? "show_original";
  const rolledIds = relationProp && (rolledFunction === "show_original" || rolledFunction === "show_unique")
    ? rolledUpPageIds(row, relationProp, targetProps.find((property) => property.id === prop.config?.rollupTargetPropertyId),
      snapshot.pagesById, snapshot.formulaBounds.rollup) : null;
  if (rolledIds) {
    const ids = rolledFunction === "show_unique" ? [...new Set(rolledIds)] : rolledIds;
    const pages = ids.flatMap((id) => snapshot.pagesById[id] ? [snapshot.pagesById[id]] : []);
    // Until every page is loaded the names stand as text.
    if (pages.length && pages.length === ids.length) {
      return <RollupPageLinks pages={pages} onOpenPage={onOpenPage} />;
    }
  }
  // A status's or select's values shown as they are are their chips.
  const chips = rollupOptionValues(row, prop, relationProp,
    targetProps.find((property) => property.id === prop.config?.rollupTargetPropertyId), snapshot.pagesById, snapshot.formulaBounds.rollup);
  if (chips) {
    return <span className={styles.chips} data-rollup-options>
      {chips.map(({ key, option, status }) => (
        <span key={key} className={styles.chip} style={chipStyle(option.color)} {...ownWords()} data-status-chip={status ? "" : undefined}><span className={styles.chipText}>{option.name}</span></span>
      ))}
    </span>;
  }
  // People shown as they are are drawn as a person property's.
  const people = rollupPeople(row, prop, relationProp,
    targetProps.find((property) => property.id === prop.config?.rollupTargetPropertyId), snapshot.pagesById, snapshot.formulaBounds.rollup);
  if (people) {
    return <span className={styles.computedPeopleOrPages}><span className={styles.peopleReadonly} data-rollup-people>
      {people.map((id, index) => <PersonBadge key={`${id}:${index}`} id={id} currentUserId={snapshot.userId} />)}
    </span></span>;
  }
  // Checkboxes shown as they are are their boxes.
  const checks = targetReady && rollupMayShowCheckboxes(targetProps, prop) ? evaluateRollupCheckboxes({
    row, prop, sourceProps, targetProps, pagesById: snapshot.pagesById, propsByDb: snapshot.propertiesByDataSourceId,
    bounds: snapshot.formulaBounds,
  }) : null;
  if (checks) {
    return <span className={styles.cellCheck} data-rollup-checks>
      {checks.map((checked, index) => <input key={index} type="checkbox" checked={checked} disabled readOnly
        aria-label={t(checked ? "propValue:checkbox.checked" : "propValue:checkbox.unchecked")} />)}
    </span>;
  }
  const text = rollupShownText(prop.config?.rollupFunction, targetReady ? evaluateRollupWithComputedDisplay({
    row,
    prop,
    sourceProps,
    targetProps,
    pagesById: snapshot.pagesById,
    propsByDb: snapshot.propertiesByDataSourceId,
    bounds: snapshot.formulaBounds,
  }) : "");
  const targetProperty = targetProps.find(property => property.id === prop.config?.rollupTargetPropertyId);
  const presentation = targetProperty ? rollupFormatProperty(targetProperty, targetProps, snapshot.propertiesByDataSourceId) : undefined;
  const value = rollupNumberText(prop.config?.rollupFunction, text, presentation, snapshot.formulaBounds.rollup);
  const shown = rollupNumberShown(prop, text, presentation);
  return (
    <span className={styles.rollupValue}
      data-number={shown || (value && rollupGivesNumber(prop.config?.rollupFunction, targetProperty, prop.config)) ? "" : undefined}
      data-computed-empty={targetReady && !shown && !value ? "" : undefined}>
      {/* A row relating no page waits for nothing: a database closed to its reader never tells its properties. */}
      {!targetReady ? relatedIds.length ? <ComputedWaitMark /> : " "
        : shown ? <NumberValueDisplay value={shown.value} property={{ config: shown.config }} /> : value ? <ReadOwnWay>{value}</ReadOwnWay> : " "}
    </span>
  );
}

// The value draws no keyboard ring until the focus leaves it, or, if the focus never comes back to it, a second on.
function ringlessUntilLeft(value: HTMLElement) {
  value.style.setProperty("--keyboard-focus-ring", "0 0 0 0 transparent");
  const restore = () => value.style.removeProperty("--keyboard-focus-ring");
  value.addEventListener("blur", restore, { once: true });
  window.setTimeout(() => {
    if (document.activeElement === value) return;
    value.removeEventListener("blur", restore);
    restore();
  }, 1000);
}
