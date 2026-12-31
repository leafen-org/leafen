import { i18next } from "@/i18n";
import { graphWireErrorCodes } from "@/contentGraphWire.generated";
import { interactiveAutomationErrorCodes, type InteractiveAutomationExecuteResponse, type InteractiveAutomationOutcome } from "@/interactiveAutomationWire.generated";
import type {
  ButtonClientOutcome,
  ButtonConfirmationChallenge,
  ButtonLeftPages,
  ExecuteDatabaseButtonResult,
  ExecutePageButtonResult,
} from "./buttonExecutionContract";
import { LeafenApiError } from "@/apiTransport";
import { formPeekHref, inlineDatabasePeekHref, pagePeekHref } from "./pagePeek";
import { rememberInlineDatabaseAddress } from "./inlineDatabaseAddress";
import { formHref } from "./formViewModel";
import { pageHref } from "./navigation";
import { languageIntlLocale } from "@/lib/i18n";

const MAX_BUTTON_CLIENT_OUTCOMES = 20;

export interface ButtonOutcomeDispatcher {
  navigate: (href: string) => void;
  focusBlock?: (outcome: ButtonClientOutcome) => void;
  openExternal?: (url: string) => void;
}

function openPublicHttpUrl(url: string) {
  let target: URL;
  try {
    target = new URL(url);
  } catch {
    return;
  }
  if (target.protocol !== "http:" && target.protocol !== "https:") return;
  window.open(target.toString(), "_blank", "noopener,noreferrer");
}

/**
 * A run whose first step opens a link opens it at the press, inside the
 * press itself — the link first, its notice after: a browser lets a page open a tab only for a moment after a
 * press, so a link opened once the server answered a run of several seconds
 * was blocked without a word. Its link is the only one a run opens, as only
 * a first step may open one; the server's answer then opens it no more
 * (dispatchButtonClientOutcomes' `openedAtPress`).
 */
export function openButtonLinkAtPress(
  actions: readonly { type: string; url?: string }[] | undefined,
  openExternal: (url: string) => void = openPublicHttpUrl,
): boolean {
  const link = buttonFirstLink(actions);
  if (!link) return false;
  openExternal(link);
  return true;
}

/** The link a button's first step opens, if it opens one: what its card shows as the pointer rests on it (ButtonLinkPreview). */
export function buttonFirstLink(actions: readonly { type: string; url?: string }[] | undefined): string | undefined {
  const first = actions?.[0];
  return first?.type === "open_url" && first.url?.trim() ? first.url.trim() : undefined;
}

export function dispatchButtonClientOutcomes(
  outcomes: readonly ButtonClientOutcome[],
  dispatcher: ButtonOutcomeDispatcher,
  /** Its link was opened at the press (openButtonLinkAtPress). */
  openedAtPress = false,
) {
  if (outcomes.length > MAX_BUTTON_CLIENT_OUTCOMES) return;
  let linkOpened = openedAtPress;
  for (const outcome of outcomes) {
    if (outcome.type === "focus_block" && outcome.blockId) {
      dispatcher.focusBlock?.(outcome);
      continue;
    }
    if (outcome.type === "open_page" && outcome.pageId) {
      // Over the page unless it says otherwise, the button's page staying
      // behind it; a database a page holds (containerId) opens alone, at its
      // own address or over the page.
      const mode = outcome.openIn === "side_peek" ? "side" : "center";
      if (outcome.containerId) rememberInlineDatabaseAddress(outcome.containerId, outcome.pageId);
      dispatcher.navigate(outcome.containerId ? outcome.openIn === "full_page" ? pageHref(outcome.containerId)
        : inlineDatabasePeekHref(outcome.pageId, outcome.containerId, mode)
        : outcome.openIn === "full_page" ? pageHref(outcome.pageId) : pagePeekHref(outcome.pageId, mode));
      continue;
    }
    if (outcome.type === "open_form" && outcome.databaseId && outcome.viewId) {
      // Its answer page: beside the page, over it — the default — or in its place; one that
      // takes no answers of theirs says so over the page.
      dispatcher.navigate(outcome.openIn === "full_page" && outcome.formToken ? formHref(outcome.formToken)
        : formPeekHref(outcome.formToken ?? "", outcome.openIn === "side_peek" ? "side" : "center"));
      continue;
    }
    if (outcome.type === "open_url" && outcome.url) {
      if (linkOpened) { linkOpened = false; continue; }
      (dispatcher.openExternal ?? openPublicHttpUrl)(outcome.url);
    }
  }
}

