import { plainTitleOf } from "@/lib/closedMentions";
import { pageHref } from "@/lib/navigation";
import { pushRoute, routeInfoFromPath } from "@/lib/router";
import type { ToastAction } from "@/lib/toastStackView";
import { movedOutOfPrivate } from "./pageMoveDialogModel";

type Translate = (key: string, options?: Record<string, unknown>) => string;

/** Where a move went, as its notice names it: a page (its "이동" opens it) or a place's top, in its teamspace or none. */
export type MovedPlace = { label: string; pageId: string; top?: boolean; teamspaceId?: string };

// The notice's "이동" opens the page moved into; moved to a place's top
// (private pages, a teamspace) there is no page to open, so it offers none
// and its "실행 취소" no arrow; a page from the top of the private pages
// taken into a teamspace has no "실행 취소" (movedOutOfPrivate).
export function goToAction(t: Translate, place: MovedPlace, moved: string): ToastAction[] {
  return place.top ? [] : [{ label: t("moveToDialog:toast.go"), onClick: () => pushRoute(pageHref(place.pageId || moved)) }];
}

/** "〈이름〉의 변경된 위치는 …", or by count when the page has no name or more
    went with it ("페이지 1개의 변경된 위치는 …"). The name as its reader reads it (plainTitleOf). */
export function movedNotice(t: Translate, page: { title: string; titleSpans?: readonly unknown[] }, place: string, count: number) {
  return count > 1 || !page.title
    ? t("moveToDialog:toast.movedCountTo", { count, place })
    : t("moveToDialog:toast.movedTo", { title: plainTitleOf(page), place });
}

/** Whether a page is open now, at its own address — any page, the one moved or another. */
export function pageOpenNow() {
  return routeInfoFromPath(window.location.pathname).kind === "page";
}

/** Where a page moved stood before it moved, for its notice's "실행 취소" (placeMovedNotice). */
type PageStood = { parentId?: string | null; teamspaceId?: string | null };

/**
 * The notice a page's or a database's move gives. Made while a page is open
 * — the one moved, the one a database moved from, or any other, the move
 * coming from its menu, its keys or a sidebar row — it says where it went,
 * "〈이름〉의 변경된 위치는 〈place〉입니다.", with "이동" to a page it went
 * into and "실행 취소" (movedNotice, goToAction); made where no page is open
 * — the library — it says only that it moved, "〈이름〉 이동 완료" with
 * "실행 취소"; one page moved to a place's top, the private pages or a
 * teamspace, says where it went whatever is open, with "실행 취소" alone.
 * Several moved at once say "페이지 N개 이동 완료" whatever they are —
 * pages, full-page databases, databases a page's body holds, or some of
 * each.
 * `undo`, where the move can be taken back, is its "실행 취소"; `from`, the
 * places the pages moved stood in, withholds it for a page that stood at
 * the top of the private pages and left them for a teamspace — one under a
 * private page keeps it — and, among several, for one that stood at the top
 * of the private pages.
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
  const kept = from.every((page) => !(movedOutOfPrivate(page, place) && !page.parentId) && (count === 1 || Boolean(page.parentId || page.teamspaceId)));
  const back: ToastAction[] = undo && kept ? [{ label: t("moveToDialog:toast.undo"), icon: "none", onClick: undo }] : [];
  const words = { title, count, label: place.label, open, top: place.top };
  return { message: movedMessage(t, words), actions: namesPlace(words) ? [...goToAction(t, place, moved), ...back] : back };
}

type MovedWords = { title: string; count?: number; label: string; open: boolean; top?: boolean };

/** Whether a move's notice says where it went (placeMovedNotice): made with a page open, or one page to a place's top. */
function namesPlace({ count = 1, open, top }: MovedWords) {
  return open || Boolean(top) && count === 1;
}

/** The words of a move's notice (placeMovedNotice), by which a notice withdrawn is found. */
export function movedMessage(t: Translate, words: MovedWords) {
  const { title, count = 1, label } = words;
  if (namesPlace(words)) return movedNotice(t, { title }, label, count);
  return count > 1 || !title ? t("moveToDialog:toast.movedCount", { count }) : t("moveToDialog:toast.movedOne", { title });
}
