import type { InteractiveAutomationExecuteInput } from "@/interactiveAutomationWire.generated";
import { LeafenApiError } from "@/apiTransport";
import { i18next } from "@/i18n";
import { newId } from "@/lib/ids";
import { buttonRunNoticeText } from "@/lib/buttonExecution";
import type { ButtonLeftPages } from "@/lib/buttonExecutionContract";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { noteServerCopiedWords } from "@/lib/serverCopiedWords";
import { editorDescendantIds } from "./editorBlockIndex";
import { peekPageOwningCommands } from "./editorScope";
import { adoptNativeEditorCommandBlocks } from "./nativeEditorCommandSteps";
import { nativeEditorScope } from "./nativeEditorUndoScopes";
import { historyPageOf, notePageHistoryStep, requestPageUndo } from "./pageUndo";

// A button's run is one step of the history ⌘Z takes from, from its press: all it did — pages edited, added, archived or
// given an icon, blocks put on the page — goes back at one ⌘Z and is done again at one ⌘⇧Z, its notice there still or
// gone. Before, ⌘Z after a press took back what was done before it, the button's own settings letter by letter.

export type ButtonTurnInput = Pick<InteractiveAutomationExecuteInput, "undo" | "redo" | "keepBlocks">;

/** Blocks a run put on the page, by its history: those in no other of them. */
type RunBlocks = { scope: string; top: readonly string[] };

export type ButtonRunStep = {
  /**
   * The run is over. `undoable`: it did something a ⌘Z can take back, and `others` is whether that is more than the
   * blocks it put on the page, which the page's history takes away and brings back itself once it has them.
   */
  done(undoable: boolean, blocks?: RunBlocks, others?: boolean): Promise<void>;
  /** It stops to ask first: a ⌘Z meanwhile takes nothing, and one that waited for it is let go. */
  asks(): void;
  /** Its notice's "실행 취소": the run is taken back as ⌘Z does, whatever was done since staying. False where it wasn't. */
  takeBack(): Promise<boolean>;
};

// A page takes in what the server put on it as it hears of it, or once it is read again.
const COMES_WITHIN_MS = 3_000;

/**
 * Notes a run as it is pressed. `pageId`: the page its button is on, or whose database holds it; `turn` has the server
 * take it back or do it again, the page read after, and gives the pages it left as they were, not the person's to change
 * so; `busy` shows the button at work meanwhile, from the key on.
 */
export function noteButtonRun({ pageId, turn, busy, notify }: {
  pageId: string;
  turn(input: ButtonTurnInput): Promise<ButtonLeftPages | undefined>;
  busy(on: boolean): void;
  notify(message: string, tone: "default" | "error"): void;
}): ButtonRunStep {
  const key = `button-run:${newId()}`;
  let blocks: RunBlocks | undefined, others = true, ownBlocks = false, over = false, stands = true, asking = false;
  let settle: (landed: boolean) => void = () => {}, landing = new Promise<boolean>((resolve) => { settle = resolve; });

  // Taken by the history, or, the run no step of it any more, by its notice alone.
  const go = async (forward: boolean, alone = false): Promise<boolean> => {
    const theirs = ownBlocks && !alone;
    // Words that came after their blocks did.
    if (theirs && blocks && !forward) noteWords(blocks);
    // Blocks and nothing else: the page's history has all of it.
    if (theirs && !others) { stands = forward; return true; }
    busy(true);
    try {
      const left = await turn(forward ? { redo: true } : { undo: true, ...(theirs ? { keepBlocks: true } : {}) });
      stands = forward;
      if (left?.length) notify(buttonRunNoticeText(0, 0, false, false, left), "default");
      return true;
    } catch (error) {
      const held = heldRefusalReason(error), refused = !held && error instanceof LeafenApiError && error.status >= 400 && error.status < 500;
      notify(held || i18next.t(`blockItem:button.${forward ? "redo" : "undo"}${refused ? "Refused" : "Unreached"}`), "error");
      // Refused for good, it is no step to take: the next ⌘Z goes on to what was done before it.
      if (refused) noted?.drop();
      return false;
    } finally { busy(false); }
  };
  const step = async (forward: boolean) => {
    if (asking || !await landing || !await go(forward)) return false;
    // Blocks the server took away itself are none it brings back.
    if (blocks && !ownBlocks) noted?.drop();
    return true;
  };
  const peek = peekPageOwningCommands(), history = peek && peek !== pageId ? peek : historyPageOf(pageId);
  const noted = notePageHistoryStep(pageId, key, step, history);

  return {
    async done(undoable, made, more = true) {
      if (over) return;
      over = true;
      asking = false;
      if (!undoable) { settle(false); noted?.drop(); return; }
      [blocks, others] = [made?.top.length ? made : undefined, more];
      if (blocks) ownBlocks = await takenIn(blocks, key);
      settle(true);
    },
    asks() {
      asking = true;
      settle(false);
      landing = new Promise<boolean>((resolve) => { settle = resolve; });
    },
    async takeBack() {
      // Taken back by ⌘Z already, its notice still up.
      if (!stands || !over && !asking) return false;
      // The last thing done: the ⌘Z itself, a ⌘⇧Z doing it again.
      if (over && noted?.latest() && history && requestPageUndo(history)) return true;
      if (!await go(false, true)) return false;
      noted?.drop(over && !blocks);
      return true;
    },
  };
}

/** The page's history takes the run's blocks in with its step, once the page has them; whether it did. */
async function takenIn(blocks: RunBlocks, key: string) {
  for (const until = performance.now() + COMES_WITHIN_MS; performance.now() < until;) {
    // A ⌘Z pressed already waits for them, the run its history's step still.
    const history = nativeEditorScope(blocks.scope);
    if (!history?.holds(key)) return false;
    if (adoptNativeEditorCommandBlocks(blocks.scope, key, blocks.top)) {
      noteWords(blocks);
      return true;
    }
    // Here, but with something done since: they stay the server's to take away.
    const here = new Set(history.adapter?.().graph.blocks.map(({ id }) => id));
    if (blocks.top.every((id) => here.has(id))) return false;
    await new Promise((resolve) => window.setTimeout(resolve, 10));
  }
  return false;
}

/** Their words are the run's, nobody's typing, as they are when first here: they go with the blocks and come back in them. */
function noteWords(blocks: RunBlocks) {
  const adapter = nativeEditorScope(blocks.scope)?.adapter?.();
  if (adapter?.collaborationDocument) {
    noteServerCopiedWords(adapter.collaborationDocument, [...editorDescendantIds(adapter.graph, blocks.top)].map((id) => ({ sourceId: id, copyId: id })));
  }
}
