"use client";

import { useContext, useEffect, useId, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Plus, SlidersIcon } from "@/icons/leafen";
import { disambiguatePropertyLabels } from "@/components/database/propertyOptionLabels";
import type { AutomationAction, DbProperty, DbView, EditPropertyAutomationAction, Page } from "@/lib/types";
import { useProductPages } from "@/components/product/productPagesContext";
import { useUsableAppList } from "@/components/apps/useUsableApps";
import { AutomationActionFields } from "./AutomationActionFields";
import { automationFormulaNames, earlierAutomationVariables } from "./automationFormulaNames";
import { automationActionFormulaFault, automationActionStepGone, automationCheckedNames } from "./automationFormulaFault";
import {
  MAX_WEBHOOK_ACTIONS,
  TRIGGER_PAGE_TYPES,
  automationActionProblem,
  automationActionTypesForSurface,
  automationMessageWritten,
  automationPropertyOrder,
  databasePages,
  defaultPropertyValue,
  labelKey,
  menuLabelKey,
  newAutomationEditorAction,
  type AutomationActionType,
  type AutomationEditorSurface,
} from "./automationActionModel";
import { isDatabaseAutomationEditableProperty, isDatabaseAutomationListedProperty } from "@/components/database/databaseAutomationPanelModel";
import { AutomationEditPropertyEditor, AutomationPropertyPick, AutomationValueFormula, AutomationValuePopover, EditPropertySentence, OPTION_TYPES } from "./AutomationEditProperty";
import { automationRecipientKindOf } from "./AutomationRecipientKind";
import editStyles from "./AutomationEditProperty.module.css";
import {
  admitAutomationEditorInputs,
  type AutomationEditorBounds,
} from "./automationActionBudget";
import type { NativeEditorGraphAdapter } from "@/components/editor/editorRuntimeTypes";
import { editorContentEqual } from "@/components/editor/editorContentDelta";
import { newId } from "@/lib/ids";
import { AutomationActionCard } from "./AutomationActionCard";
import { AutomationClosedStep } from "./AutomationClosedStep";
import { AutomationHeldStep, heldStepOff } from "./AutomationHeldStep";
import { AutomationActionIcon, automationMarkTip } from "./AutomationActionIcon";
import { EditPropertyCardMark } from "./AutomationEditPropertyMark";
import { automationVariableNamesOf, freshAutomationVariableName } from "./automationVariableNames";
import { aimEditPagesAtThisPage, type PagesAutomationAction } from "./AutomationEditPagesFields";
import { automationCardHead, type AutomationCardHeadContext } from "./AutomationActionCardHead";
import { useAutomationDatabaseTitle } from "./AutomationAddedPageChoices";
import { AutomationStepsContext } from "./automationStepsContext";
import { automationStepsResolved, droppedSteps, withDroppedOpensCleared, withoutAutomationStep } from "./automationStepResults";
import { automationActionLines, automationActionParts } from "./automationActionParts";
import { AutomationActionTypeMenu, AutomationPhoneSheets, actionListAbove, type AutomationActionTypePage } from "./AutomationActionMenus";
import { useAutomationTargetDatabases } from "./automationTargetDatabases";
import { GonePropertyGlyph, GonePropertyMenu } from "./AutomationGoneProperty";
import styles from "./automationActionEditor.module.css";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";

export * from "./automationActionModel";

export type { AutomationEditorBounds } from "./automationActionBudget";

// The steps a list holds one of at most.
const ONCE_TYPES: ReadonlySet<AutomationActionType> = new Set(["send_notification", "set_page_icon", "send_email"]);
// What a card says it lacks as soon as it does, one just added too.
const IMMEDIATE_PROBLEMS = /\.(?:formulaType|formulaParse|relationStep)$/u;

/** A property chosen from "속성 편집...", its value being asked: where its card goes, and what its window hangs from. */
type PropertyDraft = { action: EditPropertyAutomationAction; beforeId?: string; anchor: DOMRect | null; above?: boolean };

