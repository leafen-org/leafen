import type { ContentGraph, GraphBlock, GraphPageToCome } from "@/contentGraph";
import { blocksById } from "./blockOccurrences";
import { editorContentEqual } from "./editorContentDelta";
import { blockStandingForPage } from "./pageBlock";

type Side = { id: string; before: GraphBlock | null; after: GraphBlock | null };
/** A step, and its blocks whose names of what was copied beside them the server makes the copies' (`named`). */
type Step<Edit> = { blocks: Edit[]; named?: ReadonlySet<string> };

const waits = (block: GraphBlock | null): block is GraphBlock & { pageToCome: GraphPageToCome } => block?.type === "link_to_page" && !!block.pageToCome;
const IDS = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/gu;
const besideIds = (content: unknown) => JSON.parse(JSON.stringify(content).replace(IDS, "-")) as unknown;

/** The step's blocks its pages to come are named by, with those inside them. */
function namedBeside(edits: readonly Side[]) {
  const within = new Set(edits.flatMap(({ before, after }) => [before, after].flatMap((block) => waits(block) ? block.pageToCome.namedIn ?? [] : [])));
  if (!within.size) return undefined;
  const parents = new Map(edits.map(({ id, before, after }) => [id, (after ?? before)?.parentId ?? null]));
  const inside = (id: string | null | undefined, steps = 0): boolean => !!id && steps <= edits.length && (within.has(id) || inside(parents.get(id), steps + 1));
  return new Set(edits.map(({ id }) => id).filter((id) => inside(id)));
}

/**
 * What the server made of a step's blocks since: a page to come is the page
 * itself — a copy in its block, a page cut in the block's place, under its
 * own ID — and the blocks pasted beside copies name the copies. The step
 * holds them so from then on, as if they had been there from the first: an
 * Undo takes the pages away with the rest of the paste, which it took for
 * another person's change otherwise, and a Redo brings them back. `places`
 * tells the page that took each block's place; null where nothing came.
 */
export function stepWithPagesCome<Edit extends Side>(step: Step<Edit>, graph: ContentGraph): { step: Step<Edit>; places: ReadonlyMap<string, string> } | null {
  const coming = step.blocks.some(({ before, after }) => waits(after) || waits(before));
  if (!coming && !step.named) return null;
  const named = step.named ?? namedBeside(step.blocks), now = blocksById(graph.blocks), places = new Map<string, string>();
  const come = (id: string, block: GraphBlock | null): GraphBlock | null => {
    if (waits(block)) {
      if (block.pageToCome.moves && now.has(id)) return block;
      const page = blockStandingForPage(graph, block.pageToCome.moves ? String(block.content.childPageId) : id);
      if (!page) return block;
      const { pageToCome: _asked, ...stood } = block;
      if (page.id !== id) places.set(id, page.id);
      return { ...stood, id: page.id, type: page.type, content: page.content };
    }
    const current = block && named?.has(id) ? now.get(id) : undefined;
    return !current || !block || current.type !== block.type || editorContentEqual(current.content, block.content)
      || !editorContentEqual(besideIds(current.content), besideIds(block.content)) ? block : { ...block, content: current.content };
  };
  let changed = false;
  const blocks = step.blocks.map((edit) => {
    const before = come(edit.id, edit.before), after = come(edit.id, edit.after);
    if (before === edit.before && after === edit.after) return edit;
    changed = true;
    return { ...edit, id: places.get(edit.id) ?? edit.id, before, after };
  });
  return changed ? { step: { blocks, ...(named ? { named } : {}) }, places } : null;
}
