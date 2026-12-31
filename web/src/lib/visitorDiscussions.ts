import type { CommentApi } from "@/commentApi";
import type { CommentRecord } from "@/commentWire.generated";
import { quoteRange } from "@/components/comments/commentModel";
import { suggestionFacts } from "@/components/comments/suggestionModel";
import type { GraphReadItem } from "@/contentGraph";
import type { PublicContentDiscussionsResult, PublicDiscussionComment } from "@/publicContentWire.generated";
import type { Session } from "@/types";
import { commentServiceFor, nativeComment, type CommentService, type NativeComment } from "./commentService";

/** A part of a public page's discussions, oldest first, as the page's source answers them. */
export type VisitorDiscussionsRead = (
  pageId: string, cursor?: string, options?: { signal?: AbortSignal },
) => Promise<PublicContentDiscussionsResult>;

/** What a page as a visitor has it holds of its discussions: the blocks they stand on and the threads its words are marked with. */
export type DiscussedPage = { blocks: ReadonlySet<string>; marks: ReadonlySet<string> };

/**
 * A page's discussions as a visitor reads them. The marks on the page's words
 * and blocks, the cards beside its text and the bar's "토론" are the ones its
 * people have, drawn from the same comments service: `session` is what they
 * read it by, no one's and with no token, and its comments come from the
 * page's public answer alone. So a visitor is told nothing in a card that the
 * bar's "토론" doesn't tell, and has none of what a card offers someone with
 * an account (commentPermissions.ts).
 */
export type VisitorDiscussions = {
  session: Session;
  service: CommentService;
  /** Says what the page holds now, once all of it is read, and reads its discussions again when they are behind it. */
  hold(pageId: string, page: DiscussedPage): void;
};

export function visitorDiscussions(read: VisitorDiscussionsRead): VisitorDiscussions {
  const held = new Map<string, DiscussedPage>();
  // Threads a page's words were marked with that its discussions, read again, didn't have: deleted ones keep their mark.
  const askedFor = new Set<string>();
  const session: Session = { token: "", user: { id: "", email: "", name: "" } };
  const transport: Pick<CommentApi, "listComments"> = {
    async listComments(_session, pageId, { cursor }, signal) {
      const answer = await read(pageId, cursor, { signal });
      const page = held.get(pageId);
      return {
        items: answer.items.map((item) => visitorComment(pageId, item, page)),
        actorProfiles: answer.people, sourceRevision: answer.sourceRevision,
        nextCursor: answer.nextCursor, hasMore: Boolean(answer.nextCursor),
      };
    },
  };
  // The one service everything that shows these comments finds by this session (commentServiceFor).
  const service = commentServiceFor(session, transport as CommentApi);
  return {
    session, service,
    hold(pageId, page) {
      held.set(pageId, page);
      const { comments, sourceRevision } = service.getSnapshot(pageId);
      // Not read yet, they are read against what the page holds then.
      if (sourceRevision === null) return;
      const known = new Set(comments.map((comment) => comment.id));
      const unknown = [...page.marks].filter((id) => !known.has(id) && !askedFor.has(id));
      unknown.forEach((id) => askedFor.add(id));
      if (unknown.length || comments.some((comment) => standsNowhere(comment, page) !== Boolean(comment.originalGone))) {
        void service.load(pageId, true).catch(() => {});
      }
    },
  };
}

/**
 * Whether a discussion has no place on the page as the visitor has it: its
 * words or its block are gone, or it is a suggested edit, whose words the
 * page doesn't show. It is still listed in "토론".
 */
function standsNowhere(comment: NativeComment, page: DiscussedPage | undefined) {
  if (comment.parentId || !comment.blockId) return false;
  if (suggestionFacts(comment)) return true;
  if (!page) return false;
  return quoteRange(comment.body) ? !page.marks.has(comment.id) : !page.blocks.has(comment.blockId);
}

function visitorComment(pageId: string, item: PublicDiscussionComment, page: DiscussedPage | undefined): CommentRecord {
  const record: CommentRecord = { ...item, workspaceId: "", pageId, revision: 0, updatedAt: item.createdAt };
  return standsNowhere(nativeComment(record), page) ? { ...record, originalGone: true } : record;
}

// A block's own marks, kept while the block is as it was: a page followed as it changes keeps the blocks that didn't.
const blockMarks = new WeakMap<object, readonly string[]>();

function marksIn(value: unknown, found: Set<string>) {
  if (Array.isArray(value)) {
    for (const each of value) marksIn(each, found);
  } else if (value && typeof value === "object") {
    for (const [key, each] of Object.entries(value)) {
      if (key === "commentId" && typeof each === "string") each.split(" ").forEach((id) => found.add(id));
      else marksIn(each, found);
    }
  }
}

function marksOf(block: { content?: unknown; type?: unknown }): readonly string[] {
  let marks = blockMarks.get(block);
  if (!marks) {
    const found = new Set<string>();
    // A link to a comment names it as marked words do, but is no place of it.
    if (block.type !== "link_to_page") marksIn(block.content, found);
    blockMarks.set(block, marks = [...found].filter(Boolean));
  }
  return marks;
}

/** What a page read whole holds of its discussions, as its blocks say. */
export function discussedPage(graph: readonly GraphReadItem[]): DiscussedPage {
  const blocks = new Set<string>(), marks = new Set<string>();
  for (const item of graph) {
    if (item.kind !== "block") continue;
    blocks.add(item.value.id);
    marksOf(item.value).forEach((id) => marks.add(id));
  }
  return { blocks, marks };
}