/**
 * What a run's notice offers after its words. A run that took the person
 * somewhere — a page, a form or a link it opened — offers no undo: what it
 * changed is read where it led them, not taken back from a notice left
 * behind. One that opened a page offers no way to the first page it changed
 * either, that page's place being taken by the one it opened.
 */
export function buttonRunNoticeOffers(outcomes: readonly ButtonClientOutcome[], openedAtPress = false) {
  const opened = openedAtPress || outcomes.some((outcome) => outcome.type === "open_page" || outcome.type === "open_form" || outcome.type === "open_url");
  return { open: !outcomes.some((outcome) => outcome.type === "open_page"), undo: !opened };
}

const WIRE_OUTCOME_TYPES: Record<InteractiveAutomationOutcome["type"], ButtonClientOutcome["type"]> = {
  openPage: "open_page", openForm: "open_form", openUrl: "open_url",
};

// A run that asks first: the server's question and the token that answers it.
function confirmationFromWire(response: InteractiveAutomationExecuteResponse, executionId: string): ButtonConfirmationChallenge | null {
  const asked = response.confirmation;
  return asked ? {
    executionId: response.executionId ?? executionId,
    replayed: response.receipt?.duplicate === true,
    insertedBlockIds: (response.effects?.blocks ?? []).map(({ id }) => id),
    createdPageIds: (response.effects?.pages ?? []).map(({ id }) => id),
    editedPageIds: (response.effects?.edited ?? []).map(({ id }) => id),
    tasks: response.effects?.tasks === true,
    clientOutcomes: outcomesFromWire(response.outcomes),
    canUndo: response.canUndo,
    unsent: response.unsent ?? [],
    confirmationRequired: true,
    confirmationToken: asked.token,
    confirmations: [{ actionId: "", title: asked.title, message: asked.message, messageSpans: asked.messageSpans,
      confirmLabel: asked.confirmLabel, cancelLabel: asked.cancelLabel }],
  } : null;
}

function outcomesFromWire(outcomes: readonly InteractiveAutomationOutcome[] = []): ButtonClientOutcome[] {
  return outcomes.flatMap((outcome) => {
    const type = WIRE_OUTCOME_TYPES[outcome.type];
    return type ? [{ actionId: "", type, pageId: outcome.pageId, databaseId: outcome.databaseId, viewId: outcome.viewId,
      containerId: outcome.containerId, url: outcome.url, openIn: outcome.openIn, formToken: outcome.formToken }] :
      [];
  });
}

/** A database button's run as its cell takes it: a question to answer, or done with what to open. */
export function databaseButtonResultFromWire(response: InteractiveAutomationExecuteResponse, executionId: string): ExecuteDatabaseButtonResult {
  return confirmationFromWire(response, executionId) ?? {
    executionId: response.executionId ?? executionId,
    replayed: response.receipt?.duplicate === true,
    createdPages: [],
    updatedPages: [],
    clientOutcomes: outcomesFromWire(response.outcomes),
    notice: {
      createdPageIds: (response.effects?.pages ?? []).map(({ id }) => id),
      editedPageIds: (response.effects?.edited ?? []).map(({ id }) => id),
      tasks: response.effects?.tasks === true,
      canUndo: response.canUndo === true,
      unchanged: response.effects?.unchanged === true,
      unsent: response.unsent ?? [],
      left: response.effects?.left ?? [],
    },
  };
}

