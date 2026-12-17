import { useCallback, useContext, useEffect, useState, useSyncExternalStore, type ReactNode } from "react";
import { api, type SyncedBlockLocation } from "@/api";
import type { GraphBlock } from "@/contentGraph";
import { Copy, DotsHorizontal } from "@/icons/leafen";
import { userErrorText } from "@/lib/settingsErrors";
import { blockItemText } from "./blockItemLabels";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { SyncedOriginalTrail } from "./syncedBlockContext";
import { copySyncedBlock } from "./syncedBlockClipboard";
import { openBlockToolMenu, requestEditorBlockSelection } from "./editorCommands";
import { confirmSyncedCopyUnsync, confirmSyncedUnsyncAll, syncedCopiesRemoved, syncedCopyCount, unwrapSyncedOriginal } from "./syncedBlockAsks";
import { SYNCED_SOURCELESS, syncedBlockSource, type SyncedBlockSource } from "./syncedBlockModel";
import { SyncedBlockPlaces } from "./SyncedBlockPlaces";
import { SyncedOriginalEditor } from "./SyncedOriginalEditor";
import { SyncedOriginalGone } from "./SyncedOriginalGone";
import { SyncedPageCopy } from "./SyncedPageCopy";
import { syncedOriginalPlace } from "./syncedOriginalPlace";
import styles from "./editorStyles.generated.module.css";
import { ReadFailed } from "@/components/ReadFailed";
import { fadesWhileTyping } from "@/lib/typingFade";

/** What the block menu and the synced block's own buttons do. */
export function syncedBlockActions(adapter: NativeEditorGraphAdapter) {
  return {
    /**
     * The original goes to the clipboard, and pasting it into a page makes
     * a copy there ("Copy and sync").
     */
    async copy(block: GraphBlock) {
      const source = await placedSyncedSource(adapter, block);
      const copied = source ? await copySyncedBlock(source, blockItemText("synced.block")) : false;
      adapter.moveContext?.onStatus?.(blockItemText(copied ? "synced.copied" : "synced.copyFailed"), copied ? "success" : "error");
      return copied;
    },
    /**
     * The copy becomes ordinary blocks holding the original's content, once
     * the reader agrees (confirmSyncedCopyUnsync).
     */
    async unsync(block: GraphBlock) {
      const session = adapter.session;
      if (!session || adapter.readOnly || !await confirmSyncedCopyUnsync()) return false;
      try {
        await adapter.graphSync?.flush();
        await api.unsyncSyncedBlock(session, adapter.pageId, block.id);
        await adapter.graphSync?.reread();
        return true;
      } catch (error) {
        adapter.moveContext?.onStatus?.(userErrorText(error, blockItemText("synced.unavailable")), "error");
        return false;
      }
    },
    /**
     * "Unsync all": asked first when it has copies
     * (confirmSyncedUnsyncAll), the original becomes the blocks it held, in
     * one step of the page's history (`run`), and its copies go as when an
     * original is deleted — each becomes ordinary blocks holding its
     * content, or, past ten, every copy is removed, as asked; one on a page the reader
     * can't change stays and is told (synced_block_original_deletion.go).
     * Nothing else is said.
     */
    async unsyncAll(block: GraphBlock, run: (step: () => void) => void = (step) => step()) {
      const session = adapter.session;
      if (!session || adapter.readOnly) return;
      const count = await syncedCopyCount(session, adapter.pageId, block.id);
      if (!count) {
        adapter.moveContext?.onStatus?.(blockItemText("synced.unavailable"), "error");
        return;
      }
      if (!await confirmSyncedUnsyncAll(count)) return;
      run(() => { adapter.changeLayout((graph) => unwrapSyncedOriginal(graph, block.id, syncedCopiesRemoved(count))); });
    },
    /** A copy unsyncs; an original unsyncs from all its copies, one step of the page's history with `controller`. */
    async unsyncAny(block: GraphBlock, controller?: { run(step: () => void): void }) {
      if (syncedBlockSource(block, adapter.pageId).copy) await this.unsync(block);
      else await this.unsyncAll(block, controller ? (step) => controller.run(step) : undefined);
    },
  };
}

