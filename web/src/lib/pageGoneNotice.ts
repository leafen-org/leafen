import { api } from "@/api";
import { request } from "@/apiTransport";
import { i18next } from "@/i18n";
import type { Session } from "@/types";
import type { PageActionAccess } from "@/workspaceMembershipWire.generated";
import { collectAuthenticatedContentGraph } from "./authenticatedContentGraph";
import { loadSession } from "./authSessionStore";
import { errorField } from "./errorField";
import { pageDeletedHere } from "./pagesDeletedHere";
import { appToastStack } from "./productToast";
import { joinSentences } from "./sentenceGap";
import { pageLinesOf, unsentPageLines } from "./unsentPageLines";
import { copyWrittenWords, copyWrittenWordsAction, wordsTypedIn } from "./writtenWordsCopy";
import { forgetYgoRecoveryPage, listYgoRecoveryUnsentPages } from "./ygoRecoveryLog";
import { forgetRefusedBlocks } from "./ygoRecoveryRefusedBlocks";

// What the person wrote on a page while away from the server, the page
// meanwhile deleted for good elsewhere, or closed to them: the server takes
// none of it, and they are told, with what they wrote to copy. Before, the
// page's screen said it wasn't found and the words written on it were never
// spoken of again, though its copy here still held them. The words are the
// lines they wrote alone (unsentPageLines.ts), as the page itself is no
// longer theirs to read. A page's text stays in its copy here until it is
// copied: the notice closed, or its tab, the next start tells of it again —
// or sends it, the page back meanwhile (keptPageTextSend.ts, the one place
// that finds such a page). What the outbox let go of as the server refused it
// — a title, a row's words — is held by the notice alone. Several pages gone
// at once are told of together. A page in the trash meanwhile, or theirs to
// read alone, takes none of it either: open, it says so itself
// (refusedTextLetGo.ts); left by then, it is told of here, and what they wrote
// goes to it once it takes edits again, unless it was copied.

/** Whether an answer about a page says it isn't there for this person, whoever asks. */
export function pageGoneAnswer(error: unknown): boolean {
  const status = errorField(error, "status");
  return status === 403 || status === 404;
}

/** Whether the server says a page still there takes no edits of this person's now, no operation holding it for a while. */
export function pageTakesNoEdits(session: Session, pageId: string): Promise<boolean> {
  return request<PageActionAccess>(`/pages/${encodeURIComponent(pageId)}?accessOnly=1`, {}, session)
    .then((access) => access.canEdit === false && !access.busy, () => false);
}

// `why` for a page that is there: one that takes no edits, or one that refused the blocks named in `blocks` alone.
type Left = { words: Map<string, string>; lines: string[]; through: number; why?: "closed" | "refused"; blocks?: readonly string[] };
const SAID = { closed: "syncStatusBadge:pageClosedText", refused: "syncStatusBadge:pageRefusedText" } as const;

// What is told of, by page, of the account it was written with.
const left = new Map<string, Left>();
let ofUser = "";
let shown = "";
let timer: ReturnType<typeof setTimeout> | undefined;
// The refusals of one page's changes and its text come a round trip apart.
const SETTLE_MS = 800;
const LINE_START = 30;

function leftOn(userId: string, pageId: string): Left {
  if (ofUser !== userId) left.clear();
  ofUser = userId;
  let page = left.get(pageId);
  if (!page) left.set(pageId, page = { words: new Map(), lines: [], through: 0 });
  return page;
}

const wordsOf = (page: Left) => [...page.words.values(), ...page.lines].filter((line) => line.trim());

function startOf(line: string): string {
  const characters = [...line.trim().split("\n")[0]];
  return characters.length > LINE_START ? `${characters.slice(0, LINE_START).join("").trimEnd()}…` : characters.join("");
}

function tellSoon() {
  clearTimeout(timer);
  timer = setTimeout(tell, SETTLE_MS);
}

function tell() {
  const stack = appToastStack(), userId = ofUser;
  if (shown) stack?.dismissMessage(shown);
  shown = "";
  const pages = [...left.values()].filter((page) => wordsOf(page).length > 0);
  if (!stack || !pages.length || loadSession()?.user.id !== userId) return;
  const line = startOf(wordsOf(pages[0])[0]);
  const held = pages.every((page) => page.words.size === 0);
  shown = joinSentences([
    pages.length > 1 ? i18next.t("syncStatusBadge:pagesGoneText", { count: pages.length, line })
      : i18next.t(pages[0].why ? SAID[pages[0].why] : "syncStatusBadge:pageGoneText", { line }),
    i18next.t(held ? "syncStatusBadge:pageGoneTextKept" : "syncStatusBadge:pageGoneTextCopyFirst"),
  ]);
  stack.notify(shown, "error", copyWrittenWordsAction(() => { void copy(userId); }));
}

