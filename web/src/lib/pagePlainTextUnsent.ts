import type { Page } from "@/types";
import { errorField } from "./errorField";
import { onChangeAnswered } from "./leavingSendsOnce";
import { onRefusedElsewhere } from "./refusedElsewhere";

/*
 * A page's plain text (its '페이지 내용' field) this device has and the server
 * hasn't taken yet, laid over what the page list reads of the page, at the
 * list's one boundary (useAuthenticatedBootstrap.ts setData): every read of
 * the list — whole, the pages changed since it, the open page read again, a
 * change's answer that hands the page back — carries the page's text as the
 * server held it when it read, and a read the server answered late held what
 * it had before the words typed meanwhile. Taken whole, it put the field back
 * to that and the words typed after were gone from the screen, and from the
 * server once the next letter sent the field as it now was (2026-12-08, the NAS
 * condition, text typed while the server made a 60,000-line Undo: "seedabcdef"
 * read back as "seedabcd" five seconds after "ef" was typed, with no refusal).
 *
 * A text is the device's from when it is typed (noteTextWritten) or when a turn
 * of the outbox sends one kept on the device (nativePageTextChain.ts), till the
 * server took it — its answer heard here, or by a tab beside that sent it
 * (leavingSendsOnce.ts) — and a read at least as new as that answer, by the
 * page's cursor, which each write of the page moves on, lists the page; or
 * till the server refused it for good. A read older than that keeps the
 * device's text over its own; one at or past it stands, someone else's words
 * after it too. The list's own copy of the page holds the text as typed, its
 * cursor moved on by older texts' answers, so the text in it says nothing of
 * the server's.
 */
type Unsent = { content: string; createdAt: number; mutationId: string; answered: number | null };

const unsent = new Map<string, Unsent>();

/** A page's text written here, or kept here and going (`text`): the newest of the page's is shown over reads. */
export function noteTextWritten(text: { pageId: string; content: string; createdAt: number; mutationId: string }) {
  const was = unsent.get(text.pageId);
  if (was && was.createdAt > text.createdAt) return;
  if (was && was.mutationId === text.mutationId) return;
  unsent.set(text.pageId, { content: text.content, createdAt: text.createdAt, mutationId: text.mutationId, answered: null });
}

/** The server took a page's text written at `createdAt`, answering the page's `cursor` (none known: it stands now). */
export function noteTextTaken(pageId: string, createdAt: number, cursor: number | null | undefined) {
  const was = unsent.get(pageId);
  if (!was || was.createdAt > createdAt) return;
  if (typeof cursor === "number" && Number.isSafeInteger(cursor)) was.answered = Math.max(was.answered ?? cursor, cursor);
  else unsent.delete(pageId);
}

/** A page's text written at `createdAt` goes no more: refused for good, or not kept nor sent. */
export function noteTextLetGo(pageId: string, createdAt: number) {
  const was = unsent.get(pageId);
  if (was && was.createdAt <= createdAt) unsent.delete(pageId);
}

/** A page list with the texts this device has over what it read of their pages. */
export function withPlainTextsUnsent<List extends { pages: Page[] }>(list: List): List {
  if (!unsent.size) return list;
  let pages: Page[] | null = null;
  for (const [pageId, text] of unsent) {
    const at = list.pages.findIndex(({ id }) => id === pageId);
    if (at < 0) continue;
    const page = list.pages[at];
    // Read at the answer or after it: the list's stands.
    if (text.answered !== null && page.cursor >= text.answered) {
      unsent.delete(pageId);
      continue;
    }
    if (page.content === text.content) continue;
    pages ??= [...list.pages];
    pages[at] = { ...page, content: text.content };
  }
  return pages ? { ...list, pages } : list;
}

// A text a tab beside sent, its answer told here (leavingSendsOnce.ts): the page's PATCH answer, its receipt's cursor.
onChangeAnswered((mutationId, answer) => {
  for (const [pageId, text] of unsent) {
    if (text.mutationId !== mutationId) continue;
    const receipt = answer && typeof answer === "object" ? Reflect.get(answer, "receipt") : null;
    noteTextTaken(pageId, text.createdAt, receipt && typeof receipt === "object" ? Reflect.get(receipt, "cursor") : null);
  }
});

// One a tab beside sent and the server refused for good (refusedElsewhere.ts).
onRefusedElsewhere(({ written }) => {
  const mutationId = errorField(written, "mutationId");
  for (const [pageId, text] of unsent) if (text.mutationId === mutationId) unsent.delete(pageId);
});
