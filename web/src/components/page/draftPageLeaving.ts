import { useEffect, useRef } from "react";
import { api } from "@/api";
import { asPartOfStep } from "@/components/editor/pageUndo";
import { collectContentGraphWithText } from "@/lib/authenticatedContentGraph";
import { pagePresenceNow } from "@/lib/pagePresenceStore";
import { replaceRoute, ROUTE_CHANGE_EVENT, routeInfoFromPath } from "@/lib/router";
import type { GraphBlock } from "@/contentGraph";
import type { Page, Session } from "@/types";
import { freshPageBlank, isFreshPage, keepFreshPage, letFreshPageGo, markFreshPage } from "./freshPages";

/*
 * A page "새로 › 페이지" or the sidebar's "새 페이지" shortcut makes opens as a
 * draft at its own address, listed among the private pages while it is open.
 * Left as it was made — another page or screen opened, by the sidebar, a link,
 * back or forward — it goes, to the trash and out of it, as a sub-page's
 * center window closed with nothing in it does (freshPages.ts). The private
 * pages' "+" and the add window's "빈 페이지" make pages that stay.
 *
 * Letting a page go is narrow, as nothing anyone made may go with it. It goes
 * only when, as it is left, its page shows nothing written — no title, nothing
 * in its body but empty lines (words written and taken out again leave
 * nothing) — and no one else is on it; when nothing of it was pressed meanwhile
 * — its bar's share, link, comments, ☆ or ⋯, its path's move, its head's
 * icon, cover or comment, its sidebar row's menu, icon, "+" or handle, or a
 * shortcut for those; and when the server still holds it as made: in its place,
 * by this person and edited by no one else, with no title, icon, cover, page
 * inside, words, sharing, link or comment. Anything else keeps it, and so does
 * a server that can't be asked. A page an agent or the API made is never one.
 */

type Draft = {
  /** Where it was made, where the server must still hold it. */
  made: Pick<Page, "parentId" | "teamspaceId" | "workspaceId">;
  /** Something of it was pressed: it stays. */
  pressed: boolean;
  /** Whether it left nothing, as judged the moment the address moved off it. */
  left?: boolean;
  /** The address it was opened from. */
  from: string;
};

const drafts = new Map<string, Draft>();
// The drafts let go of in this tab, by the address each was opened from: the
// way back or forward to one shows that address in its step rather than a
// page that is gone, as its draft bar's ✕ leaves no step (PageDraftBar.tsx).
const gone = new Map<string, string>();
// The drafts drawn as the page open, whose page area is read as they are left.
const drawn = new Set<string>();

const sameId = (left: string | null, right: string) => left !== null && left.replace(/-/g, "").toLowerCase() === right.replace(/-/g, "").toLowerCase();

function openPageId() {
  const route = routeInfoFromPath(window.location.pathname);
  return route.kind === "page" ? route.pageId : route.kind === "database" ? route.databaseId : null;
}

/** Opens a page just made as a draft that goes if it is left as it was made. */
export function markDraftPage(page: Page) {
  if (typeof window === "undefined") return;
  markFreshPage(page.id);
  drafts.set(page.id, {
    made: { parentId: page.parentId, teamspaceId: page.teamspaceId, workspaceId: page.workspaceId }, pressed: false,
    from: `${window.location.pathname}${window.location.search}${window.location.hash}`,
  });
  follow();
}

let following = false;
function follow() {
  if (following) return;
  following = true;
  window.addEventListener(ROUTE_CHANGE_EVENT, noteLeaving);
  window.addEventListener("popstate", noteHistoryMove);
  document.addEventListener("pointerdown", notePress, true);
  document.addEventListener("contextmenu", notePress, true);
  document.addEventListener("keydown", noteKey, true);
}

function noteHistoryMove() {
  const open = openPageId();
  for (const [id, from] of gone) {
    if (sameId(open, id)) {
      replaceRoute(from);
      return;
    }
  }
  noteLeaving();
}

// The address moved: a draft it no longer names is judged now, its page still drawn as it was left.
function noteLeaving() {
  const open = openPageId();
  for (const [id, draft] of drafts) {
    if (sameId(open, id)) {
      draft.left = undefined;
      continue;
    }
    // Its draft bar's ✕ let it go, or something kept it.
    if (!isFreshPage(id)) {
      drafts.delete(id);
      continue;
    }
    if (draft.left !== undefined) continue;
    // Another person, or this person's other tab or device, with it in sight.
    const here = pagePresenceNow(id), others = here.peers.some((peer) => !peer.isCurrent) || (here.inSight ?? 0) > 1;
    draft.left = !draft.pressed && !others && drawn.has(id) && freshPageBlank(document.querySelector("[data-app-main]"));
  }
}

