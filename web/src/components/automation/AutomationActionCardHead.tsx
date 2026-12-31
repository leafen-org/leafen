import type { ReactNode } from "react";
import type { TFunction } from "i18next";
import type { NativeEditorGraphAdapter } from "@/components/editor/editorRuntimeTypes";
import type { AutomationAction, DbProperty, DbView, Page } from "@/lib/types";
import { AutomationInsertionPosition } from "./AutomationInsertionPosition";
import { AutomationEditPagesScope, retargetEditPages, type PagesAutomationAction } from "./AutomationEditPagesFields";
import { AutomationTargetDatabasePicker } from "./AutomationTargetDatabasePicker";
import { AutomationOpenTargetPicker } from "./AutomationOpenTargetPicker";
import { AutomationOpenInChip } from "./AutomationOpenInChip";
import { AutomationSlackChannelChip } from "./AutomationSlackChannelChip";
import { AutomationAddPageTemplate } from "./AutomationAddPageFields";
import { AutomationRecipientKindChip, automationRecipientsOfKind, type AutomationRecipientKind } from "./AutomationRecipientKind";
import { addedPageStepDropped, earlierAddedPages, editStepChoices } from "./automationStepResults";
import type { useAutomationTargetDatabases } from "./automationTargetDatabases";
import { type AutomationCardHeading } from "./AutomationActionCard";

// Where a heading's chip sits in its sentence, each language's word order
// being its own ("{{target}}에 페이지 추가", "Add page to {{target}}").
const CHIP = "\u0000", SECOND = "\u0001";
// A card's database chip leads its sentence till a database is chosen and then
// stands after the pages' chip: one chip in either place, so the list it opened
// gives the focus back to it as it closes, not to the words beside it.
const DATABASE_CHIP = "database";
const headingAround = (sentence: string): AutomationCardHeading => {
  const [before = "", first, after = "", , end = ""] = sentence.split(/([\u0000\u0001])/);
  return { before: before.trim(), after: after.trim(), end: end.trim(), secondFirst: first === SECOND };
};

/** What a card's head needs of its editor (AutomationActionEditor). */
export type AutomationCardHeadContext = {
  t: TFunction;
  actions: readonly AutomationAction[];
  properties: DbProperty[];
  views: DbView[];
  databases: Page[];
  ownDatabase?: Page;
  targets: ReturnType<typeof useAutomationTargetDatabases>;
  databaseTitle(databaseId: string): string;
  draftContext?: NativeEditorGraphAdapter;
  savedIds: ReadonlySet<string>;
  problemOf(action: AutomationAction): string | null;
  shownProblem(action: AutomationAction): string | null;
  /** What a data source chosen and gone since says. */
  goneTip: string;
  editThisPage(action: PagesAutomationAction): { chosen: boolean; onPick(): void; label?: string } | undefined;
  replace(actionId: string, next: AutomationAction): void;
};

/**
 * A card's head as it reads (AutomationActionCard's prefix, suffix and
 * heading): its chips before and after its words, the words around them.
 * pickedOnly: a page's button's notification, to people picked from the start;
 * kind: a notification's chip's.
 */