async function copy(userId: string) {
  const told = [...left];
  const text = told.map(([, page]) => wordsOf(page).join("\n")).filter(Boolean).join("\n\n");
  if (!await copyWrittenWords(text)) return tellSoon();
  shown = "";
  for (const [pageId, page] of told) {
    if (left.get(pageId) === page) left.delete(pageId);
    // The rest of its text is on the page: the copy stays, of the refused blocks no more is said.
    if (page.blocks) {
      await forgetRefusedBlocks(userId, pageId, page.blocks).catch(() => undefined);
      continue;
    }
    // Copied, its text needs no place here; written in again since, it is told of again.
    const now = await listYgoRecoveryUnsentPages(userId).catch(() => []);
    if (now.some((unsent) => unsent.pageId === pageId && unsent.through === page.through)) await forgetYgoRecoveryPage(userId, pageId).catch(() => undefined);
  }
}

/**
 * Tells of the text a page's copy here keeps, the server having answered that
 * the page isn't there for this person, or — `closed` — takes none of it.
 */
export async function tellPageTextGone(session: Session, pageId: string, closed = false): Promise<void> {
  const userId = session.user.id;
  if (pageDeletedHere(userId, pageId)) return void await forgetYgoRecoveryPage(userId, pageId);
  const { lines, through } = await unsentPageLines(userId, pageId);
  if (!lines.length) return;
  Object.assign(leftOn(userId, pageId), { lines: lines.map(({ text }) => text), through, why: closed ? "closed" : undefined, blocks: undefined });
  tellSoon();
}

// The refused blocks told of in this tab, by page and account.
const refusedTold = new Map<string, string>();

/**
 * Tells of what was written in blocks of a page the server refused
 * (ygoRecoveryRefusedBlocks.ts), the page there and holding the rest of its
 * text: those it holds after all, made again or by another change, aren't.
 */
export async function tellRefusedBlocks(session: Session, pageId: string, blockIds: readonly string[]): Promise<void> {
  const userId = session.user.id, key = JSON.stringify([userId, pageId]);
  if (refusedTold.get(key) === blockIds.join(" ")) return;
  const read = await collectAuthenticatedContentGraph(session, pageId, null, () => true);
  if (!read) return;
  const there = new Set(read.graph.blocks.map((block) => block.id));
  const lines = await pageLinesOf(userId, pageId, blockIds.filter((id) => !there.has(id)));
  if (!lines.length) return forgetRefusedBlocks(userId, pageId, blockIds);
  refusedTold.set(key, blockIds.join(" "));
  Object.assign(leftOn(userId, pageId), { lines: lines.map(({ text }) => text), through: 0, why: "refused", blocks: blockIds });
  tellSoon();
}

/** The server holds a page's text after all, the page back for this person: nothing of it is told of any more. */
export function pageTextTaken(userId: string, pageId: string): void {
  if (ofUser === userId && left.delete(pageId) && shown) tellSoon();
}

/**
 * Whether a kept change the server refused was one of a page that isn't
 * there for this person, which this then tells of, beside the page's text:
 * a refusal of something else on a page still open to them is the sender's
 * to say.
 */
export async function tellRefusedChangeGone(session: Session, { error, pageId, written }: { error: unknown; pageId: string; written?: unknown }): Promise<boolean> {
  if (!pageGoneAnswer(error)) return false;
  const gone = await api.collaborationStateVector(session, pageId).then(() => false, pageGoneAnswer);
  if (!gone) return false;
  const userId = session.user.id;
  if (pageDeletedHere(userId, pageId)) return true;
  const words = wordsTypedIn(written);
  if (words.size) {
    const page = leftOn(userId, pageId);
    for (const [key, word] of words) page.words.set(key, word);
    tellSoon();
    return true;
  }
  // Its lines' words are in the page's copy here, told of as it is found gone.
  return (await unsentPageLines(userId, pageId)).lines.length > 0;
}