// What a press on a draft's page or its sidebar row does keeps it; the title and the body are read as it's left.
const PAGE_CONTROL = "button, a[href], [role='button'], [role='menuitem'], [role='link'], input, select, textarea, label";
const ROW_CONTROL = "button, [data-tree-drag-handle], [data-tree-icon]";
const IN_WORDS = "[contenteditable='true'], [data-page-title-editor]";

function notePress(event: Event) {
  if (!drafts.size || !(event.target instanceof Element)) return;
  const target = event.target, open = openPageId();
  for (const [id, draft] of drafts) {
    const row = target.closest(`[data-tree-page-id="${CSS.escape(id)}"]`);
    const onRow = Boolean(row && (event.type === "contextmenu" || row.contains(target.closest(ROW_CONTROL))));
    const onPage = sameId(open, id) && Boolean(target.closest("[data-app-main]")) && !target.closest(IN_WORDS)
      && Boolean(target.closest(PAGE_CONTROL));
    if (onRow || onPage) draft.pressed = true;
  }
}

// The keys that copy its link (⌘L, ⌘⌥L), or share, comment on, move or rename it (⌘⇧O, ⌘⇧M, ⌘⇧P, ⌘⇧R).
const pageKey = (event: KeyboardEvent) => (event.code === "KeyL" && !event.shiftKey)
  || (event.shiftKey && ["KeyO", "KeyM", "KeyP", "KeyR"].includes(event.code));

function noteKey(event: KeyboardEvent) {
  if (!drafts.size || !(event.metaKey || event.ctrlKey) || !pageKey(event)) return;
  const open = openPageId();
  for (const [id, draft] of drafts) if (sameId(open, id)) draft.pressed = true;
}

/**
 * Follows the page open, when it is a draft: drawn, its page area is read as
 * the address moves off it; once another page or screen took its place, it
 * goes if it left nothing.
 */
export function useDraftPageLeaving(page: Page | undefined, session: Session | undefined,
  trash: ((page: Page, inTrash: boolean, signal: AbortSignal) => Promise<unknown>) | undefined, pages: readonly Page[] | undefined) {
  const latest = useRef({ page, session, trash, pages });
  latest.current = { page, session, trash, pages };
  const id = page?.id;
  useEffect(() => {
    if (!id || !drafts.has(id)) return;
    drawn.add(id);
    return () => {
      drawn.delete(id);
      const draft = drafts.get(id);
      // Drawn again in place, it is still the page open.
      if (!draft || sameId(openPageId(), id)) return;
      drafts.delete(id);
      const { page: left, session: who, trash: put, pages: listed } = latest.current;
      if (draft.left !== true || !left || !who || !put) {
        keepFreshPage(id);
        return;
      }
      // Past the screen that took its place, which no longer holds it open: the list takes it away at once.
      window.setTimeout(() => void letDraftGo(who, listed?.find((item) => item.id === id) ?? left, draft, put, listed ?? [])
        .catch(() => keepFreshPage(id)), 0);
    };
  }, [id]);
}

// A body block holding something: anything but an empty line.
function blockHolds(block: GraphBlock) {
  if (block.type !== "paragraph") return true;
  const { text, rich } = block.content as { text?: unknown; rich?: unknown };
  const words = (typeof text === "string" ? text : "") + (Array.isArray(rich)
    ? rich.map((span) => (span && typeof span === "object" && typeof (span as { text?: unknown }).text === "string" ? (span as { text: string }).text : "")).join("")
    : "");
  return Boolean(words.replace(/[\s\u200b\ufeff]/g, ""));
}

async function letDraftGo(session: Session, page: Page, draft: Draft, trash: (page: Page, inTrash: boolean, signal: AbortSignal) => Promise<unknown>,
  pages: readonly Page[]) {
  if (page.title.trim() || page.icon || page.cover || pages.some((item) => item.parentId === page.id)) {
    keepFreshPage(page.id);
    return;
  }
  const [held, body, leftovers] = await Promise.all([
    api.readPage(session, page.id).catch(() => null),
    collectContentGraphWithText(session, page.id).catch(() => null),
    api.databasePageLeftovers(session, page.id).catch(() => null),
  ]);
  const me = session.user.id;
  const asMade = held && !held.inTrash && held.kind !== "database" && !held.title.trim() && !held.icon && !held.cover && !held.isLocked
    && !held.verifiedAt && held.createdBy === me && (!held.lastEditedBy || held.lastEditedBy === me)
    && held.parentId === draft.made.parentId && held.teamspaceId === draft.made.teamspaceId && held.workspaceId === draft.made.workspaceId;
  const empty = body && !body.graph.blocks.some(blockHolds) && !body.graph.databaseContainers.length;
  if (!asMade || !empty || !leftovers || leftovers.shares || leftovers.comments) {
    keepFreshPage(page.id);
    return;
  }
  gone.set(page.id, draft.from);
  await letFreshPageGo(session, page, (made) => asPartOfStep(() => trash(made, true, new AbortController().signal)));
}
