import { useMemo, type MouseEvent, type ReactNode } from "react";
import type { GraphBlock } from "@/contentGraph";
import { CommentLinkCard, CommentMention, commentHref, linkedComment } from "@/components/comments/CommentLinkCard";
import { mentionedCommentId } from "@/lib/blockAddress";
import { titleWithClosedMentions } from "@/lib/closedMentions";
import { usePageLinkTarget } from "@/lib/pageLinkTargets";
import { useNamedPage, type HeldPageName } from "@/lib/pageNames";
import { openPagePeek } from "@/lib/pagePeek";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { pushRoute } from "@/lib/router";
import type { Page, TextSpan } from "@/lib/types";
import { blockItemText } from "./blockItemLabels";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import styles from "./editorStyles.generated.module.css";

type CommentPageHeld = HeldPageName & { kind?: string; hasContent?: boolean };

/**
 * A comment an address in the page's text names (CommentLinkCard.tsx), as the
 * server reads it for this reader, and the page it is on by its name and icon
 * now. `read` once the server said; `linked` null for a comment they can't
 * read, or gone.
 */
export function useCommentLink(adapter: NativeEditorGraphAdapter, commentId: string | undefined) {
  const target = usePageLinkTarget(commentId ? adapter.session : null, adapter.pageId, "comment", commentId ?? "");
  const pageId = target?.pageId ?? "";
  // The list's record of the page, or what the server says of one it lacks (a row's), named as everywhere now.
  const page = useNamedPage(useMemo((): CommentPageHeld | undefined => adapter.moveContext?.pages.find((candidate) => candidate.id === pageId)
    ?? (pageId ? { id: pageId, title: target?.title, icon: target?.icon, iconType: target?.iconType, hasContent: target?.hasContent } : undefined),
  [adapter.moveContext?.pages, pageId, target]));
  const linked = useMemo(() => linkedComment(target), [target]);
  const name = titleWithClosedMentions(page?.title ?? "", page?.titleSpans as TextSpan[] | undefined) || untitledPageDisplayTitle(page ?? "page");
  return {
    read: target !== undefined, linked, pageId, userId: adapter.session?.user.id ?? "",
    href: pageId && commentId ? commentHref(pageId, commentId) : "",
    page: { pageId, name, icon: { ...page, icon: page?.icon ?? "", iconType: (page?.iconType ?? "none") as Page["iconType"] } },
  };
}

/** A press on a comment's link goes to the comment in the app, its new tab or window left to the browser. */
function goToComment(event: MouseEvent<HTMLAnchorElement>, href: string) {
  if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
  event.preventDefault();
  pushRoute(href);
}

/**
 * A link block that names a comment: its card. One the reader can't read, or
 * gone, is what a link block draws of it (`instead`), without its words.
 */
export function CommentLinkBlock({ adapter, block, commentId, instead }: {
  adapter: NativeEditorGraphAdapter;
  block: GraphBlock;
  commentId: string;
  instead: ReactNode;
}) {
  const link = useCommentLink(adapter, commentId);
  if (link.read && !link.linked) return instead;
  return <div className={styles.commentLinkWrap} contentEditable={false} data-comment-link={block.id}>
    {link.linked ? <CommentLinkCard linked={link.linked} page={link.page} userId={link.userId} href={link.href}
      onClick={(event) => goToComment(event, link.href)} />
      // Its room while it is read, so that nothing below moves as it comes.
      : <div className={styles.commentLinkToCome}>{blockItemText("pageLink.comment")}</div>}
  </div>;
}

/** A mention of a comment in a line; `instead` for any other mention, and for one the reader can't read: its page's alone. */
export function CommentMentionPiece({ adapter, span, instead }: {
  adapter: NativeEditorGraphAdapter;
  span: TextSpan;
  instead: ReactNode;
}) {
  const link = useCommentLink(adapter, mentionedCommentId(span.blockId));
  if (!link.linked || link.pageId !== span.pageId) return instead;
  return <CommentMention linked={link.linked} page={link.page} userId={link.userId} href={link.href} onClick={(event) => {
    // As a page's mention opens (textBlockMentionClicks.ts): a new tab with ⌘ or Ctrl, the page beside with ⌥.
    if (event.button === 0 && (event.metaKey || event.ctrlKey)) {
      event.preventDefault();
      window.open(link.href, "_blank", "noopener,noreferrer");
    } else if (event.button === 0 && event.altKey && !event.shiftKey) {
      event.preventDefault();
      openPagePeek(link.pageId);
    } else goToComment(event, link.href);
  }} />;
}
