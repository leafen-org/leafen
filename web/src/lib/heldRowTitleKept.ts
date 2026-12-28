import { loadSession } from "./authSessionStore";
import { saveLeftRowTitleBy } from "./heldInPlace";
import { newId } from "./ids";
import { holdingTyping } from "./pageTitleFocus";
import { sendRowValues } from "./rowValuesKept";
import { rowValueRecord, typedDraftsKept } from "./typedDraftSender";

/*
 * What is typed while a new row opens at its title is held in a field of its
 * own (pageTitleFocus.ts) and played into the title once the title takes the
 * caret; typed there, each key is kept on this device (typedDraftSender.ts).
 * Held, it was kept nowhere: a browser killed meanwhile left the row, made at
 * once (rowMadeHere.ts), without the title typed for it (2026-12-14, a slow
 * device: "Hello" typed as "새로 만들기" opened its row's page and the browser
 * killed 50 ms on, 2 in 2). So what is held for a row made while typing is
 * held is kept, at each letter, as the row's title typed — once the page its
 * making goes to is known, behind which it goes as a title typed in the row's
 * field does — till the title takes it and keeps its own keys in its place,
 * or, held for nothing (the row not opening), a while after it is let go. Its
 * title gone before it took it, it goes from here (sendHeldRowTitle).
 */

// The hold's own field, as pageTitleFocus.ts marks it.
const HOLD = "[data-new-page-typing-hold]";
// How long what was held for the row stays kept once the hold is let go: the title plays it a letter a turn and keeps
// its own keys over it; held for nothing, it goes. And how long a hold may take to begin after the row is made.
const LET_GO_AFTER_MS = 5_000;
const BEGIN_WITHIN_MS = 5_000;

type Held = { rowId: string; propertyId: string; pageId?: string; mutationId: string; field: Element | null; turn: number; keep(): void; stop(): void };
let held: Held | null = null;

/**
 * A row made here (makeRowHere), its title property `propertyId`: while
 * typing is held as it is made, what is held is kept as its title typed.
 */
export function keepHeldTypingAsTitle(rowId: string, propertyId: string | undefined) {
  if (!propertyId || typeof document === "undefined" || !holdingTyping()) return;
  held?.stop();
  const own: Held = { rowId, propertyId, mutationId: newId(), field: null, turn: 0, keep: () => undefined, stop: () => undefined };
  const keepNow = own.keep = () => {
    if (held !== own) return;
    const field = document.querySelector(HOLD);
    // Another hold begun since is for something else.
    if (own.field && field !== own.field) return finish();
    if (!(field instanceof HTMLTextAreaElement)) return;
    own.field = field;
    const drafts = typedDraftsKept(), title = field.value.split("\n")[0];
    if (!drafts || !own.pageId) return;
    // Taken back to nothing, what was kept of it goes.
    if (!title) {
      if (own.turn) void drafts.settle(rowValueRecord(rowId, propertyId), own.turn).catch(() => undefined);
      own.turn = 0;
      return;
    }
    own.turn = drafts.keep({ recordKey: rowValueRecord(rowId, propertyId), kind: "rowValue", hostPageId: own.pageId, mutationId: own.mutationId,
      row: { rowId, propertyId, type: "title" }, value: { title }, base: { type: "title", value: "" } });
  };
  // Read once the event's own handlers put the letter in: a letter put in with no key reaches the field so (holdTypingAfterPress.ts).
  const afterEvent = () => queueMicrotask(keepNow);
  const gone = new MutationObserver(() => { if (own.field && !own.field.isConnected) finish(); });
  // A press elsewhere ends it: what is typed next may be for what that press makes, held in the same field.
  const pressed = (press: PointerEvent) => { if (press.isTrusted && press.target !== own.field) finish(); };
  const notBegun = window.setTimeout(() => { if (!own.field) finish(); }, BEGIN_WITHIN_MS);
  function finish() {
    own.stop();
    const drafts = typedDraftsKept(), turn = own.turn;
    if (drafts && turn) window.setTimeout(() => void drafts.settle(rowValueRecord(rowId, own.propertyId), turn).catch(() => undefined), LET_GO_AFTER_MS);
  }
  own.stop = () => {
    document.removeEventListener("beforeinput", afterEvent, true);
    document.removeEventListener("input", afterEvent, true);
    document.removeEventListener("pointerdown", pressed, true);
    gone.disconnect();
    window.clearTimeout(notBegun);
    if (held === own) held = null;
  };
  document.addEventListener("beforeinput", afterEvent, true);
  document.addEventListener("input", afterEvent, true);
  document.addEventListener("pointerdown", pressed, true);
  gone.observe(document.body, { childList: true });
  held = own;
}

/** The page the making of a row made here goes to (rowsMadeBy): what is held for its title goes behind it. */
export function heldTitleGoesTo(rowId: string, pageId: string) {
  if (held?.rowId !== rowId || held.pageId) return;
  held.pageId = pageId;
  held.keep();
}

/** Keeps what is held for the empty title of a row there already, its page opened, the same (DatabaseRowPage). */
export function keepHeldTypingOnRow(rowId: string, propertyId: string, pageId: string) {
  if (held?.rowId === rowId) return;
  keepHeldTypingAsTitle(rowId, propertyId);
  heldTitleGoesTo(rowId, pageId);
}

/** The title what is held is for is gone from the screen: it is saved as the title typed, behind the row's making. */
function sendHeldRowTitle() {
  const own = held, session = loadSession(), drafts = typedDraftsKept();
  const title = own?.field instanceof HTMLTextAreaElement ? own.field.value.split("\n")[0] : "";
  if (!own || !session || !title.trim()) return false;
  own.stop();
  void sendRowValues(session, own.rowId, { mutationId: own.mutationId, values: { [own.propertyId]: { type: "title", value: title } },
    expected: { [own.propertyId]: { type: "title", value: "" } } }, own.pageId).catch(() => undefined)
    .then(() => (own.turn ? drafts?.settle(rowValueRecord(own.rowId, own.propertyId), own.turn) : undefined)).catch(() => undefined);
  return true;
}
saveLeftRowTitleBy(sendHeldRowTitle);
