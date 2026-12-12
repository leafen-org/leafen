import { blockAnchor } from "@/lib/blockAddress";
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { api, type SyncedBlockLocation, type SyncedBlockLocations } from "@/api";
import type { GraphBlock } from "@/contentGraph";
import { ArrowDownLeftIcon, ChevronDown } from "@/icons/leafen";
import { pagePath } from "@/lib/backlinks";
import { pageHref } from "@/lib/navigation";
import { NativeMenuItem, useNativeMenu } from "@/lib/nativeMenu";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { usePopoverAppear } from "@/lib/popoverAppear";
import { pushRoute } from "@/lib/router";
import { blockItemText } from "./blockItemLabels";
import { requestEditorBlockSelection } from "./editorCommands";
import { pageIconSource } from "./mentionMenuItems";
import { noteSyncedCopies } from "./syncedBlockAsks";
import { syncedBlockSource } from "./syncedBlockModel";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import styles from "./editorStyles.generated.module.css";
import placeStyles from "./SyncedBlockPlaces.module.css";
import { PageIconGlyph } from "../page/PageIcon";
import { untitledPageDisplayTitle } from "../../lib/pageTitle";

function readablePlace(value: unknown): value is SyncedBlockLocation {
  return typeof value === "object" && value !== null
    && typeof Reflect.get(value, "blockId") === "string" && typeof Reflect.get(value, "pageId") === "string";
}

function readablePlaces(value: SyncedBlockLocations): boolean {
  return readablePlace(value?.original) && Array.isArray(value.copies) && value.copies.every(readablePlace);
}

/**
 * The other pages a synced block is in, the toolbar's "Editing in N other
 * pages": read each time the block is worked in, and again while it is when
 * a block of it comes or goes on this page, listed with the original's page
 * marked, each opening at the block.
 */