// Whether a key was pressed since the pointer last moved: a key puts a
// chosen synced block's toolbar away till the pointer moves (Escape,
// Shift+↑ or ⌘D leave the frame alone until then).
// Heard from the first synced block drawn on, the key that chooses one too.
let keyed = false;
let watching = false;
const keyedHeard = new Set<() => void>();
let lastPointer: { x: number; y: number } | null = null;
function setKeyed(next: boolean) {
  if (keyed === next) return;
  keyed = next;
  for (const heard of keyedHeard) heard();
}
function watchKeyed() {
  if (watching) return;
  watching = true;
  // A key put to the toolbar itself — its places list, a button of it —
  // leaves it there, the focus staying in it: Escape closing the list leaves
  // the list's button focused, ringed, a letter after it too.
  window.addEventListener("keydown", (event) => {
    if (!(event.target instanceof Element && event.target.closest(`.${styles.syncedToolbar}`))) setKeyed(true);
  }, true);
  const pointed = (event: PointerEvent) => {
    const moved = event.type === "pointerdown" || !lastPointer || lastPointer.x !== event.clientX || lastPointer.y !== event.clientY;
    lastPointer = { x: event.clientX, y: event.clientY };
    if (moved) setKeyed(false);
  };
  window.addEventListener("pointermove", pointed, true);
  window.addEventListener("pointerdown", pointed, true);
}
function hearKeyed(heard: () => void) {
  keyedHeard.add(heard);
  return () => { keyedHeard.delete(heard); };
}
const noHearing = () => () => {};

/**
 * A synced block shows its content where its blocks would be; a copy shows
 * the original's content and edits it where the copy is. Nothing marks it
 * until it is worked in: then a frame goes
 * round it and a toolbar over its top right holds the pages it is synced to,
 * copy and the block's menu. It is worked in while the caret is in it, while
 * what is chosen was chosen in it, as Escape from its text chooses its line
 * — its lines then show their own handles — and while it is chosen itself
 * (`chosen`, syncedFrameChoice), not with other
 * blocks; chosen, its toolbar waits for the pointer to move after a key.
 */
export function SyncedBlockContent({ adapter, block, engineContent, caretInside = false, chosen = null }: {
  adapter: NativeEditorGraphAdapter;
  block: GraphBlock;
  /** A local native projection already contains the original's children. */
  engineContent?: ReactNode;
  /** Whether the page editor's caret is in the block's own projection. */
  caretInside?: boolean;
  /** What is chosen of it, where it is drawn: all of it inside it, or it itself (syncedFrameChoice). */
  chosen?: "inside" | "self" | null;
}) {
  const source = syncedBlockSource(block, adapter.pageId, adapter.graph.blocks);
  const actions = syncedBlockActions(adapter);
  // Where else the block is reads each time the caret or focus comes into it.
  const [focused, setFocused] = useState(false);
  useEffect(watchKeyed, []);
  const keyedNow = useSyncExternalStore(chosen ? hearKeyed : noHearing, () => keyed);
  return (
    <section className={styles.syncedBlock} data-copy={source.copy ? "true" : undefined} data-caret-inside={caretInside ? "true" : undefined}
      data-chosen={chosen ?? undefined} data-chosen-toolbar={chosen && !keyedNow ? "true" : undefined}
      aria-label={blockItemText(source.copy ? "synced.copy" : "synced.block")} onFocus={() => setFocused(true)}
      onBlur={(event) => { if (!(event.relatedTarget instanceof Node && event.currentTarget.contains(event.relatedTarget))) setFocused(false); }}>
      {/* A press on it keeps the focus where it is: the editor losing it took
          the caret out of the block, which put the toolbar away under the
          press, and the press fell on the line under it (2026-11-15). */}
      <div ref={fadesWhileTyping} className={styles.syncedToolbar} contentEditable={false} role="toolbar" aria-label={blockItemText(source.copy ? "synced.copy" : "synced.block")}
        onMouseDown={(event) => event.preventDefault()}>
        <SyncedBlockPlaces adapter={adapter} block={block} active={focused || caretInside || chosen !== null} />
        <span className={styles.syncedToolbarDivider} aria-hidden="true" />
        {/* Copying chooses the block, the caret leaving it (the block blue
            once its copy button is pressed). */}
        <button type="button" data-synced-copy aria-label={blockItemText("synced.copyBlock")} data-icon-tip={blockItemText("synced.copyBlock")}
          onClick={(event) => {
            requestEditorBlockSelection(block.id, false, event.currentTarget);
            void actions.copy(block);
          }}><Copy size="small" aria-hidden="true" /></button>
        {adapter.readOnly ? null : (
          <button type="button" aria-label={blockItemText("code.blockMenu")} data-icon-tip={blockItemText("code.blockMenu")}
            onClick={(event) => openBlockToolMenu(block.id, event)}><DotsHorizontal size="small" aria-hidden="true" /></button>
        )}
      </div>
      <div className={styles.syncedContent} contentEditable={source.copy && !engineContent ? false : undefined}>
        {engineContent ?? <SyncedCopyContent adapter={adapter} block={block} source={source} />}
      </div>
    </section>
  );
}

