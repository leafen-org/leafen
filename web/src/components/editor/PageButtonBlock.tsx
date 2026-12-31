import { useLayoutEffect, useMemo, useRef, useState } from "react";
import type { GraphBlock } from "@/contentGraph";
import { api } from "@/api";
import { AutomationActionEditor } from "@/components/automation/AutomationActionEditor";
import { AutomationFloatingMenus } from "@/components/automation/AutomationActionMenus";
import { AutomationRelationRowsContext } from "@/components/automation/automationRelationRows";
import { askButtonQuestion, readyButtonQuestion, settleButtonQuestion } from "@/components/automation/ButtonQuestionHost";
import { automationActionsProblem } from "@/components/automation/automationActionsProblem";
import { i18next } from "@/i18n";
import { FollowedInput } from "@/components/FollowedField";
import { databaseAutomationEditorBounds } from "@/components/database/databaseAutomationPanelModel";
import { nativeDatabaseFilterSnapshot } from "@/components/database/databaseFilterSnapshot";
import { ButtonClickIcon, Settings } from "@/icons/leafen";
import { WarningFillIcon } from "@/icons/leafen/automationIcons";
import { buttonActionsRefused, buttonRulesAgain, buttonExecutionCanRestart, buttonFirstLink, buttonNotAllowed, buttonPagesReadOnly, buttonPropertyClosed, buttonTargetMissing, buttonRunNoticeOffers,
  buttonRunNoticeText, dispatchButtonClientOutcomes, openButtonLinkAtPress, pageButtonResultFromWire } from "@/lib/buttonExecution";
import { pageHref } from "@/lib/navigation";
import { buttonResultRequiresConfirmation } from "@/lib/buttonExecutionContract";
import { sayButtonUnsent } from "@/lib/buttonUnsent";
import { buttonRefusedAtPress, buttonRefusedWords, useButtonRefused } from "@/lib/buttonsRefused";
import { buttonStepsRead } from "@/lib/automationStepsRead";
import { newId } from "@/lib/ids";
import { dataSourcePage } from "@/lib/dataSourcePage";
import { outOfTrashIn } from "@/lib/pageIndex";
import { useOptionalProductToast } from "@/lib/productToast";
import { useRouter } from "@/lib/router";
import type { AutomationAction, DbProperty, Page, PageButtonActionDocument, PropertyConfig } from "@/lib/types";
import { blockItemText } from "./blockItemLabels";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { PageButtonIcon, PageButtonMenuIconPicker } from "./PageButtonIcon";
import { heldIdOf, shutRefusal, usePageHeld } from "@/lib/heldThings";
import { askHeldSteps, heldStepsShown } from "../bringIn/heldSteps";
import { buttonClickEffect } from "./blockOwnMenuRows";
import { confettiBurst } from "@/lib/confettiBurst";
import type { InteractiveAutomationExecuteResponse } from "@/interactiveAutomationWire.generated";
import { usePageButtonExecutionState } from "./pageButtonExecutionState";
import { serverHoldsText } from "@/lib/serverTextLacks";
import { useBlockSetupRequest, type BlockSetupAsk } from "./blockSetup";
import { onceHeldRests, ownsHeldWords } from "@/lib/heldInPlace";
import { noteButtonRun, type ButtonTurnInput } from "./buttonRunSteps";
import { nativeEditorScope, nativeEditorScopeKey } from "./nativeEditorUndoScopes";
import styles from "./editorStyles.generated.module.css";
import { useFocusWhenLayerJoins } from "@/lib/popoverLayer";
import { PageButtonSetupFloating, useSetupFloats } from "./PageButtonSetupFloating";
import { ownWords } from "@/lib/textDirection";

function buttonActions(block: GraphBlock): AutomationAction[] {
  return buttonStepsRead(block.content.buttonActionDocument);
}

// What the actions may use: the page's own databases, offered first (one on
// another page is searched for in the editor), then the pages one may open —
// none in the trash or under a page in it (outOfTrashIn; a database marked so
// by dataSourcePage) — within the editor's bound.
function actionPages(adapter: NativeEditorGraphAdapter): Page[] {
  const databases = adapter.graph.dataSources.map((source) => dataSourcePage(source, adapter.workspaceId, 0, { parentId: adapter.pageId, parentType: "page" }));
  const listed = adapter.moveContext?.pages ?? [];
  const pages: Page[] = listed.filter(outOfTrashIn(listed)).map((page) => ({
    id: page.id, workspaceId: page.workspaceId, parentId: page.parentId || null, parentType: page.parentId ? "page" : "workspace",
    kind: "page", title: page.title, iconType: "none", position: page.position,
  }));
  return [...databases, ...pages].slice(0, databaseAutomationEditorBounds.maxPages);
}

