import { pageHref } from "@/lib/navigation";
import { pushRoute, routeInfoFromPath } from "@/lib/router";
import type { ToastAction } from "@/lib/toastStackView";
import { movedOutOfPrivate } from "./pageMoveDialogModel";

type Translate = (key: string, options?: Record<string, unknown>) => string;

/** Where a move went, as its notice names it: a page (its "이동" opens it) or a place's top, in its teamspace or none. */
export type MovedPlace = { label: string; pageId: string; top?: boolean; teamspaceId?: string };

// The notice's "이동" opens the page moved into; moved to a place's top
// (private pages, a teamspace) it offers none and its "실행 취소" no arrow,
// as Notion's (seen 2026-11-13: a page and a row); a private page taken into a teamspace has no "실행 취소" (movedOutOfPrivate).
export function goToAction(t: Translate, place: MovedPlace, moved: string): ToastAction[] {
  return place.top ? [] : [{ label: t("moveToDialog:toast.go"), onClick: () => pushRoute(pageHref(place.pageId || moved)) }];
}

/** "〈이름〉의 변경된 위치는 …", or by count when the page has no name or more
    went with it, as Notion's ("페이지 1개의 변경된 위치는 …", seen 2026-11-07). */
export function movedNotice(t: Translate, page: { title: string }, place: string, count: number) {
  return count > 1 || !page.title
    ? t("moveToDialog:toast.movedCountTo", { count, place })
    : t("moveToDialog:toast.movedTo", { title: page.title, place });
}

/** Whether the page is the one open now, at its own address. */
export function isOpenPage(pageId: string | null | undefined) {
  const route = routeInfoFromPath(window.location.pathname);
  return Boolean(pageId) && route.kind === "page" && route.pageId === pageId;
}

/** Whether a page moved is the one open now or one of its body's, as it stood before the move. */
export function movedFromOpenPage(page: { id: string; parentId?: string | null }) {
  return isOpenPage(page.id) || isOpenPage(page.parentId);
}

/** Where a page moved stood before it moved, for its notice's "실행 취소" (placeMovedNotice). */
type PageStood = { parentId?: string | null; teamspaceId?: string | null };

/**
 * The notice a page's or a database's move gives, as Notion's (seen
 * 2026-12-08 in Chrome, two tabs at different times): moving the page open
 * now — from its own menu, its keys or its sidebar row — or a database on
 * it (a page on it too, a block of its body) says where it went, "〈이름〉의
 * 변경된 위치는 〈place〉입니다.", with "이동" there and "실행 취소"
 * (movedNotice, goToAction); moved from a list's row while another page or
 * none is open — the sidebar's, the library's — it says only that it moved,
 * "〈이름〉 이동 완료" with "실행 취소". Several moved at once say "페이지 N개
 * 이동 완료" whatever they are — pages, full-page databases, databases a
 * page's body holds, or some of each.
 * `undo`, where the move can be taken back, is its "실행 취소"; `from`, the
 * places the pages moved stood in, withholds it where Notion offers none: a
 * page that left the private pages for a teamspace (seen 2026-11-16), or,
 * among several, one that stood at the top of the private pages (seen
 * 2026-12-08: several pages and databases from under other pages gave it).
 */
export function placeMovedNotice(t: Translate, { title, count = 1, place, moved, open, undo, from = [] }: {
  title: string;
  count?: number;
  place: MovedPlace;
  /** The page or database moved, which "이동" opens where the place is none. */
  moved: string;
  open: boolean;
  undo?: () => void | Promise<void>;
  from?: readonly PageStood[];
}): { message: string; actions: ToastAction[] } {
  const kept = from.every((page) => !movedOutOfPrivate(page, place) && (count === 1 || Boolean(page.parentId || page.teamspaceId)));
  const back: ToastAction[] = undo && kept ? [{ label: t("moveToDialog:toast.undo"), icon: "none", onClick: undo }] : [];
  return { message: movedMessage(t, { title, count, label: place.label, open }), actions: open ? [...goToAction(t, place, moved), ...back] : back };
}

/** The words of a move's notice (placeMovedNotice), by which a notice withdrawn is found. */
export function movedMessage(t: Translate, { title, count = 1, label, open }: { title: string; count?: number; label: string; open: boolean }) {
  if (open) return movedNotice(t, { title }, label, count);
  return count > 1 || !title ? t("moveToDialog:toast.movedCount", { count }) : t("moveToDialog:toast.movedOne", { title });
}