/**
 * A copy shows its original's content. On the original's page the same
 * blocks show again and are edited as they are there; on another page they
 * are edited with that page's editor. An original whose content already
 * shows around the copy, as for a copy inside its own original, does not
 * show again. One deleted with a block that held it, or on a page in the
 * trash, leaves the copy saying so (SyncedOriginalGone).
 */
function SyncedCopyContent({ adapter, block, source }: {
  adapter: NativeEditorGraphAdapter;
  block: GraphBlock;
  source: SyncedBlockSource;
}) {
  const trail = useContext(SyncedOriginalTrail);
  // Where its original is, as the server finds it by the original itself:
  // null until read. A copy naming its original's page shows it from there
  // meanwhile.
  const [placed, setPlaced] = useState<SyncedBlockLocation | null>(null);
  // Where the original is could not be read: said with a way to read again,
  // not as an original that is gone.
  const [readFailed, setReadFailed] = useState(false);
  // Each read: again when asked to, or when the original's page no longer
  // shows the original.
  const [reads, setReads] = useState(0);
  const readAgain = useCallback(() => setReads((count) => count + 1), []);
  const session = adapter.session;
  // A copy syncing from no block shows nothing and reads nowhere (SYNCED_SOURCELESS).
  const sourceless = source.blockId === SYNCED_SOURCELESS;
  // An original standing on this page shows here as it is: nothing to ask.
  const onThisPage = source.pageId === adapter.pageId && adapter.graph.blocks.some((candidate) => candidate.id === source.blockId);
  useEffect(() => {
    if (!session || sourceless || source.page || onThisPage) return;
    let cancelled = false;
    syncedOriginalPlace(session, adapter.pageId, block.id, source.blockId)
      .then((original) => { if (!cancelled) { setPlaced(original); setReadFailed(false); } })
      .catch(() => { if (!cancelled) setReadFailed(true); });
    return () => { cancelled = true; };
  }, [adapter.pageId, block.id, onThisPage, reads, session, source.blockId, source.page, sourceless]);
  if (sourceless) return null;
  // One showing a whole page's body draws that page's top level (SyncedPageCopy).
  if (source.page) return <SyncedPageCopy adapter={adapter} block={block} source={source} />;
  if (placed?.gone || placed?.inTrash) return <SyncedOriginalGone pageId={placed.pageId || source.pageId} blockId={source.blockId} />;
  if (readFailed && !source.pageId) {
    return <div className={styles.syncedMissing} contentEditable={false}><ReadFailed message={blockItemText("synced.readFailed")} onRetry={readAgain} /></div>;
  }
  const pageId = placed?.pageId || source.pageId || (placed ? "" : null);
  const unavailable = <div className={styles.syncedMissing}>{blockItemText("synced.unavailable")}</div>;
  if (trail.includes(source.blockId) || insideOriginal(adapter.graph.blocks, block, source.blockId)) return unavailable;
  if (pageId === null) return null;
  if (pageId !== adapter.pageId) {
    return session && pageId
      ? <SyncedOriginalEditor session={session} pageId={pageId} blockId={source.blockId} onOriginalMissing={readAgain}
        workspaceId={adapter.workspaceId} readOnly={adapter.readOnly} copy={{ blockId: block.id, page: () => adapter }} />
      : unavailable;
  }
  // Local originals/copies are projected into this view's contentDOM by
  // nativeTiptapSyncedLayout. Only another page needs its native editor.
  return unavailable;
}

/**
 * Where a synced block's original is. A copy that doesn't name the
 * original's page (an API or import wrote it before 2026-10-31) asks the
 * server, which reads it from the original block; null when it can't be read.
 */
async function placedSyncedSource(adapter: NativeEditorGraphAdapter, block: GraphBlock): Promise<SyncedBlockSource | null> {
  const source = syncedBlockSource(block, adapter.pageId, adapter.graph.blocks);
  if (source.pageId) return source;
  if (!adapter.session) return null;
  try {
    const original = await syncedOriginalPlace(adapter.session, adapter.pageId, block.id, source.blockId);
    return original.pageId ? { ...source, pageId: original.pageId } : null;
  } catch {
    return null;
  }
}

/** Whether a block sits inside the original it would show. */
function insideOriginal(blocks: readonly GraphBlock[], block: GraphBlock, originalId: string) {
  const parents = new Map(blocks.map((candidate) => [candidate.id, candidate.parentId]));
  const seen = new Set<string>();
  for (let parentId = block.parentId; parentId && !seen.has(parentId); parentId = parents.get(parentId) ?? null) {
    if (parentId === originalId) return true;
    seen.add(parentId);
  }
  return false;
}
