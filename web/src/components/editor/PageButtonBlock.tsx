import { useLayoutEffect, useMemo, useRef, useState } from "react";
import type { GraphBlock } from "@/contentGraph";
import { api } from "@/api";
import { AutomationActionEditor } from "@/components/automation/AutomationActionEditor";
import { AutomationFloatingMenus } from "@/components/automation/AutomationActionMenus";
import { AutomationRelationRowsContext } from "@/components/automation/automationRelationRows";
import { ButtonConfirmationDialog } from "@/components/automation/ButtonConfirmationDialog";
import { automationActionsProblem } from "@/components/automation/automationActionsProblem";
import { i18next } from "@/i18n";
import { databaseAutomationEditorBounds } from "@/components/database/databaseAutomationPanelModel";
import { nativeDatabaseFilterSnapshot } from "@/components/database/databaseFilterSnapshot";
import { ButtonClickIcon, Settings } from "@/icons/leafen";
import { WarningFillIcon } from "@/icons/leafen/automationIcons";
import { buttonActionsRefused, buttonExecutionCanRestart, buttonFirstLink, buttonPropertyClosed, buttonTargetMissing, buttonRunNoticeOffers, buttonRunNoticeText, dispatchButtonClientOutcomes,
  openButtonLinkAtPress, pageButtonResultFromWire } from "@/lib/buttonExecution";
import { pageHref } from "@/lib/navigation";
import { buttonResultRequiresConfirmation } from "@/lib/buttonExecutionContract";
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
import { buttonClickEffect } from "./blockOwnMenuRows";
import { confettiBurst } from "@/lib/confettiBurst";
import type { InteractiveAutomationExecuteResponse } from "@/interactiveAutomationWire.generated";
import { usePageButtonExecutionState } from "./pageButtonExecutionState";
import { serverHoldsText } from "@/lib/serverTextLacks";
import { useBlockSetupRequest } from "./blockSetup";
import { focusNextFrame } from "./focus";
import styles from "./editorStyles.generated.module.css";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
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

