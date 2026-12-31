import type { GraphBlock } from "@/contentGraph";
import type { EditorGraphSync } from "./editorRuntimeTypes";

/**
 * Puts the copies the server made of several chosen blocks where the
 * editor's own duplicate puts its copies (duplicateEditorBlocks), before the
 * page takes them in: the copies of the blocks chosen under one parent follow
 * the last of them together, in their order — sub-pages X and Y duplicated
 * read X, Y, X (1), Y (1), a line and a sub-page A, X read A, X, A copy,
 * X (1). Each copy is made right after its own block (a page's copy as its
 * menu makes it), and moved on the server, as a block the server made here
 * is (EditorGraphSync.place): no step of the page's history, which takes the
 * copies in where they stand then. `roots` are the chosen blocks in the
 * page's order, `copies` their copies in the same order: those `standing`
 * are in their places already, and one there is none of yet goes in later
 * (serverPageDuplicates.ts).
 */
export async function placeServerDuplicates(sync: EditorGraphSync, roots: readonly GraphBlock[], copies: readonly (string | undefined)[],
  standing: ReadonlySet<string> = new Set()) {
  if (roots.length < 2 || roots.length !== copies.length || !sync.place) return;
  // The block each parent's next copy follows: the last chosen there, then its copy before.
  const follows = new Map<string | null, string>();
  for (const root of roots) follows.set(root.parentId, root.id);
  for (const [index, root] of roots.entries()) {
    const copy = copies[index];
    if (!copy) continue;
    if (standing.has(copy)) { follows.set(root.parentId, copy); continue; }
    if (!await sync.place(copy, { parentId: root.parentId, afterId: follows.get(root.parentId) ?? null }).catch(() => false)) return;
    follows.set(root.parentId, copy);
  }
}