export function AutomationActionEditor({
  surface,
  bounds,
  actions,
  properties = [],
  pages = [],
  views = [],
  editsItsPage = true,
  draftContext,
  draftOwnerId,
  readActions,
  newWhenEmpty = false,
  warnEarlierOnAdd = false,
  revealProblems = 0,
  onWarnings,
  onChange,
}: {
  surface: AutomationEditorSurface;
  bounds: AutomationEditorBounds;
  actions: AutomationAction[];
  properties?: DbProperty[];
  pages?: Page[];
  views?: DbView[];
  /** Whether a step may edit the page it ran for ("속성 편집…"): People's automations may not. */
  editsItsPage?: boolean;
  draftContext?: NativeEditorGraphAdapter;
  draftOwnerId?: string;
  readActions?: () => AutomationAction[];
  /** An automation's: "+ 새 작업" until it has one. */
  newWhenEmpty?: boolean;
  /**
   * A database automation's: adding an action warns on every one before it
   * left unfinished, the one just added still gray.
   */
  warnEarlierOnAdd?: boolean;
  /**
   * Counts presses of a dimmed "활성화": each marks every action as asked
   * for, its mark and what it lacks in red.
   */
  revealProblems?: number;
  /** Whether any action shows its unfinished warning, for the window's foot. */
  onWarnings?: (shown: boolean) => void;
  onChange: (actions: AutomationAction[]) => void;
}) {
  const { t } = useTranslation(["databaseView"]);
  const variableName = (number: number) => t("databaseView:variableDefaultName", { number });
  const phone = useContext(AutomationPhoneSheets);
  admitAutomationEditorInputs(actions, properties, pages, views, bounds);
  const [menuOpen, setMenuOpen] = useState(false);
  const [menuStart, setMenuStart] = useState<AutomationActionType | undefined>();
  // An edit-property action being set: just added (its "←" back to the properties), or opened from its card,
  // a formula's in its formula editor alone.
  const [editing, setEditing] = useState<{ id: string; fresh: boolean; picking: boolean; formula?: boolean } | null>(null);
  // A property just chosen asks its value in a window under where it was asked for (on a phone, for a button, in a
  // sheet), and its card comes as that closes: until then the action is only this draft.
  const [pending, showPending] = useState<PropertyDraft | null>(null);
  // The same as it is now, a value picked closing its window before it shows.
  const draft = useRef<PropertyDraft | null>(null);
  const setPending = (next: PropertyDraft | null) => { draft.current = next; showPending(next); };
  // The card just added, till it is in sight.
  const added = useRef<string | null>(null);
  // Where an open card's value window hangs: under the card.
  const [cardAnchor, setCardAnchor] = useState<DOMRect | null>(null);
  // A deleted property's card pressed: "속성 복원" and "작업 삭제" under it.
  const [goneMenu, setGoneMenu] = useState<{ id: string; propertyId: string; anchor: HTMLElement; opener: HTMLElement | null } | null>(null);
  const addRef = useRef<HTMLDivElement>(null);
  const latest = useRef({ actions, onChange, readActions }); latest.current = { actions, onChange, readActions };
  const currentActions = () => latest.current.readActions?.() ?? latest.current.actions;
  // An action just added comes into sight, its card below what the window shows.
  useEffect(() => {
    const card = added.current && document.querySelector(`[data-automation-action="${CSS.escape(added.current)}"]`);
    if (!card) return;
    added.current = null;
    card.scrollIntoView({ block: "nearest" });
  }, [actions]);
  const copying = useRef(new Set<string>());
  // An unfinished choice warns only on actions saved before this editor
  // opened or copied in it (copy): one just added starts gray.
  const saved = useRef<Set<string> | null>(null);
  const savedIds = saved.current ??= new Set(actions.map((action) => action.id));
  // The opens and edits naming an add step not before them as it opened: such an edit warns, such an open that
  // step moved back leaves unset (automationStepResults.ts).
  const dropped = useRef<Set<string> | null>(null); dropped.current ??= droppedSteps(actions);
  const warnEarlier = (actions: readonly AutomationAction[]) => {
    if (warnEarlierOnAdd) for (const action of actions) savedIds.add(action.id);
  };
  const [, setRevealed] = useState(0);
  useEffect(() => {
    if (!revealProblems) return;
    for (const action of latest.current.actions) savedIds.add(action.id);
    setRevealed(revealProblems);
  }, [revealProblems, savedIds]);
  const databases = useMemo(() => databasePages(pages), [pages]);
  // The database the actions belong to, decided here alone: a database's automation's or button's own, the one its
  // properties are in — not the first of the page's databases, which leads its lists — and none for a page's button,
  // though its page holds databases. Its "↗ 이 페이지" and own forms are this one's.
  const ownDatabaseId = surface === "page_button" ? undefined : properties[0]?.databaseId;
  const ownDatabase = useMemo(() => databases.find(({ id }) => id === ownDatabaseId), [databases, ownDatabaseId]);
  const targets = useAutomationTargetDatabases(actions, databases, properties, draftContext?.workspaceId);
  const databaseTitle = useAutomationDatabaseTitle(databases, targets.targets);
  // A step naming an add step that isn't before it reads unset; its page's database is the add step's (automationStepResults.ts).
  const view = automationStepsResolved(actions);
  // What a formula is checked against: this database's properties, and those of a database a page is added to or edited in.
  const checked = useMemo(() => targets.properties?.length ? [...properties, ...targets.properties] : properties, [properties, targets.properties]);
  // The names a step's formulas run with: those of where it runs and the variables the steps before it define.
  const namesAt = (index: number) => automationCheckedNames(surface, earlierAutomationVariables(actions, index), properties);
  // What a step lacks as it is kept: an edit naming an add step not before it lacks it only if it did as this
  // opened, one so just now grey until the settings close (automationStepResults.ts).
  const problemOf = (action: AutomationAction) => { const at = actions.findIndex(({ id }) => id === action.id);
    return automationActionProblem(actions[at] ?? action, checked, namesAt(at), dropped.current!.has(action.id) ? actions : undefined); };
  // A formula of a type its property can't take warns at once: "속성 편집"'s or a page
  // line's; so does "속성 편집"'s that can't be read, and a relation to the page of a step no longer before it.
  const shownProblem = (action: AutomationAction) => {
    const problem = problemOf(action);
    return problem !== null && (savedIds.has(action.id) || IMMEDIATE_PROBLEMS.test(problem)) ? problem : null;
  };
  const warned = view.some((action) => shownProblem(action) !== null);
  useEffect(() => { onWarnings?.(warned); }, [onWarnings, warned]);
  // A card's mark is red while it says what it lacks, once asked for: a page button's new notification too stays grey
  const markWarned = (action: AutomationAction) => shownProblem(action) !== null;
  // An automation or a button notifies once, sets its page's icon once and sends one email: with one, the list —
  // "+ 작업 추가" and a card's "위에/아래에 작업 추가" — offers no other and its card no "복제".
  const once = new Set<AutomationActionType>(actions.map((action) => action.type).filter((type) => ONCE_TYPES.has(type)));
  // A database's automation posts to Slack once too; a page's button may post twice.
  const slacks = surface === "event_automation" && actions.some((action) => action.type === "send_slack");
  // A data source chosen and gone since says a data source is to be chosen, as a red card's head does.
  const goneTip = t("databaseView:actionChipProblems.destination");
  const owner = useId();
  // The organization's apps with actions an automation may run (Leafen).
  const product = useProductPages();
  const organizationId = product?.organizationId;
  const { apps: usable } = useUsableAppList(product?.session, Boolean(organizationId));
  const apps = useMemo(() => usable.filter((app) => app.tenancyKey === `org:${organizationId}` && app.automations?.length), [organizationId, usable]);
  const webhookCount = actions.filter((action) => action.type === "send_webhook").length;
  const allowedTypes = useMemo(() => [
    ...automationActionTypesForSurface(surface).filter((type) => (type !== "send_webhook" || webhookCount < MAX_WEBHOOK_ACTIONS)
      && (editsItsPage || !TRIGGER_PAGE_TYPES.has(type))),
    ...(apps.length ? ["run_app_action" as const] : []),
  ], [apps.length, editsItsPage, surface, webhookCount]);
  const propertyLabels = useMemo(
    () => disambiguatePropertyLabels(properties, t("databaseView:untitled")),
    [properties, t],
  );

  function replace(actionId: string, next: AutomationAction) {
    const actions = currentActions();
    // An open aimed anew is no longer the one dropped as this opened (withDroppedOpensCleared).
    const before = actions.find((action) => action.id === actionId);
    if (before?.type === "open_page" && next.type === "open_page" && (before.target !== next.target || before.pageId !== next.pageId)) dropped.current!.delete(actionId);
    latest.current.onChange(actions.map((action) => action.id === actionId ? next : action));
  }

  function add(type: AutomationActionType, beforeId?: string) {
    const actions = currentActions();
    if (!allowedTypes.includes(type)) return;
    const insertion = beforeId ? actions.findIndex(action => action.id === beforeId) : actions.length;
    if (insertion < 0) return;
    const action = newAutomationEditorAction(type, { properties, pages, views, database: ownDatabase }, bounds);
    if (action.type === "open_page") action.pageId = "";
    // Its first variable is numbered after every one the automation has (freshAutomationVariableName).
    if (action.type === "define_variables") action.variables[0].name = freshAutomationVariableName(automationVariableNamesOf(actions), variableName);
    if (action.type === "run_app_action" && apps[0]) {
      action.appInstallId = apps[0].installId;
      action.appAction = apps[0].automations?.[0]?.key ?? "";
    }
    const next = [...actions]; next.splice(insertion, 0, action);
    warnEarlier(actions);
    added.current = action.id;
    onChange(next);
    setMenuOpen(false);
  }

  function move(sourceId: string, targetId: string, after: boolean) {
    const actions = currentActions();
    const source = actions.findIndex(action => action.id === sourceId);
    const target = targetId === "previous" ? source - 1 : targetId === "next" ? source + 1
      : actions.findIndex(action => action.id === targetId);
    if (source < 0 || target < 0 || target >= actions.length || source === target) return;
    const destination = actions[target].id;
    const next = actions.filter(action => action.id !== sourceId);
    next.splice(next.findIndex(action => action.id === destination) + (after ? 1 : 0), 0, actions[source]);
    onChange(withDroppedOpensCleared(next, dropped.current!));
  }
  const editable = useMemo(() => properties.filter(isDatabaseAutomationListedProperty).sort(automationPropertyOrder), [properties]);
  const buttonRowDatabase = surface === "database_button" ? ownDatabaseId : undefined;
  // A property another action already sets is left out — "속성 편집..."'s, or a line of a page edit in this
  // database — and once every one is "속성 편집..." goes from the list too.
  const unset = (except?: string) => editable.filter(property => !actions.some(action => action.id !== except
    && (action.type === "edit_property" ? action.propertyId === property.id
      : action.type === "edit_pages" && action.target.databaseId === property.databaseId
        && action.changes.some(change => change.propertyId === property.id))));
  const allSet = editable.length > 0 && !unset().length;
  // Opening is one row, "페이지, 양식 또는 URL 열기", its card choosing which.
  const types = allowedTypes.filter(type => type !== "open_form" && type !== "open_url" && !once.has(type)
    && !(slacks && type === "send_slack") && !(allSet && type === "edit_property")).map(type => ({ type, label: t(menuLabelKey(type)) }));
  // "속성 편집..." asks its property first, on the list's own page, then opens its value.
  const propertyPage = (beforeId?: string): AutomationActionTypePage => (type, { close, back }) => type === "edit_property" && editable.length
    ? <AutomationPropertyPick properties={unset()} onBack={back} onClose={close}
      onPick={property => { close(); addProperty(property, beforeId); }} /> : undefined;

  // A button's edit or archive can aim at the row it is on, "↗ 이 페이지"; an automation's
  // archive at the page that set it off, "↗ 페이지 실행", which a schedule has none of.
  const triggerDatabase = surface === "event_automation" && editsItsPage ? ownDatabaseId : undefined;
  const editThisPage = (action: PagesAutomationAction) => {
    const databaseId = buttonRowDatabase ?? (action.type === "archive_pages" ? triggerDatabase : undefined);
    return databaseId ? { chosen: action.target.type === "this_page", label: triggerDatabase ? t("databaseView:messageNames.triggerPage") : undefined,
      onPick: () => replace(action.id, aimEditPagesAtThisPage(action, databaseId)) } : undefined;
  };

  function addProperty(property: DbProperty, beforeId?: string) {
    const actions = currentActions();
    const insertion = beforeId ? actions.findIndex(action => action.id === beforeId) : actions.length;
    if (insertion < 0 || !allowedTypes.includes("edit_property")) return;
    const made = newAutomationEditorAction("edit_property", { properties, pages, views, database: ownDatabase }, bounds);
    if (made.type !== "edit_property") return;
    const action = { ...made, propertyId: property.id, value: defaultPropertyValue(property) };
    setMenuOpen(false);
    setMenuStart(undefined);
    const at = phone ? null : beforeId ? document.querySelector(`[data-automation-action="${CSS.escape(beforeId)}"]`) : addRef.current;
    // From "+ 작업 추가" it opens where the action list did (AutomationValuePopover).
    const anchor = at?.getBoundingClientRect() ?? null;
    if (anchor || buttonRowDatabase) {
      setPending({ action, beforeId, anchor, above: Boolean(anchor) && !beforeId && actionListAbove(anchor!, automationActionLines(automationActionParts(types))) });
      return;
    }
    const next = [...actions]; next.splice(insertion, 0, action);
    onChange(next);
    setEditing({ id: action.id, fresh: true, picking: false });
  }
  function setPendingValue(next: AutomationAction) {
    if (draft.current && next.type === "edit_property") setPending({ ...draft.current, action: next });
  }
  // However the draft's window closes — one option picked, "완료", Escape or a press outside — it makes its card where
  // it was asked for, "메모 지우기" with nothing chosen; only "←" takes it back. On a button that is the card for its
  // own row, more properties to go in it.
  function finishPending() {
    if (!draft.current) return;
    const { action, beforeId } = draft.current, actions = currentActions();
    const card: AutomationAction = buttonRowDatabase ? { id: action.id, type: "edit_pages", target: { type: "this_page", databaseId: buttonRowDatabase, filter: {} },
      changes: [{ propertyId: action.propertyId, value: action.value }] } : action;
    const insertion = beforeId ? actions.findIndex(({ id }) => id === beforeId) : -1;
    const next = [...actions]; next.splice(insertion < 0 ? actions.length : insertion, 0, card);
    setPending(null);
    warnEarlier(actions);
    added.current = card.id;
    latest.current.onChange(next);
  }
  async function copy(action: AutomationAction) {
    if (copying.current.has(action.id)) return;
    copying.current.add(action.id);
    const cloned = { ...structuredClone(action), id: newId() };
    try {
      if (cloned.type === "insert_blocks" && cloned.sourceBlockId && draftContext) {
        const roots = await draftContext.copyOnServer([cloned.sourceBlockId]);
        if (roots.length !== 1 || !draftContext.isCurrent()) return;
        cloned.sourceBlockId = roots[0];
      }
      const current = { ...latest.current, actions: currentActions() };
      const index = current.actions.findIndex(candidate => candidate.id === action.id);
      if (index < 0 || !editorContentEqual(current.actions[index], action)) {
        if (cloned.type === "insert_blocks" && cloned.sourceBlockId !== (action.type === "insert_blocks" ? action.sourceBlockId : undefined)
          && draftContext?.isCurrent()) draftContext.remove([cloned.sourceBlockId!]);
        return;
      }
      // A copy says what it lacks at once, its original as it was: it counts as saved,
      // and as dropped where its original is (droppedSteps).
      savedIds.add(cloned.id);
      if (dropped.current!.has(action.id)) dropped.current!.add(cloned.id);
      added.current = cloned.id;
      const next = [...current.actions]; next.splice(index + 1, 0, cloned); current.onChange(next);
    } catch (error) {
      draftContext?.moveContext?.onStatus?.(heldRefusalReason(error) || t("databaseView:automationCopyFailed"), "error");
    } finally {
      copying.current.delete(action.id);
    }
  }
  // An open card's value: in its window under the card on a desktop, in the card's own sheet on a phone.
  // An option list's window is 260 wide, another value's 266 (AutomationValuePopover).
  const wideFor = (propertyId: string | undefined) => !OPTION_TYPES.has(properties.find(property => property.id === propertyId)?.type ?? "");
  const inCardWindow = (content: React.ReactNode, wide: boolean) => !phone && cardAnchor
    ? <AutomationValuePopover anchor={cardAnchor} wide={wide} onClose={() => setEditing(null)}>{content}</AutomationValuePopover> : content;
  const head: AutomationCardHeadContext = { t, actions, properties, views, databases, ownDatabase, targets, databaseTitle, draftContext,
    savedIds, problemOf, shownProblem, goneTip, editThisPage, replace };
  const steps = useMemo(() => ({ actions, databaseTitle }), [actions, databaseTitle]);
  const pendingEditor = pending ? <AutomationEditPropertyEditor action={pending.action} number={actions.length + 1} properties={properties} pages={pages}
    surface={surface} variables={earlierAutomationVariables(actions, actions.length)} onChange={setPendingValue}
    onBack={() => { setPending(null); setMenuStart("edit_property"); setMenuOpen(true); }} onDone={finishPending} /> : null;
  // A step marked red by a dimmed save leaves the focus on that button (focusThroughWaits.ts).
  return <AutomationStepsContext value={steps}><div className={styles.root} data-refusals-keep-focus>
    <div className={styles.list}>
      {view.map((action, index) => {
        const remove = () => latest.current.onChange(withoutAutomationStep(currentActions(), action.id, savedIds));
        const place = { id: action.id, owner, index, count: actions.length, types, onMove: move, onRemove: remove,
          menu: (type: AutomationActionType, after: boolean, controls: { close(): void; back(): void }) => propertyPage(after ? actions[index + 1]?.id : action.id)(type, controls),
          onAdd: (type: AutomationActionType, after: boolean) => add(type, after ? actions[index + 1]?.id : action.id) };
        if (action.closed) return <AutomationClosedStep key={action.id} {...place} type={action.type} withoutEdit={action.closedWithoutEdit} />;
        // One that came in turned off: its settings aren't here until someone turns it on, or gives it theirs.
        if (heldStepOff(action)) return <AutomationHeldStep key={action.id} {...place} action={action}
          onFill={() => replace(action.id, { ...newAutomationEditorAction(action.type, { properties, pages, views, database: ownDatabase }, bounds), id: action.id })} />;
        // What a red card lacks: its head tips it, a red chip in it too (AutomationActionCard's problemTip).
        const markTip = automationMarkTip(t, problemOf(action));
        const edited = action.type === "edit_property" ? properties.find(property => property.id === action.propertyId) : undefined;
        // One setting a property the database deleted is a red card: its type's mark on red.
        const gone = action.type === "edit_property" && action.propertyId && !edited ? action.propertyId : null;
        const open = action.type === "edit_property" && editing?.id === action.id ? editing : null;
        // A page's button and a scheduled run have no page to take people from: their notification
        // goes to people picked, from the start, under "특정
        // 사용자에게 알림 보내기".
        const pickedOnly = action.type === "send_notification" && (surface === "page_button" || surface === "schedule_automation");
        // Its chip's kind is kept with the action (automationRecipientKindOf); one kept before that had words said people.
        const kind = action.type === "send_notification"
          ? pickedOnly ? "people" : automationRecipientKindOf(action) ?? (action.message.trim() || action.messageFormula ? "people" : null) : null;
        return <AutomationActionCard key={action.id} {...place} title={t(pickedOnly ? "databaseView:notifyPickedPeople" : labelKey(action.type))}
          icon={edited ? <span className={styles.actionIcon} data-tone="property"><EditPropertyCardMark property={edited} /></span>
            : gone ? <span className={styles.actionIcon} data-tone="red" data-gone aria-hidden="true">
              <GonePropertyGlyph propertyId={gone} fallback={<SlidersIcon size="small" />} /></span>
            : <AutomationActionIcon type={action.type} warn={markWarned(action)} tip={action.type === "edit_property" ? markTip : undefined} />}
          tip={gone ? t("databaseView:automationGonePropertyTip") : undefined} onEdit={gone ? () => undefined : undefined}
          problemTip={markWarned(action) ? markTip : undefined}
          {...automationCardHead(head, action, index, pickedOnly, kind)}
          sentence={action.type === "edit_property" ? <EditPropertySentence action={action} property={edited} properties={properties} surface={surface}
            fault={automationActionFormulaFault(action, properties, namesAt(index))}
            stepGone={automationActionStepGone(action, properties, namesAt(index))} /> : undefined}
          onOpen={gone ? () => {
            const card = document.querySelector<HTMLElement>(`[data-automation-action="${CSS.escape(action.id)}"]`);
            if (card) setGoneMenu({ id: action.id, propertyId: gone, anchor: card, opener: card.querySelector<HTMLElement>("[data-automation-action-open]") });
          } : action.type === "edit_property" ? () => {
            if (!phone) setCardAnchor(document.querySelector(`[data-automation-action="${CSS.escape(action.id)}"]`)?.getBoundingClientRect() ?? null);
            const picking = !edited || !isDatabaseAutomationEditableProperty(edited);
            // A formula's card opens its formula editor at once.
            setEditing(open ? null : { id: action.id, fresh: false, picking, formula: !picking && action.value.kind === "formula" });
          } : undefined}
          fixed={action.type === "set_page_icon"}
          // A step that comes once has no "복제" in its menu.
          onCopy={ONCE_TYPES.has(action.type) ? undefined : () => void copy(action)}>
          {action.type === "edit_property" ? open ? open.formula ? <AutomationValueFormula action={action} properties={properties} pages={pages}
            names={automationFormulaNames(t, { surface, variables: earlierAutomationVariables(actions, index), properties })} anchor={phone ? null : cardAnchor}
            onChange={next => replace(action.id, next)} onClose={() => setEditing(null)} />
          : inCardWindow(open.picking ? <div className={editStyles.editor} data-automation-value-window>
            <AutomationPropertyPick properties={unset(action.id)} onClose={() => setEditing(null)}
              onBack={() => { if (open.fresh) remove(); setEditing(null); }}
              onPick={property => {
                replace(action.id, { ...action, propertyId: property.id, value: defaultPropertyValue(property) });
                setEditing({ ...open, picking: false });
              }} />
          </div> : <AutomationEditPropertyEditor action={action} number={index + 1} properties={properties} pages={pages} surface={surface}
            variables={earlierAutomationVariables(actions, index)} onChange={next => replace(action.id, next)}
            onBack={open.fresh ? () => setEditing({ ...open, picking: true }) : undefined} onDone={() => setEditing(null)} />,
          open.picking || wideFor(action.propertyId)) : null
            : action.type === "open_page" || action.type === "open_form" || action.type === "open_url" ? null
            // Until it has a data source, the card is its head alone, a notification's until it names whom, a Slack post's
            // until it has a channel (or words already).
            : action.type === "add_page" && !action.databaseId || action.type === "edit_pages" && !action.target.databaseId || action.type === "archive_pages" ? null
            : action.type === "send_notification" && !kind || action.type === "send_slack" && !action.channelId && !automationMessageWritten(action) ? null
            : <AutomationActionFields action={action} index={index} surface={surface} properties={properties}
              propertyLabels={propertyLabels} draftContext={draftContext} draftOwnerId={draftOwnerId} pages={pages} databases={databases} apps={apps}
              targets={targets} saved={savedIds.has(action.id)} variables={earlierAutomationVariables(actions, index)} recipientKind={kind}
              variableNames={automationVariableNamesOf(actions)}
              onChange={next => replace(action.id, next)} />}
        </AutomationActionCard>;
      })}
    </div>
    {goneMenu ? <GonePropertyMenu anchor={goneMenu.anchor} opener={goneMenu.opener} propertyId={goneMenu.propertyId} deleteLabel={t("databaseView:automationDeleteAction")}
      onClose={() => setGoneMenu(null)}
      onDelete={() => latest.current.onChange(currentActions().filter(candidate => candidate.id !== goneMenu.id))} /> : null}
    {pendingEditor && pending?.anchor ? <AutomationValuePopover anchor={pending.anchor} above={pending.above} wide={wideFor(pending.action.propertyId)}
      onClose={finishPending}>{pendingEditor}</AutomationValuePopover> : pendingEditor}
    <div ref={addRef} className={styles.addWrap}>
      <AddActionMenu open={menuOpen} onOpenChange={(open) => { setMenuOpen(open); if (!open) setMenuStart(undefined); }} disabled={false} page={propertyPage()}
        startPage={menuStart}
        buttonLabel={t((phone || newWhenEmpty) && !actions.length ? "databaseView:automationNewAction" : "databaseView:addAction")} types={types} onAdd={add} />
      {/* Five webhooks at most: told when one is left, and why none is offered after. */}
      {webhookCount >= MAX_WEBHOOK_ACTIONS - 1 && automationActionTypesForSurface(surface).includes("send_webhook") ? (
        <p data-automation-webhooks-capacity={webhookCount >= MAX_WEBHOOK_ACTIONS ? "full" : "near"}>
          {t(webhookCount >= MAX_WEBHOOK_ACTIONS ? "databaseView:webhooksFull" : "databaseView:webhooksNear",
            { count: Math.min(webhookCount, MAX_WEBHOOK_ACTIONS), limit: MAX_WEBHOOK_ACTIONS })}
        </p>
      ) : null}
    </div>
  </div></AutomationStepsContext>;
}

function AddActionMenu({ open, onOpenChange, disabled, buttonLabel, types, page, startPage, onAdd }: {
  open: boolean; onOpenChange(open: boolean): void; disabled: boolean; buttonLabel: string;
  types: { type: AutomationActionType; label: string }[]; page?: AutomationActionTypePage; startPage?: AutomationActionType;
  onAdd(type: AutomationActionType): void;
}) {
  const buttonRef = useRef<HTMLButtonElement>(null);
  return <>
    <button ref={buttonRef} type="button" className={styles.addButton} aria-expanded={open} aria-haspopup="menu"
      disabled={disabled} onClick={() => onOpenChange(!open)}>
      <Plus size="regular" aria-hidden="true" />{buttonLabel}
    </button>
    {open ? <AutomationActionTypeMenu trigger={buttonRef} types={types} page={page} startPage={startPage} onAdd={onAdd}
      onClose={() => onOpenChange(false)} /> : null}
  </>;
}
