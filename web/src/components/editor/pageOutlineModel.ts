import { compareGraphOrder } from "@/contentGraph";
import type { GraphBlock } from "@/contentGraph";
import { isSyntheticNotionImportRootPage } from "@/lib/importedNotionUi";
import type { Page } from "@/lib/types";

// A page's outline, as a breadcrumb and a table of contents show it: they
// follow the page's current place and headings.

/**
 * A heading in the outline, at the level it shows: at most one deeper than
 * the one before; `top` is the page's own block it stands in — itself, or the
 * column list, callout or synced block holding it.
 */
export type PageOutlineHeading = { block: GraphBlock; level: 1 | 2 | 3 | 4; top: string };

const headingLevels: Readonly<Record<string, 1 | 2 | 3 | 4>> = {
  heading_1: 1, heading_2: 2, heading_3: 3, heading_4: 4,
  toggle_heading_1: 1, toggle_heading_2: 2, toggle_heading_3: 3, toggle_heading_4: 4,
};

// Each parent's blocks, in the graph's order; put in order only as they are
// read (pageOutlineHeadings reads the page's top and its containers alone).
// Copied for each block, and every parent's put in order, a page's 30,000
// lines in one toggle took 0.3 s of its opening at CPU ×1 (2026-12-06).
function childrenByParent(blocks: readonly GraphBlock[]) {
  const children = new Map<string, GraphBlock[]>();
  for (const block of blocks) {
    const parent = block.parentId ?? "";
    const siblings = children.get(parent);
    if (siblings) siblings.push(block);
    else children.set(parent, [block]);
  }
  return children;
}

// The table of contents lists the page's own headings
// and those laid out in columns, callouts and synced blocks; a toggle heading
// is listed, but nothing inside a toggle, a toggle heading, a quote or a list
// item is, opened or not.
const outlineContainers: ReadonlySet<string> = new Set(["column_list", "column", "callout", "synced_block"]);

/**
 * The page's headings in reading order, as its table of contents lists them:
 * headings 1–4, empty ones too, each one step in from the nearest heading
 * before it of a higher level, and at the top with none — so headings of one
 * level stand together however deep their level is (a first heading 2 sits
 * at the top, a heading 4 after a heading 1 one step in; a page of headings
 * 2 alone lists the first at the top and the rest a step in).
 */
export function pageOutlineHeadings(blocks: readonly GraphBlock[]): PageOutlineHeading[] {
  const children = childrenByParent(blocks);
  const headings: PageOutlineHeading[] = [];
  const seen = new Set<string>();
  // The headings the next one may sit under, by their own level and the level shown.
  const above: Array<{ level: number; shown: PageOutlineHeading["level"] }> = [];
  const visit = (parentId: string, top?: string) => {
    for (const block of children.get(parentId)?.sort(compareGraphOrder) ?? []) {
      if (seen.has(block.id)) continue;
      seen.add(block.id);
      const level = headingLevels[block.type];
      if (level) {
        while (above.length && above[above.length - 1].level >= level) above.pop();
        const shown = Math.min(4, (above.at(-1)?.shown ?? 0) + 1) as PageOutlineHeading["level"];
        headings.push({ block, level: shown, top: top ?? block.id });
        above.push({ level, shown });
      } else if (outlineContainers.has(block.type)) visit(block.id, top ?? block.id);
    }
  };
  visit("");
  return headings;
}

/**
 * The pages from the top of the page's path down to the page itself, as the
 * top bar shows them: an import's own holding page is left out.
 */
export function pageBreadcrumbChain(pageId: string, pagesById: Readonly<Record<string, Page>>): Page[] {
  const chain: Page[] = [];
  const seen = new Set<string>();
  let current: Page | undefined = pagesById[pageId];
  while (current && !seen.has(current.id)) {
    seen.add(current.id);
    if (!isSyntheticNotionImportRootPage(current as Parameters<typeof isSyntheticNotionImportRootPage>[0])) {
      chain.unshift(current);
    }
    current = current.parentId ? pagesById[current.parentId] : undefined;
  }
  return chain;
}
