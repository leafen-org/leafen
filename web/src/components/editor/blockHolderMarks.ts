import styles from "./editorStyles.generated.module.css";

/**
 * Marks for the block rules that ask what a block holds (EditorBlocks.module.css):
 * a row holding an open picker, menu, card or list rises over the rows after
 * it, which it hangs over (`data-holds-overlay`), and a top block holding one,
 * a tip or a database's view isn't laid out and painted on its own
 * (`data-holds-placed`). A database's row, and one a database stands in
 * (databaseBlockRowMarks' data-holds-database), rises only while a window,
 * menu or tip is open on the page (overlayLayer's body[data-layer-open]): its
 * own lists stand in it while none is. The box a table's value is written in,
 * wider than its cell, raises its row without one: it stands over a card
 * beside the page's text the cell lies under.
 *
 * Asked with ":has()" on every row and top block, the browser looked through
 * all a top block holds again at each element put in or taken out anywhere in
 * it, and through every row at each layer opened and closed (2026-12-06: in a
 * toggle of 30,000 lines each line drawn took longer than the one before, and
 * a press in it, its menu's opening, took seconds). What holds such a part is
 * worked out here instead, as parts come and go: the parts are few, and each
 * is followed up through the rows and blocks it stands in.
 */
// A synced block's list of its pages is told by its role="menu".
const RISES = [
  `.${styles.pageLinkPicker}`, `.${styles.pastedUrlMenu}`, `.${styles.inlinePersonMenu}`,
  "[data-date-mention-editor]", '[role="dialog"]', '[role="menu"]', '[role="listbox"]', "[data-block-overlay]",
].join(", ");
const WRITTEN = '[data-cell-editor-held="true"]';
const PLACED = `${RISES}, ${WRITTEN}, [role="tooltip"], [data-inline-database-wrapper], [data-database-view]`;
const WATCHED = ["role", "class", "data-date-mention-editor", "data-block-overlay", "data-inline-database-wrapper", "data-database-view", "data-cell-editor-held"];
const ROW = `.${styles.blockRow}`;
const TOP_BLOCK = `.${styles.blockGroup}[data-depth="0"]`;
const DATABASE_ROW = '[data-type="inline_database"], [data-holds-database]';

// Each watched editor's parts, as its marks follow them.
const followed = new WeakMap<Element, ReadonlySet<Element>>();

/**
 * The parts the editor at `root` holds as its marks follow them — every
 * picker, menu, card, list, window and tip drawn in it, and its databases —
 * some perhaps gone or changed since (look at each); none while it isn't
 * watched. What asks whether one is open in a page takes them from here
 * rather than looking through all the page holds (lib/typingFade).
 */
export function followedEditorParts(root: Element): ReadonlySet<Element> | undefined {
  return followed.get(root);
}

/** Keeps the marks on the rows and top blocks of the editor at `root` as what they hold comes and goes; returns how to stop. */
export function watchBlockHolderMarks(root: HTMLElement): () => void {
  const parts = new Set<Element>();
  followed.set(root, parts);
  const rows = new Set<HTMLElement>(), tops = new Set<HTMLElement>();
  // An element put in is looked through; one whose marks changed is looked at alone, as a part is
  // told by its own marks (PLACED): the editor's root, whose class the engine sets again at each
  // letter typed, was looked through whole, 330,000 elements on a page of 30,000 lines (2026-12-06).
  const look = (node: Node, through: boolean) => {
    if (!(node instanceof Element)) return;
    if (node.matches(PLACED)) parts.add(node);
    if (through) for (const part of node.querySelectorAll(PLACED)) parts.add(part);
  };
  // Its own rows and blocks: an editor drawn inside another's block (a synced block's) marks its own.
  const own = (element: Element) => element.closest("[data-editor-root]") === root;
  const mark = () => {
    const layerOpen = document.body.hasAttribute("data-layer-open");
    const nextRows = new Set<HTMLElement>(), nextTops = new Set<HTMLElement>();
    for (const part of parts) {
      if (!part.isConnected || !root.contains(part) || !part.matches(PLACED)) {
        parts.delete(part);
        continue;
      }
      for (let top = part.closest<HTMLElement>(TOP_BLOCK); top; top = top.parentElement?.closest<HTMLElement>(TOP_BLOCK) ?? null) {
        if (own(top)) nextTops.add(top);
      }
      const written = part.matches(WRITTEN);
      if (!written && !part.matches(RISES)) continue;
      for (let row = part.closest<HTMLElement>(ROW); row; row = row.parentElement?.closest<HTMLElement>(ROW) ?? null) {
        if (own(row) && (layerOpen || written || !row.matches(DATABASE_ROW))) nextRows.add(row);
      }
    }
    swap(rows, nextRows, "holdsOverlay");
    swap(tops, nextTops, "holdsPlaced");
  };
  const watcher = new MutationObserver((records) => {
    for (const record of records) {
      if (record.type === "attributes") look(record.target, false);
      else for (const node of record.addedNodes) look(node, true);
    }
    if (parts.size || rows.size || tops.size) mark();
  });
  watcher.observe(root, { subtree: true, childList: true, attributes: true, attributeFilter: WATCHED });
  const layers = new MutationObserver(() => { if (parts.size || rows.size) mark(); });
  layers.observe(document.body, { attributes: true, attributeFilter: ["data-layer-open"] });
  look(root, true);
  mark();
  return () => {
    if (followed.get(root) === parts) followed.delete(root);
    watcher.disconnect();
    layers.disconnect();
    swap(rows, new Set(), "holdsOverlay");
    swap(tops, new Set(), "holdsPlaced");
  };
}

function swap(marked: Set<HTMLElement>, next: ReadonlySet<HTMLElement>, key: "holdsOverlay" | "holdsPlaced") {
  for (const element of marked) if (!next.has(element)) delete element.dataset[key];
  for (const element of next) if (element.dataset[key] !== "true") element.dataset[key] = "true";
  marked.clear();
  for (const element of next) marked.add(element);
}