/** The blocks a run put on the page that stand outside the others it put there. */
function topInsertedBlocks(adapter: NativeEditorGraphAdapter, ids: readonly string[]) {
  const inserted = new Set(ids);
  const parents = new Map(adapter.graph.blocks.map((block) => [block.id, block.parentId]));
  return ids.filter((id) => !inserted.has(parents.get(id) ?? ""));
}

function actionProperties(adapter: NativeEditorGraphAdapter): DbProperty[] {
  return adapter.graph.properties.slice(0, databaseAutomationEditorBounds.maxProperties).map((property, position) => ({
    id: property.id, databaseId: property.dataSourceId, name: property.name, type: property.type, position,
    config: property.config as PropertyConfig,
  }));
}

/**
 * A page's button: made from the "/" menu it
 * opens its settings — its name, when it runs and its actions — and the gear
 * beside it opens them again; pressed, the server runs its actions, asking
 * first where one says to, and blocks it adds go right under it.
 */
export function ButtonBlock({ adapter, block }: { adapter: NativeEditorGraphAdapter; block: GraphBlock }) {
  const router = useRouter();
  const toast = useOptionalProductToast();
  const [setupOpen, setSetupOpen] = useState(false);
  // While its settings are open, whether an action shows what it lacks (AutomationActionEditor's onWarnings);
  // null until the editor says, the actions it opened with all asked for by then.
  const [openWarned, setOpenWarned] = useState<boolean | null>(null);
  // Closed, a step naming an add step that isn't before it keeps naming it (automationStepResults.ts).
  const closeSetup = () => { setSetupOpen(false); setOpenWarned(null); };
  // Opened by a press — its pill or its gear — its settings put the keys in its
  // name only while it has none; a named button's leave them on what was
  // pressed, the next key going nowhere and ringing it, whether it has actions
  // or not. A new button's name has them from the press that made it.
  const [nameKeys, setNameKeys] = useState(true);
  const { running, setRunning, run } = usePageButtonExecutionState(block.id);
  const name = typeof block.content.label === "string" ? block.content.label : "";
  const label = name.trim() || blockItemText("button.newButton");
  // Its steps, one that came in turned off as it was once it is on (heldStepsShown).
  const written = buttonActions(block);
  const held = usePageHeld(adapter.session, adapter.pageId, written.some((action) => heldIdOf(action)));
  const actions = useMemo(() => written.some((action) => heldIdOf(action)) ? heldStepsShown(written, held.things) : written, [written, held]);
  const writable = !adapter.readOnly;
  // Read, or locked, the page's button runs all the same for whoever may do what its steps do; one that isn't theirs to run says why.
  const runs = writable || adapter.buttonPlace !== null;
  const refused = useButtonRefused(adapter.buttonPlace, block.id, setupOpen ? "" : JSON.stringify(block.content.buttonActionDocument ?? null));
  // Its block, whose room says where the settings open (useSetupFloats), and the button they open from.
  const roomRef = useRef<HTMLDivElement>(null), pillRef = useRef<HTMLButtonElement>(null);
  const floats = useSetupFloats(roomRef, setupOpen && writable);
  // Made from "/" or the "+" menu, its settings open with what was typed since in its name.
  const madeCaret = useRef<BlockSetupAsk["caret"]>(undefined);
  useBlockSetupRequest(block.id, (ask) => {
    if (!writable) { ask.caret?.(null); return; }
    madeCaret.current = ask.caret;
    setNameKeys(true);
    setSetupOpen(true);
  });
  const openSetup = () => {
    madeCaret.current = undefined;
    setNameKeys(!name.trim());
    setSetupOpen(true);
  };
  // Pressed to run, a button with the confetti click effect throws its paper
  // from its middle at once — before its actions run and whether or not they
  // ask first, so once a press; one with nothing it can run opens its settings
  // with none.
  const press = () => {
    const box = pillRef.current?.getBoundingClientRect();
    if (box && buttonClickEffect(block) === "confetti") confettiBurst({ x: box.left + box.width / 2, y: box.top + box.height / 2 });
    void execute();
  };

  function save(change: { name?: string; actions?: AutomationAction[] }) {
    const live = adapter.graph.blocks.find(({ id }) => id === block.id);
    if (!live || adapter.readOnly || !adapter.isCurrent()) return;
    const nextName = change.name ?? (typeof live.content.label === "string" ? live.content.label : "");
    const nextActions = change.actions ?? buttonActions(live);
    const document: PageButtonActionDocument | undefined = nextActions.length
      ? { version: 1, label: nextName.trim(), actions: nextActions }
      : undefined;
    const kept = new Set(nextActions.flatMap(action => action.type === "insert_blocks" && action.sourceBlockId ? [action.sourceBlockId] : []));
    const gone = buttonActions(live).flatMap(action => action.type === "insert_blocks" && action.sourceBlockId && !kept.has(action.sourceBlockId) ? [action.sourceBlockId] : []);
    // No step of the page's ⌘Z, which would change a button letter by letter with nothing to see: what it is set to do
    // is changed in its settings, and goes and comes back with the button.
    adapter.fillBlock?.(live, { label: nextName, buttonActionDocument: document }, { gone });
  }

  // The page as its history has it now, which a step taken later reads and writes.
  const live = () => nativeEditorScope(nativeEditorScopeKey(adapter))?.adapter?.() ?? adapter;
  async function turnRun(executionId: string, input: ButtonTurnInput) {
    const { session, pageId, signal, graphSync, moveContext } = live();
    if (!session) throw new Error("A button's run is undone by who pressed it.");
    const { effects } = await api.executePageButton(session, pageId, block.id, { executionId, ...input }, signal);
    await graphSync?.reread();
    void moveContext?.onPagesChanged?.()?.catch(() => undefined);
    return effects?.left;
  }

  // Why it isn't theirs to run, and to whoever edits it the way to its settings.
  function sayRefused(words: string) {
    toast?.notify(words, "default", writable ? { label: blockItemText("button.configure"), onClick: openSetup } : undefined);
  }

  // Pressed again by itself once a step of it is turned on, when the press before is over.
  const [again, setAgain] = useState(0);
  const pressAgain = useRef(() => {});
  pressAgain.current = () => void execute();
  useLayoutEffect(() => { if (again) pressAgain.current(); }, [again]);

  async function execute(confirmationToken?: string, cancel = false) {
    if (!adapter.session || running) return;
    if (!actions.length) {
      if (writable) openSetup();
      return;
    }
    // Its first step's link opens at the press, before the server runs the rest.
    const linkAtPress = !confirmationToken && !cancel && openButtonLinkAtPress(actions);
    if (actions.some(({ type }) => type === "show_confirmation")) readyButtonQuestion();
    // Answered on another page, one of its steps having opened that in this one's place, it goes on all the same.
    const answering = Boolean(confirmationToken), here = () => adapter.isCurrent() && !adapter.signal.aborted;
    setRunning(true);
    const executionId = run.current ??= newId();
    // One step of the page's ⌘Z from the press on, whatever is asked in between.
    const step = run.step ??= noteButtonRun({ pageId: adapter.pageId, turn: (input) => turnRun(executionId, input), busy: setRunning,
      notify: (message, tone) => toast?.notify(message, tone) });
    const did = run.did ??= { inserted: [], others: false, canUndo: false, opened: false };
    const over = (blocks?: Parameters<typeof step.done>[1]) => {
      run.step = run.did = undefined;
      return step.done(did.canUndo, blocks, did.others);
    };
    try {
      // The server runs the actions it has, so the ones just set reach it first.
      if (here() && adapter.graphSync && !await adapter.graphSync.flush()) throw new Error("Button edits did not save.");
      // The server copies an insert's blocks with the text it has stored, so
      // what was just typed into them reaches it first (serverHoldsText).
      if (here() && actions.some((action) => action.type === "insert_blocks" && action.sourceBlockId) && adapter.collaborationDocument
        && !await serverHoldsText(adapter.session, adapter.pageId, adapter.collaborationDocument)) {
        throw new Error("Button edits did not save.");
      }
      if (!answering && (!here() || !runs)) { void over(); return; }
      const phase: NonNullable<typeof run.phase> = run.phase
        ?? { inserted: [], created: 0, edited: 0, tasks: true, unchanged: false, first: "", canUndo: false, lastWindow: "", outcomes: [], unsent: [], left: [] };
      run.phase = phase;
      const observe = async (response: InteractiveAutomationExecuteResponse) => {
        const result = pageButtonResultFromWire(response, executionId);
        const blocks = result.insertedBlockIds ?? [], pages = result.createdPageIds ?? [], outcomes = result.clientOutcomes ?? [];
        const edited = "editedPageIds" in result ? result.editedPageIds ?? [] : [];
        const unsent = response.unsent ?? [], left = response.effects?.left ?? [];
        const window = JSON.stringify([blocks, pages, edited, outcomes, unsent, left]);
        if (window !== phase.lastWindow) {
          phase.inserted.push(...blocks); phase.created += pages.length; phase.edited += edited.length;
          if (pages.length || edited.length) phase.tasks &&= "tasks" in result && result.tasks === true;
          phase.first ||= pages[0] ?? edited[0] ?? "";
          phase.outcomes.push(...outcomes); phase.unsent.push(...unsent); phase.left.push(...left); phase.lastWindow = window;
        }
        phase.canUndo ||= response.canUndo === true;
        phase.unchanged ||= response.effects?.unchanged === true;
      };
      const response = await api.executePageButton(adapter.session, adapter.pageId, block.id,
        { executionId, ...(confirmationToken ? { confirmationToken } : {}), ...(cancel ? { cancel: true } : {}) }, answering ? undefined : adapter.signal, observe);
      await observe(response);
      did.inserted.push(...phase.inserted);
      did.others ||= phase.created + phase.edited > 0;
      did.canUndo ||= phase.canUndo;
      if (!answering && !here()) { void over(); return; }
      const result = pageButtonResultFromWire(response, executionId);
      const created = phase.created;
      if (here() && (phase.inserted.length || created)) {
        await adapter.graphSync?.reread();
        // Pages the run made, such as a draft's database copied below the
        // button, join the page list and sidebar.
        void adapter.moveContext?.onPagesChanged?.()?.catch(() => undefined);
      }
      if (!answering && !here()) { void over(); return; }
      // The blocks it put on the page are counted in its notice, those inside
      // another it put there not (a toggle with a line in it, a line and a
      // sub-page: "블록 3개").
      const inserted = topInsertedBlocks(adapter, phase.inserted).length;
      // Pages it made or changed are what it says, with the first to open;
      // blocks alone, how many, to undo.
      const pagesNotice = buttonRunNoticeText(created, phase.edited, phase.tasks, phase.unchanged && !phase.inserted.length, phase.left);
      const first = phase.first;
      // One that opened a page, a form or a link says what it did alone, or with the way to the page it changed (buttonRunNoticeOffers).
      const offers = buttonRunNoticeOffers(phase.outcomes, linkAtPress);
      did.opened ||= !offers.undo;
      const takeBack = async () => {
        // Pressed over the question it asks next, the run ends there.
        if (await step.takeBack() && run.current === executionId) { run.current = null; run.phase = run.step = run.did = undefined; settleButtonQuestion(executionId); }
      };
      // A webhook of it that didn't go through says the run failed in place of what it did, as a database button's;
      // an email or a Slack message that didn't, beside it.
      const failed = phase.unsent.some(({ stopped }) => stopped);
      if (!failed && pagesNotice) {
        toast?.notify(pagesNotice, "default", [
          ...(first && offers.open ? [{ icon: "open" as const, label: blockItemText("button.open"), onClick: () => router.push(pageHref(first)) }] : []),
          ...(phase.canUndo && !did.opened ? [{ icon: "undo" as const, label: blockItemText("undo"), onClick: takeBack }] : []),
        ]);
      } else if (!failed && inserted) {
        // Its "실행 취소" takes the blocks away and says nothing more.
        toast?.notify(blockItemText("button.inserted", { count: inserted }), "default", phase.canUndo && !did.opened ? { label: blockItemText("undo"), onClick: takeBack } : undefined);
      }
      void sayButtonUnsent(toast, phase.unsent, actions.length);
      run.phase = undefined;
      dispatchButtonClientOutcomes(phase.outcomes, { navigate: router.push }, linkAtPress);
      if (buttonResultRequiresConfirmation(result)) {
        step.asks();
        askButtonQuestion({ challenge: result, answer: (confirmed) => execute(result.confirmationToken, !confirmed) });
        return;
      }
      run.current = null;
      settleButtonQuestion(executionId);
      const top = topInsertedBlocks(live(), did.inserted);
      // On a page only shown here, its history takes in no blocks of its own: the server takes back what it put there.
      void over(top.length ? { scope: writable ? nativeEditorScopeKey(adapter) : "", top } : undefined);
    } catch (error) {
      // An answer that didn't reach the server leaves its question up, to be given again.
      const ended = buttonExecutionCanRestart(error);
      if (ended || !answering) void over();
      if (ended) { run.current = null; run.phase = undefined; settleButtonQuestion(executionId); }
      // One its server won't run says so, with the way to its settings, as an
      // action lacking what it needs does (2026-11-03: a refused run said nothing).
      if (!answering && !here()) return;
      // A step of it came in turned off: it asks once, as the button is pressed, and goes on as it is turned on.
      if (shutRefusal(error) && adapter.session) {
        const answer = await askHeldSteps(adapter.session, adapter.pageId, block.content.buttonActionDocument, { name });
        if (answer === "on" && here()) setAgain((n) => n + 1);
        else if (answer === "settings" && writable) openSetup();
        return;
      }
      if (buttonPropertyClosed(error)) { toast?.notify(blockItemText("button.propertyClosed"), "error"); return; }
      if (buttonPagesReadOnly(error)) { toast?.notify(blockItemText("button.notAllowedPages"), "error"); return; }
      if (buttonNotAllowed(error)) { sayRefused(await buttonRefusedAtPress(adapter.buttonPlace, block.id)); return; }
      const fixable = buttonRulesAgain(error) ? "button.rulesAgain" : buttonTargetMissing(error) ? "button.targetMissing" : buttonActionsRefused(error) ? "button.refused" : null;
      if (fixable) {
        toast?.notify(blockItemText(fixable), "error", writable ? { label: blockItemText("button.configure"), onClick: openSetup } : undefined);
      } else toast?.notify(blockItemText("button.failed"), "error");
    } finally {
      if (adapter.isCurrent()) setRunning(false);
    }
  }

  // A button with nothing to do, or an action lacking what it needs, says so
  // by a red mark and the first lack's words, and a press opens its settings
  // — an edit naming an add step moved after it too, from the moment the
  // settings close. While its settings are open the mark stays as long as an
  // action there shows what it lacks — one saved so when they opened — and
  // goes as that is mended; a new button's, one with no action, and an
  // action added there leave it off until they close.
  // A formula that can't run counts, as its card in the settings marks it.
  const actionProblem = automationActionsProblem(actions, "page_button", actionProperties(adapter));
  const problem = actions.length === 0 ? "blockItem:button.noActions" : actionProblem;
  const idle = Boolean(problem);
  const marked = setupOpen ? openWarned ?? Boolean(actionProblem) : idle;
  // One that can't be run is faded, its tip and a press of it saying why: what they lack, or what whoever edits the page has yet to set up.
  const barred = refused ? buttonRefusedWords(refused) : !writable && problem ? i18next.t(problem) : "";
  const setup = setupOpen && writable && floats !== null ? <ButtonSetup adapter={adapter} block={block} name={name} nameKeys={nameKeys} caret={madeCaret.current} actions={actions}
    pages={actionPages(adapter)} properties={actionProperties(adapter)}
    onName={(next) => save({ name: next })} onActions={(next) => save({ actions: next })}
    onWarnings={setOpenWarned} onClose={closeSetup} /> : null;
  return <div ref={roomRef} className={styles.pageButton} data-page-button>
    <div className={styles.buttonBlock}>
      <button ref={pillRef} type="button" className={styles.buttonAction} aria-busy={running || undefined}
        data-unnamed={name.trim() ? undefined : "true"} data-icon-tip={barred || (problem && marked && writable ? i18next.t(problem) : undefined)}
        data-tip-keys={!barred && marked && writable ? blockItemText("button.clickToEdit") : undefined} data-button-link={barred ? undefined : buttonFirstLink(actions)}
        data-button-barred={barred ? "true" : undefined} tabIndex={barred ? -1 : undefined}
        disabled={!runs || !adapter.session} aria-disabled={running || Boolean(barred) || undefined}
        onClick={() => { if (running) return; if (barred) sayRefused(barred); else if (idle) openSetup(); else press(); }}>
        <PageButtonIcon adapter={adapter} block={block} /><span className={styles.buttonLabel} {...ownWords()}>{label}</span>
        {marked ? <WarningFillIcon className={styles.buttonIdleMark} size="small" aria-hidden="true" /> : null}
      </button>
      {writable ? <button type="button" className={styles.buttonSettings} aria-label={blockItemText("button.configure")}
        aria-expanded={setupOpen} onClick={() => { if (setupOpen) closeSetup(); else openSetup(); }}><Settings size="small" aria-hidden="true" /></button> : null}
    </div>
    {setup && floats ? <PageButtonSetupFloating anchor={pillRef} onClose={closeSetup}>{setup}</PageButtonSetupFloating> : setup}
    {writable ? <PageButtonMenuIconPicker adapter={adapter} block={block} buttonRef={pillRef} /> : null}
  </div>;
}

