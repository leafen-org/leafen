import { i18next } from "@/i18n";
import { authenticatedProductErrorMessage } from "@/lib/authenticatedProductErrors";
import { moveRefusalWords } from "@/lib/moveRefusalWords";
import type { NativePageMetadataChange } from "@/lib/nativePageMetadata";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { isServerUnreachable } from "@/lib/settingsErrors";
import { errorField } from "@/lib/errorField";

/**
 * What a change to a page the server refused, or couldn't take, says
 * (changePageMetadata): why, when the server named a reason one can act on,
 * or else what didn't happen — the trash or the restore, the archive, the
 * lock, the move, the icon, the cover, or its look. A name's says the title
 * save's own words, and a server out of reach that it isn't saved. Before,
 * every change but a move said the title's ("현재 제목을 확인하세요").
 * One whose page, or the page a move sends it into, is gone since the screen
 * read it says so (goneMeanwhileWords). `moves`: whether the change puts the page elsewhere.
 */
export function pageChangeFailureWords(change: NativePageMetadataChange, moves: boolean, error: unknown): string {
  if (isServerUnreachable(error) || change.title !== undefined) return authenticatedProductErrorMessage(error, "pageTitleUpdate");
  return moveRefusalWords(error, goneMeanwhileWords(error, change.parentId) || i18next.t(failedChange(change, moves)));
}

/**
 * What a change refused as not found (404) says: what it changes — the page,
 * a database item, or the page a move sends it into (`destination`, named by
 * the refusal) — was deleted for good elsewhere, or closed to the person,
 * since the screen showing it read it; the screen's own list is read again
 * as it says it. "" for any other failure.
 */
export function goneMeanwhileWords(error: unknown, destination?: string): string {
  if (errorField(error, "status") !== 404) return "";
  return i18next.t(destination && errorField(error, "targetId") === destination
    ? "rowMenu:toast.destinationGoneMeanwhile" : "rowMenu:toast.pageGoneMeanwhile");
}

function failedChange(change: NativePageMetadataChange, moves: boolean) {
  if (change.inTrash !== undefined) return change.inTrash ? "rowMenu:toast.couldntMoveToTrash" : "rowMenu:toast.couldntRestorePage";
  if (change.isArchived !== undefined) return change.isArchived ? "rowMenu:toast.couldntArchivePage" : "rowMenu:toast.couldntUnarchivePage";
  if (change.isLocked !== undefined) return "rowMenu:toast.couldntChangePageLock";
  if (moves) return "pageTreeItem:couldntMovePage";
  if (change.icon !== undefined || change.iconType !== undefined) return "rowMenu:toast.couldntChangeIcon";
  if (change.cover !== undefined || change.coverPosition !== undefined) return "rowMenu:toast.couldntChangeCover";
  // Its font, its text size and width, and what it shows beside its words.
  return "rowMenu:toast.couldntChangePageStyle";
}

/**
 * changePageMetadata's false, as its caller throws it: the change was refused
 * and said why already (pageChangeFailureWords), so the caller says nothing
 * more (2026-11-30: a page unlocked from the top bar as it went to the trash
 * said "휴지통에 있는 페이지는 …" and, under it, the bar's own "페이지 잠금을 바꾸지
 * 못했습니다"; a menu's trash and archive, the banners and the library did so too).
 */
export class PageChangeSaid extends Error {
  constructor() {
    super("The page change was refused, and said why.");
    this.name = "PageChangeSaid";
  }
}

/** A page change's answer, or PageChangeSaid thrown for its false. */
export function pageChangeLanded<T>(result: T | false): T {
  if (result === false) throw new PageChangeSaid();
  return result;
}

/**
 * Says the failure of a page change its caller made: nothing for one said
 * already (PageChangeSaid), else why it was held — the page in the trash or
 * locked (productErrorHeldMeaning.ts) — or gone since (goneMeanwhileWords), or `failed`, the caller's words.
 */
export function sayPageChangeFailure(notify: (message: string, tone: "error") => void, error: unknown, failed: string) {
  if (error instanceof PageChangeSaid) return;
  notify(heldRefusalReason(error) || goneMeanwhileWords(error) || failed, "error");
}