export function SyncedBlockPlaces({ adapter, block, active }: {
  adapter: NativeEditorGraphAdapter;
  block: GraphBlock;
  /** Whether the block has been pointed at or focused. */
  active: boolean;
}) {
  const [places, setPlaces] = useState<SyncedBlockLocations | null>(null);
  const [open, setOpen] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const rootRef = useRef<HTMLSpanElement>(null);

  // The blocks of its original on this page, itself among them: a copy
  // pasted or removed here changes where it is at once (a copy pasted
  // beside an original's 1 makes it 2, a copy deleted makes it 1 again, with
  // no reload). Read once per change of the page's blocks, by content alone.
  const original = syncedBlockSource(block, adapter.pageId).blockId;
  const here = useMemo(() => adapter.graph.blocks.filter((candidate) => candidate.type === "synced_block"
    && syncedBlockSource(candidate, adapter.pageId).blockId === original).length, [adapter.graph.blocks, adapter.pageId, original]);
  const graphSync = useRef(adapter.graphSync);
  graphSync.current = adapter.graphSync;
  useEffect(() => {
    const session = adapter.session;
    if (!active || !session) return;
    let cancelled = false;
    void (async () => {
      // The page's own changes reach the server first, a copy just pasted among them.
      await graphSync.current?.flush().catch(() => false);
      if (cancelled) return;
      const read = await api.syncedBlockLocations(session, adapter.pageId, block.id);
      if (!readablePlaces(read)) return;
      // What it read lets a question about its copies ask at once (syncedBlockAsks).
      noteSyncedCopies(original, read);
      if (!cancelled) setPlaces(read);
    })().catch(() => {
      // What was read last shows till it can be read again.
    });
    return () => { cancelled = true; };
  }, [active, adapter.pageId, adapter.session, block.id, here, original]);

  // However many pages it is in, the next ones load when asked for.
  async function loadMore() {
    const session = adapter.session;
    if (!session || !places?.hasMore || !places.nextAfter || loadingMore) return;
    setLoadingMore(true);
    try {
      const next = await api.syncedBlockLocations(session, adapter.pageId, block.id, places.nextAfter);
      if (readablePlaces(next)) {
        setPlaces((current) => current ? { ...next, original: current.original, copies: [...current.copies, ...next.copies] } : next);
      }
    } catch {
      // The row stays for another try.
    } finally {
      setLoadingMore(false);
    }
  }

  // The open list is a layer over the page: Escape or a press outside it
  // closes the list alone and Escape returns to its button. It floats, the
  // press outside taken by the page's backdrop and doing nothing more: the
  // block it chose stays chosen.
  const buttonRef = useRef<HTMLButtonElement>(null), menuRef = useRef<HTMLDivElement>(null), boxRef = useRef<HTMLDivElement>(null);
  usePopoverAppear(open, boxRef, () => buttonRef.current);
  useOverlayLayer(open, { kind: "menu", ref: rootRef, onEscape: () => setOpen(false), onOutsidePress: () => setOpen(false),
    returnFocusRef: buttonRef });

  // One entry for each page it is in, this one too, at the original where it
  // is on that page (the original's page first marked "원본", this page "이
  // 페이지"). The count is every other block of it, a copy on this page too
  // ("N개의 다른 페이지에 동기화": an original and its copy on one page say 1
  // each, four copies there 4, a copy beside two of another page's 2).
  const all = places ? [places.original, ...places.copies] : [];
  const byPage = new Map<string, { place: SyncedBlockLocation; original: boolean }>();
  for (const place of all) if (!byPage.has(place.pageId)) byPage.set(place.pageId, { place, original: place === places?.original });
  const others = Math.max(0, all.length - 1);
  // A synced block sits only in a page's body, so an untitled one is a page.
  const pagesById = adapter.mentionSnapshot?.pagesById;
  const title = (pageId: string) => pagesById?.[pageId]?.title?.trim() || untitledPageDisplayTitle("page");
  // The pages above it, named on the right ("〈test page〉 / …").
  const above = (pageId: string) => {
    const page = pagesById?.[pageId];
    return page && pagesById ? pagePath(page, pagesById).join(" / ") : "";
  };
  const entries = [...byPage.values()];
  // Opened from the pointer it lights no row.
  const menu = useNativeMenu({ items: entries, open: open && entries.length > 0, menuRef, label: blockItemText("synced.places"), quietOnPointer: true,
    keyOf: entry => entry.place.pageId, textOf: entry => title(entry.place.pageId), onAction: ({ place }) => {
      setOpen(false);
      // An original that is a page's whole body opens the page itself.
      pushRoute(pageHref(place.pageId) + (place.blockId === place.pageId ? "" : blockAnchor(place.pageId, place.blockId)));
    } });
  // The open list stays on the screen, moved back from the edge it would
  // pass, ending 12px from it. Read where it is laid out, not as drawn: its
  // opening grows it from its button, and its drawn box then stood short of
  // the edge it passes.
  useLayoutEffect(() => {
    const box = boxRef.current, root = rootRef.current;
    if (!open || !box || !root) return;
    box.style.translate = "";
    const edge = parseFloat(getComputedStyle(box).getPropertyValue("--popover-edge")) || 12;
    const left = root.getBoundingClientRect().left + box.offsetLeft, right = left + box.offsetWidth;
    const past = right - (window.innerWidth - edge);
    const shift = past > 0 ? -Math.min(past, left - edge) : left < edge ? edge - left : 0;
    if (shift) box.style.translate = `${shift}px 0`;
  }, [open, places]);
  // Alone, the original says it is being edited, with no arrow, and lists
  // the one page it is on ("원본 편집 중 ∨" opening "동기화 대상:" with its
  // page, "원본" and "이 페이지").
  const alone = !places || others === 0;

  return (
    <span ref={rootRef} className={styles.syncedPlaces}>
      <button ref={buttonRef} type="button" aria-haspopup="menu" aria-expanded={open}
        {...alone ? { "data-synced-places-alone": true } : { "data-synced-places": true }}
        aria-label={blockItemText("synced.openPlaces")} onClick={() => {
          // Opening it chooses the block, the caret leaving it: chosen it
          // stays once the list is closed, by Escape (the focus back on this
          // button, the next letter going nowhere) or by a press outside.
          if (!open) requestEditorBlockSelection(block.id, false, buttonRef.current ?? undefined);
          setOpen((current) => !current);
        }}>
        {alone ? blockItemText("synced.editingOriginal") : <>
          <ArrowDownLeftIcon size="small" aria-hidden="true" />
          {blockItemText(places.hasMore ? "synced.otherPagesAtLeast" : "synced.otherPages", { count: others })}</>}
        <ChevronDown size="tiny" aria-hidden="true" />
      </button>
      {open && places ? (
        <div ref={boxRef} className={placeStyles.menu}>
          <div className={placeStyles.head}>{blockItemText("synced.placesHead")}</div>
          <div {...menu.menuProps} ref={menuRef} className={placeStyles.rows}>
            {entries.map(({ place, original }) => {
              const path = above(place.pageId), here = place.pageId === adapter.pageId, page = pagesById?.[place.pageId];
              return (
                <NativeMenuItem state={menu.state} itemKey={place.pageId} key={place.pageId} data-synced-place={place.pageId}
                  className={placeStyles.row}>
                  {({ labelProps }) => <>
                    <span className={placeStyles.icon} aria-hidden="true">
                      <PageIconGlyph emojiBox={20} page={page ? pageIconSource(page) : { icon: "", iconType: "none" }} size={18} /></span>
                    <span className={placeStyles.name}><span {...labelProps} className={placeStyles.title}>{title(place.pageId)}</span></span>
                    {path ? <span className={placeStyles.place}>{path}</span> : null}
                    {original ? <span className={placeStyles.pill}>{blockItemText("synced.original")}</span> : null}
                    {here ? <span className={placeStyles.pill}>{blockItemText("synced.thisPage")}</span> : null}
                  </>}
                </NativeMenuItem>
              );
            })}
          </div>
          {places.hasMore ? (
            <button type="button" className={placeStyles.more} disabled={loadingMore} data-synced-places-more
              onClick={() => void loadMore()}>{blockItemText("synced.placesMore")}</button>
          ) : null}
        </div>
      ) : null}
    </span>
  );
}