// The settings open in the page under the button, and close with "Done" or
// the gear alone: Escape and a press elsewhere leave them open. In a block
// too narrow for them they open over the page instead, which a press beside
// closes (PageButtonSetupFloating).
function ButtonSetup({ adapter, block, name, nameKeys, caret, actions, pages, properties, onName, onActions, onWarnings, onClose }: {
  adapter: NativeEditorGraphAdapter; block: GraphBlock;
  name: string; nameKeys: boolean; caret: BlockSetupAsk["caret"]; actions: AutomationAction[]; pages: Page[];
  properties: DbProperty[];
  onName(name: string): void; onActions(actions: AutomationAction[]): void; onWarnings(shown: boolean): void; onClose(): void;
}) {
  const panelRef = useRef<HTMLDivElement>(null), nameRef = useRef<HTMLInputElement>(null);
  // The rows its page's databases show, which a relation it sets picks from as they stand here.
  const { graph, workspaceId } = adapter;
  const rowsByDatabase = useMemo(() => nativeDatabaseFilterSnapshot({ currentUserId: "", graph, snapshotIdentity: "page-button", workspaceId }).rowsByDatabase, [graph, workspaceId]);
  // Where its name doesn't take the keys, the focus stays where it was (ButtonBlock's nameKeys):
  // a dialog that took it for itself as it opened would leave nothing pressed to ring.
  // Opened by a press, its name takes the keys as it opens — over the page, once that layer is ready for it.
  const whenLayerJoins = useFocusWhenLayerJoins();
  // As a new button's settings open, what was typed since it was made is its name already, and its field takes the keys
  // as that rests, with no syllable cut in two (heldInPlace.ts).
  const naming = useRef(onName);
  naming.current = onName;
  useLayoutEffect(() => {
    if (nameKeys) whenLayerJoins(() => {
      const field = nameRef.current;
      if (!field || !caret) { field?.focus(); return; }
      let typed = "";
      ownsHeldWords(field, { names: (words) => { typed = words; naming.current(words); }, stay: true });
      onceHeldRests(() => nameRef.current, () => {
        if (typed && field.value !== typed) field.value = typed;
        field.focus();
        field.setSelectionRange(field.value.length, field.value.length);
        caret("kept");
      });
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  return <div ref={panelRef} className={styles.buttonConfig} role="dialog" aria-label={blockItemText("button.configure")} tabIndex={-1}
    data-page-button-setup data-block-panel>
    <div className={styles.buttonConfigTitle}>
      <PageButtonIcon adapter={adapter} block={block} picker />
      <FollowedInput ref={nameRef} className={styles.buttonConfigName} words={name} placeholder={blockItemText("button.newButton")}
      aria-label={blockItemText("button.name")} onFocus={(event) => event.currentTarget.select()} onWords={onName} /></div>
    <div className={styles.buttonConfigBody}>
    <div className={styles.buttonConfigLabel}>{blockItemText("button.when")}</div>
    <div className={styles.buttonConfigWhen}><ButtonClickIcon size="small" aria-hidden="true" />{blockItemText("button.clicked")}</div>
    <div className={styles.buttonConfigLink} aria-hidden="true" />
    <div className={styles.buttonConfigLabel}>{blockItemText("button.actions")}</div>
    {/* Its menus float over the page, as the "작업 추가" list does, not cut by the setup's bottom. */}
    <AutomationFloatingMenus.Provider value={true}><AutomationRelationRowsContext.Provider value={rowsByDatabase}>
    <AutomationActionEditor surface="page_button" bounds={databaseAutomationEditorBounds} actions={actions} newWhenEmpty
      pages={pages} properties={properties} draftContext={adapter} draftOwnerId={block.id}
      readActions={() => { const live = adapter.graph.blocks.find(candidate => candidate.id === block.id); return live ? buttonActions(live) : []; }}
      onWarnings={onWarnings} onChange={onActions} />
    </AutomationRelationRowsContext.Provider></AutomationFloatingMenus.Provider>
    <button type="button" className={styles.buttonConfigDone} onClick={onClose}>{blockItemText("button.done")}</button>
    </div>
  </div>;
}