export function automationCardHead(context: AutomationCardHeadContext, action: AutomationAction, index: number,
  pickedOnly: boolean, kind: AutomationRecipientKind | null): { prefix?: ReactNode; suffix?: ReactNode; heading?: AutomationCardHeading } {
  const { t, actions, properties, views, databases, ownDatabase, targets, databaseTitle, draftContext, savedIds,
    problemOf, shownProblem, goneTip, editThisPage, replace } = context;
  const number = index + 1;
  // An edit naming an add step that isn't before it reads as one with no data source chosen, its scope too:
  // "페이지 전체 ⌄ 편집 데이터 소스 선택 ⌄ 에서", its changes under it.
  const unsetEdit = action.type === "edit_pages" && addedPageStepDropped(actions, index)
    ? { ...action, target: { type: "database" as const, databaseId: "", filter: {} } } : undefined;
  const prefix = action.type === "insert_blocks" ? <AutomationInsertionPosition action={action} number={number} onChange={next => replace(action.id, next)} />
    // A chosen database's edit reads "[작업 전체 ⌄] 편집 [T ⌄] 에서".
    // An archive's reads "보관 [페이지 전체 ⌄] [T ⌄] 에서".
    : unsetEdit ? <AutomationEditPagesScope action={unsetEdit} number={number} properties={properties} onChange={() => undefined} />
    : (action.type === "edit_pages" || action.type === "archive_pages") && action.target.type === "database" && action.target.databaseId
      ? <AutomationEditPagesScope action={action} number={number} properties={properties}
        targets={targets} context={draftContext} onChange={next => replace(action.id, next)} />
      : action.type === "add_page" || action.type === "edit_pages" || action.type === "archive_pages" ? <AutomationTargetDatabasePicker key={DATABASE_CHIP} number={number}
        warnEmpty={savedIds.has(action.id) && problemOf(action) !== null} invalidTip={goneTip}
        value={action.type === "add_page" ? action.databaseId : action.target.databaseId} databases={databases}
        targets={targets.targets} search={targets.search} thisPage={action.type === "add_page" ? undefined : editThisPage(action)}
        steps={action.type === "edit_pages" ? editStepChoices(actions, index, action, next => replace(action.id, next)) : undefined}
        onChange={databaseId => replace(action.id, action.type === "add_page" ? { ...action, databaseId } : retargetEditPages(action, databaseId))} />
      : action.type === "open_page" || action.type === "open_form" || action.type === "open_url"
        ? <AutomationOpenTargetPicker action={action} number={number} views={views} database={ownDatabase}
          steps={earlierAddedPages(actions, index)} databaseTitle={databaseTitle}
          warn={savedIds.has(action.id) && problemOf(action) !== null}
          onChange={next => replace(action.id, next)} />
      : action.type === "send_slack" ? <AutomationSlackChannelChip connectionId={action.connectionId} channelId={action.channelId} number={number}
        warn={shownProblem(action) !== null} workspaceId={draftContext?.workspaceId}
        onChoose={(connectionId, channelId) => replace(action.id, { ...action, connectionId, channelId })} />
      : action.type === "send_notification" && !pickedOnly ? <AutomationRecipientKindChip kind={kind} number={number}
        warn={!kind && savedIds.has(action.id)} onChoose={next => replace(action.id, automationRecipientsOfKind(action, next))} />
      : undefined;
  const pagesOfDatabase = (action.type === "edit_pages" || action.type === "archive_pages")
    && Boolean(unsetEdit || action.target.type === "database" && action.target.databaseId);
  const opensInPlace = action.type === "open_page" && Boolean(action.pageId || action.target || action.openIn) || action.type === "open_form" && Boolean(action.viewId);
  const suffix = action.type === "add_page" && action.databaseId ? <AutomationAddPageTemplate action={action} number={number}
    templates={targets.targets[action.databaseId]?.templates} onChange={next => replace(action.id, next)} />
    : pagesOfDatabase ? <AutomationTargetDatabasePicker key={DATABASE_CHIP} number={number} warnEmpty={savedIds.has(action.id) && (!unsetEdit || problemOf(action) !== null)} invalidTip={goneTip}
        value={unsetEdit ? "" : action.target.databaseId} databases={databases}
        targets={targets.targets} search={targets.search} thisPage={editThisPage(action)}
        steps={action.type === "edit_pages" ? editStepChoices(actions, index, action, next => replace(action.id, next)) : undefined}
        onChange={databaseId => replace(action.id, retargetEditPages(action, databaseId))} />
      : opensInPlace ? <AutomationOpenInChip value={action.openIn} number={number} onChange={openIn => replace(action.id, { ...action, openIn })} /> : undefined;
  const heading: AutomationCardHeading | undefined = pagesOfDatabase
    ? headingAround(t(`databaseView:actionHeadings.${action.type === "edit_pages" ? "edit_pages_in" : "archive_pages_in"}`, { target: CHIP, database: SECOND }))
    : opensInPlace ? headingAround(t("databaseView:actionHeadings.open_in", { target: CHIP, place: SECOND }))
    : action.type === "add_page" || action.type === "edit_pages" || action.type === "archive_pages" || (action.type === "send_notification" && !pickedOnly)
    ? headingAround(t(action.type === "add_page" && targets.targets[action.databaseId]?.tasks ? "databaseView:actionHeadings.add_task" : `databaseView:actionHeadings.${action.type}`, { target: CHIP }))
    : action.type === "open_page" || action.type === "open_form" || action.type === "open_url"
      ? headingAround(t("databaseView:actionHeadings.open", { target: CHIP }))
      : action.type === "send_slack" ? headingAround(t("databaseView:actionHeadings.send_slack", { target: CHIP })) : undefined;
  return { prefix, suffix, heading: heading && action.type === "add_page" ? { ...heading, close: true } : heading };
}