/** A page button's run as its block takes it: a question to answer, or done with what it added and what to open. */
export function pageButtonResultFromWire(response: InteractiveAutomationExecuteResponse, executionId: string): ExecutePageButtonResult {
  return confirmationFromWire(response, executionId) ?? {
    executionId: response.executionId ?? executionId,
    replayed: response.receipt?.duplicate === true,
    insertedBlockIds: (response.effects?.blocks ?? []).map(({ id }) => id),
    createdPageIds: (response.effects?.pages ?? []).map(({ id }) => id),
    editedPageIds: (response.effects?.edited ?? []).map(({ id }) => id),
    tasks: response.effects?.tasks === true,
    clientOutcomes: outcomesFromWire(response.outcomes),
    canUndo: response.canUndo,
  };
}

/** A definite rejection allows a new click; an uncertain delivery keeps its ID. */
/** Whether the server would not run a button's actions as they are set: one to fix in its settings. */
export function buttonActionsRefused(error: unknown): boolean {
  return error instanceof LeafenApiError && error.code === interactiveAutomationErrorCodes.invalid;
}

/** Whether a rule its actions pick pages by is on a property whose type
 * changed since, and is to be chosen again: run, it could take in pages it
 * never did (database_property_conversion_within.go). */
export function buttonRulesAgain(error: unknown): boolean {
  return error instanceof LeafenApiError && error.code === interactiveAutomationErrorCodes.chooseAgain;
}

/** Whether what a button's action names — a database, a page, a template —
 * is not here: one brought back alone from an archive points outside it
 * (2026-11-13: it said only that the button didn't run). Fixed in its settings. */
export function buttonTargetMissing(error: unknown): boolean {
  return error instanceof LeafenApiError && error.code === interactiveAutomationErrorCodes.notFound;
}

/** Whether a button's step uses a property closed to who pressed it: theirs to ask for, not the button's to fix. */
export function buttonPropertyClosed(error: unknown): boolean {
  return error instanceof LeafenApiError && (error.code === interactiveAutomationErrorCodes.propertyHidden
    || error.code === graphWireErrorCodes.propertyAccessDenied);
}

/** Whether a button isn't theirs to run as it is: what they lack for it says why (lib/buttonsRefused.ts). */
export function buttonNotAllowed(error: unknown): boolean {
  return error instanceof LeafenApiError && error.code === interactiveAutomationErrorCodes.notAllowed;
}

/** Whether a button did nothing, each page it was to edit being one they only read. */
export function buttonPagesReadOnly(error: unknown): boolean {
  return error instanceof LeafenApiError && error.code === graphWireErrorCodes.rowAccessDenied;
}

export function buttonExecutionCanRestart(error: unknown): boolean {
  return error instanceof LeafenApiError && error.status >= 400 && error.status < 500;
}

/**
 * What a button's run made and changed:
 * "1개의 작업이 생성되었습니다. 및 25개의 작업이 편집되었습니다." — pages
 * where they are not all tasks — or nothing when it touched no page. Edits
 * that left every page as it was (`unchanged`) say only that it ran (a tag
 * set to what every row held already). The pages it left as they were, not
 * the presser's to change so, are said after that, or alone.
 */
export function buttonRunNoticeText(created: number, edited: number, tasks: boolean, unchanged = false, left: ButtonLeftPages = []) {
  const noun = tasks ? "Tasks" : "Pages";
  const parts = [
    created ? i18next.t(`blockItem:button.created${noun}`, { count: created }) : "",
    edited ? i18next.t(`blockItem:button.edited${noun}`, { count: edited }) : "",
  ].filter(Boolean);
  const did = !parts.length ? unchanged ? i18next.t("blockItem:button.ran") : ""
    : new Intl.ListFormat(languageIntlLocale(i18next.language), { type: "conjunction" }).format(parts);
  const counts = new Map<ButtonLeftPages[number]["reason"], number>();
  for (const { reason, count } of left) counts.set(reason, (counts.get(reason) ?? 0) + count);
  return [did, ...[...counts].map(([reason, count]) => i18next.t(LEFT_PAGES_SAID[reason], { count }))].filter(Boolean).join(" ");
}

const LEFT_PAGES_SAID = {
  read_only: "blockItem:button.leftReadOnly", guest: "blockItem:button.leftGuest",
} as const satisfies Record<ButtonLeftPages[number]["reason"], string>;
