import type { ContentGraph } from "@/contentGraph";
import { pageTitleJoin } from "@/lib/inlineDatabaseRequests";

/**
 * A Redo that brings back an inline database leaves the caret at the start
 * of the page's title, nothing chosen: an inline database made by "/" Enter,
 * ⌘Z, ⌘⇧Z, and a letter typed goes in before the title's words (a page's
 * first database and a second one made through its start panel alike).
 */
export function databaseRedoCaret(graph: () => ContentGraph, pageId: string, choose: (ids: string[]) => void) {
  let before: ReadonlySet<string> | null = null;
  const inlineDatabases = () => new Set(graph().blocks.filter(block => block.type === "inline_database").map(block => block.id));
  return {
    /** A history step is about to go; a Redo notes the page's inline databases. */
    stepping(redo: boolean) { before = redo ? inlineDatabases() : null; },
    /** After the step: whether it brought one back and the title took the caret. */
    placed() {
      const noted = before, title = pageTitleJoin(pageId);
      before = null;
      if (!noted || !title?.caretAtStart || ![...inlineDatabases()].some(id => !noted.has(id))) return false;
      choose([]);
      title.caretAtStart();
      return true;
    },
  };
}
