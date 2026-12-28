import { closeHistory, redoDepth, undoDepth } from "@tiptap/pm/history";
import { letViewRowsGo } from "@/lib/stepRowChoice";
import { notePageHistoryStep } from "../editor/pageUndo";
import type { PageTitleEngine } from "./pageTitleEngine";

/** Words a step of the body's wrote in the title: at which of the title's own steps, and what it read before and after. */
type BodyPart = { depth: number; before: string; after: string };

/**
 * A page title's steps. The page has one history (⌘Z): what is typed in the
 * title is a step of it, taken in the title's own history. What a step of the
 * body's writes in the title — Enter splitting it, a line joined to it, words
 * chosen across both — goes into the title's own history too, as part of that
 * step and none of the page's, and is taken back and done again there: written
 * past that history, it left what was typed before it with no place to go back
 * to, and the next ⌘Z took back a change of the body's instead.
 */
export function createPageTitleSteps(field: () => PageTitleEngine | null, save: () => void) {
  let of: PageTitleEngine | null = null, depth = 0, quiet = false;
  let parts: BodyPart[] = [];
  // A title drawn again starts a history of its own.
  const shown = () => {
    const core = field();
    if (core !== of) { of = core; depth = 0; parts = []; }
    return core;
  };
  const quietly = (core: PageTitleEngine, change: () => void) => {
    quiet = true;
    try { change(); } finally { quiet = false; }
    depth = undoDepth(core.editor.state);
  };
  const steps = {
    /** Words were typed: a step of the title's history goes in the page's when it is made. */
    typed(pageId: string) {
      const core = shown();
      if (!core || quiet) return;
      const now = undoDepth(core.editor.state);
      if (now > depth) {
        parts = parts.filter((part) => part.depth < now);
        notePageHistoryStep(pageId, `title:${pageId}:${now}:${Date.now()}`, steps.take);
      }
      depth = now;
    },
    /** The page's history takes a step typed here back, or does it again. */
    take(forward: boolean) {
      const core = shown();
      if (!core) return Promise.resolve(false);
      let stepped = false;
      quietly(core, () => {
        core.editor.view.focus(); letViewRowsGo();
        stepped = forward ? core.editor.commands.redo() : core.editor.commands.undo();
      });
      save();
      return Promise.resolve(stepped);
    },
    /** A step of the body's puts these words in the title, or takes them back, the caret at so many characters in when given. */
    write(title: string, caret?: number) {
      const core = shown();
      if (!core) return;
      const { state } = core.editor, at = undoDepth(state), read = core.read();
      const taken = parts.some((part) => part.depth === at && part.before === title && part.after === read) ? "undo"
        : redoDepth(state) > 0 && parts.some((part) => part.depth === at + 1 && part.before === read && part.after === title) ? "redo" : null;
      quietly(core, () => {
        if (taken) core.editor.commands[taken]();
        else core.replace(title, caret);
      });
      if (taken && caret !== undefined) core.caretAt(caret);
      if (!taken && depth > at) {
        parts = [...parts.filter((part) => part.depth <= at), { depth, before: read, after: core.read() }];
        // What is typed next is a step of its own.
        core.editor.view.dispatch(closeHistory(core.editor.state.tr));
      }
      save();
    },
    /** With the page's steps used up, what was typed here before them goes back, the caret here; false when there is nothing. */
    takeTyped() {
      const core = shown(), at = core ? undoDepth(core.editor.state) : 0;
      if (!core || !at || parts.some((part) => part.depth === at)) return false;
      void steps.take(false);
      return true;
    },
  };
  return steps;
}