/** How many of the blocks a run put on the page stand outside the others it put there. */
function topInsertedBlocks(adapter: NativeEditorGraphAdapter, ids: readonly string[]) {
  const inserted = new Set(ids);
  const parents = new Map(adapter.graph.blocks.map((block) => [block.id, block.parentId]));
  return ids.filter((id) => !inserted.has(parents.get(id) ?? "")).length;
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
  // A new button's settings open without taking the keys. Opened by a press —
  // its pill or its gear — they put them in its name only while it has none;
  // a named button's leave them on what was pressed, the next key going
  // nowhere and ringing it, whether it has actions or not.
  const [nameKeys, setNameKeys] = useState(true);
  const { running, setRunning, challenge, setChallenge, run } = usePageButtonExecutionState(block.id);
  const name = typeof block.content.label === "string" ? block.content.label : "";
  const label = name.trim() || blockItemText("button.newButton");
  const actions = buttonActions(block);
  const writable = !adapter.readOnly;
  // Its block, whose room says where the settings open (useSetupFloats), and the button they open from.
  const roomRef = useRef<HTMLDivElement>(null), pillRef = useRef<HTMLButtonElement>(null);
  const floats = useSetupFloats(roomRef, setupOpen && writable);
  // Made from "/" with Enter, the next key goes before the page title's first letter, the page left where it is, as
  // the windows other blocks open from "/" put it (BlockEmptyPopover); chosen by a press on the menu's row it goes
  // nowhere.
  useBlockSetupRequest(block.id, (ask) => {
    if (!writable) return;
    setNameKeys(false);
    setSetupOpen(true);
    const slash = ask.slashKey;
    if (slash) focusNextFrame(() => ({ titleStart: slash.pageId }));
  });
  const openSetup = () => {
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
    adapter.updateBlock(live, { label: nextName, buttonActionDocument: document });
    if (change.actions) {
      const kept = new Set(nextActions.flatMap(action => action.type === "insert_blocks" && action.sourceBlockId ? [action.sourceBlockId] : []));
      const removed = buttonActions(live).flatMap(action => action.type === "insert_blocks" && action.sourceBlockId && !kept.has(action.sourceBlockId) ? [action.sourceBlockId] : []);
      if (removed.length) adapter.remove(removed);
    }
  }

  async function execute(confirmationToken?: string, cancel = false) {
    if (!adapter.session || running) return;
    if (!actions.length) {
      if (writable) openSetup();
      return;
    }
    // Its first step's link opens at the press, before the server runs the rest.
    const linkAtPress = !confirmationToken && !cancel && openButtonLinkAtPress(actions);
    setRunning(true);
    try {
      // The server runs the actions it has, so the ones just set reach it first.
      if (adapter.graphSync && !await adapter.graphSync.flush()) throw new Error("Button edits did not save.");
      // The server copies an insert's blocks with the text it has stored, so
      // what was just typed into them reaches it first (serverHoldsText).
      if (actions.some((action) => action.type === "insert_blocks" && action.sourceBlockId) && adapter.collaborationDocument
        && !await serverHoldsText(adapter.session, adapter.pageId, adapter.collaborationDocument)) {
        throw new Error("Button edits did not save.");
      }
      if (!adapter.isCurrent() || adapter.signal.aborted || adapter.readOnly) return;
      const executionId = run.current ?? newId();
      run.current = executionId;
      const phase: NonNullable<typeof run.phase> = run.phase
        ?? { inserted: [], created: 0, edited: 0, tasks: true, unchanged: false, first: "", canUndo: false, lastWindow: "", outcomes: [], failed: false };
      run.phase = phase;
      const observe = async (response: InteractiveAutomationExecuteResponse) => {
        const result = pageButtonResultFromWire(response, executionId);
        const blocks = result.insertedBlockIds ?? [], pages = result.createdPageIds ?? [], outcomes = result.clientOutcomes ?? [];
        const edited = "editedPageIds" in result ? result.editedPageIds ?? [] : [];
        const window = JSON.stringify([blocks, pages, edited, outcomes]);
        if (window !== phase.lastWindow) {
          phase.inserted.push(...blocks); phase.created += pages.length; phase.edited += edited.length;
          if (pages.length || edited.length) phase.tasks &&= "tasks" in result && result.tasks === true;
          phase.first ||= pages[0] ?? edited[0] ?? "";
          phase.outcomes.push(...outcomes); phase.lastWindow = window;
        }
        phase.canUndo ||= response.canUndo === true;
        phase.unchanged ||= response.effects?.unchanged === true;
        phase.failed ||= response.failed === true;
      };
      const response = await api.executePageButton(adapter.session, adapter.pageId, block.id,
        { executionId, ...(confirmationToken ? { confirmationToken } : {}), ...(cancel ? { cancel: true } : {}) }, adapter.signal, observe);
      await observe(response);
      if (!adapter.isCurrent()) return;
      const result = pageButtonResultFromWire(response, executionId);
      const created = phase.created;
      if (phase.inserted.length || created) {
        await adapter.graphSync?.reread();
        // Pages the run made, such as a draft's database copied below the
        // button, join the page list and sidebar.
        void adapter.moveContext?.onPagesChanged?.()?.catch(() => undefined);
      }
      if (!adapter.isCurrent()) return;
      // The blocks it put on the page are counted in its notice, those inside
      // another it put there not (a toggle with a line in it, a line and a
      // sub-page: "블록 3개").
      const inserted = topInsertedBlocks(adapter, phase.inserted);
      // Pages it made or changed are what it says, with the first to open;
      // blocks alone, how many, to undo.
      const pagesNotice = buttonRunNoticeText(created, phase.edited, phase.tasks, phase.unchanged && !phase.inserted.length);
      const first = phase.first;
      // One that opened a page, a form or a link says what it did alone, or with the way to the page it changed (buttonRunNoticeOffers).
      const offers = buttonRunNoticeOffers(phase.outcomes, linkAtPress);
      // A webhook of it that didn't go through says the run failed in place of what it did, as a database button's.
      if (phase.failed) toast?.notify(blockItemText("button.failed"));
      else if (pagesNotice) {
        toast?.notify(pagesNotice, "default", [
          ...(first && offers.open ? [{ icon: "open" as const, label: blockItemText("button.open"), onClick: () => router.push(pageHref(first)) }] : []),
          ...(phase.canUndo && offers.undo ? [{ icon: "undo" as const, label: blockItemText("undo"), onClick: async () => {
            if (!adapter.isCurrent() || adapter.readOnly || !adapter.session) return;
            try {
              await api.executePageButton(adapter.session, adapter.pageId, block.id, { executionId, undo: true }, adapter.signal);
              await adapter.graphSync?.reread();
              void adapter.moveContext?.onPagesChanged?.()?.catch(() => undefined);
            } catch (error) { if (adapter.isCurrent()) toast.notify(heldRefusalReason(error) || blockItemText("button.undoFailed"), "error"); }
          } }] : []),
        ]);
      } else if (inserted) {
        // Its "실행 취소" takes the blocks away and says nothing more.
        toast?.notify(blockItemText("button.inserted", { count: inserted }), "default", phase.canUndo ? {
          label: blockItemText("undo"), onClick: async () => {
            if (!adapter.isCurrent() || adapter.readOnly || !adapter.session) return;
            try {
              await api.executePageButton(adapter.session, adapter.pageId, block.id, { executionId, undo: true }, adapter.signal);
              if (!adapter.isCurrent()) return;
              await adapter.graphSync?.reread();
              if (run.current === executionId) { run.current = null; run.phase = undefined; setChallenge(null); }
            } catch (error) { if (adapter.isCurrent()) toast.notify(heldRefusalReason(error) || blockItemText("button.undoFailed"), "error"); }
          },
        } : undefined);
      }
      run.phase = undefined;
      dispatchButtonClientOutcomes(phase.outcomes, { navigate: router.push }, linkAtPress);
      if (buttonResultRequiresConfirmation(result)) { setChallenge(result); return; }
      run.current = null;
      setChallenge(null);
    } catch (error) {
      if (buttonExecutionCanRestart(error)) { run.current = null; run.phase = undefined; setChallenge(null); }
      // One its server won't run says so, with the way to its settings, as an
      // action lacking what it needs does (2026-11-03: a refused run said nothing).
      if (!adapter.isCurrent() || adapter.signal.aborted) return;
      if (buttonPropertyClosed(error)) { toast?.notify(blockItemText("button.propertyClosed"), "error"); return; }
      const fixable = buttonTargetMissing(error) ? "button.targetMissing" : buttonActionsRefused(error) ? "button.refused" : null;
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
  const setup = setupOpen && writable && floats !== null ? <ButtonSetup adapter={adapter} block={block} name={name} nameKeys={nameKeys} actions={actions}
    pages={actionPages(adapter)} properties={actionProperties(adapter)}
    onName={(next) => save({ name: next })} onActions={(next) => save({ actions: next })}
    onWarnings={setOpenWarned} onClose={closeSetup} /> : null;
  return <div ref={roomRef} className={styles.pageButton} data-page-button>
    <div className={styles.buttonBlock}>
      <button ref={pillRef} type="button" className={styles.buttonAction} aria-busy={running || undefined}
        data-unnamed={name.trim() ? undefined : "true"} data-icon-tip={problem && marked && writable ? i18next.t(problem) : undefined}
        data-tip-keys={marked && writable ? blockItemText("button.clickToEdit") : undefined} data-button-link={buttonFirstLink(actions)}
        disabled={!writable || !adapter.session || running} onClick={() => { if (idle) openSetup(); else press(); }}>
        <PageButtonIcon adapter={adapter} block={block} /><span className={styles.buttonLabel} {...ownWords()}>{label}</span>
        {marked ? <WarningFillIcon className={styles.buttonIdleMark} size="small" aria-hidden="true" /> : null}
      </button>
      {writable ? <button type="button" className={styles.buttonSettings} aria-label={blockItemText("button.configure")}
        aria-expanded={setupOpen} onClick={() => { if (setupOpen) closeSetup(); else openSetup(); }}><Settings size="small" aria-hidden="true" /></button> : null}
    </div>
    {setup && floats ? <PageButtonSetupFloating anchor={pillRef} onClose={closeSetup}>{setup}</PageButtonSetupFloating> : setup}
    {writable ? <PageButtonMenuIconPicker adapter={adapter} block={block} buttonRef={pillRef} /> : null}
    {challenge ? <ButtonConfirmationDialog challenge={challenge} busy={running}
      onCancel={() => void execute(challenge.confirmationToken, true)}
      onConfirm={() => void execute(challenge.confirmationToken)} /> : null}
  </div>;
}

// The settings open in the page under the button, and close with "Done" or
// the gear alone: Escape and a press elsewhere leave them open. In a block
// too narrow for them they open over the page instead, which a press beside
// closes (PageButtonSetupFloating).
function ButtonSetup({ adapter, block, name, nameKeys, actions, pages, properties, onName, onActions, onWarnings, onClose }: {
  adapter: NativeEditorGraphAdapter; block: GraphBlock;
  name: string; nameKeys: boolean; actions: AutomationAction[]; pages: Page[];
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
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useLayoutEffect(() => { if (nameKeys) whenLayerJoins(() => nameRef.current?.focus()); }, []);
  return <div ref={panelRef} className={styles.buttonConfig} role="dialog" aria-label={blockItemText("button.configure")} tabIndex={-1}
    data-page-button-setup data-block-panel>
    <div className={styles.buttonConfigTitle}>
      <PageButtonIcon adapter={adapter} block={block} picker />
      <input ref={nameRef} className={styles.buttonConfigName} value={name} placeholder={blockItemText("button.newButton")}
      aria-label={blockItemText("button.name")} onFocus={(event) => event.currentTarget.select()} onChange={(event) => onName(event.currentTarget.value)} /></div>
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
