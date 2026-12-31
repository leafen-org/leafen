import { useCallback, useRef, useState, useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import { CommentIcon } from "@/icons/leafen";
import type { VisitorDiscussions } from "@/lib/visitorDiscussions";
import { PageDiscussionsPopover } from "@/components/comments/PageDiscussionsPopover";
import { pageDiscussions } from "./usePageCommentSummary";
import { styles } from "./topBarStyles";

/**
 * A web link's visitor's "댓글" in the page's bar: always there, it opens the page's "토론" to read —
 * the open discussions, or every one after "모두 보기". Its comments are the
 * ones the page's marks and cards are drawn from (visitorDiscussions.ts),
 * read again when it opens, so a visitor sees them all as they are then.
 */
export function PublicDiscussionsButton({ pageId, discussions: { service } }: {
  pageId: string;
  discussions: VisitorDiscussions;
}) {
  const { t } = useTranslation("topBar");
  const trigger = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const [all, setAll] = useState(false);
  // Whether the read asked for as it opened has answered.
  const [read, setRead] = useState(false);
  const subscribe = useCallback((listener: () => void) => service.subscribe(pageId, listener), [pageId, service]);
  const snapshot = useSyncExternalStore(subscribe, () => service.getSnapshot(pageId));

  function toggle() {
    if (open) { setOpen(false); return; }
    setAll(false);
    setRead(false);
    setOpen(true);
    // Refused — taken away meanwhile, or the network — it shows what was read last: the page's own check says so.
    void service.load(pageId, true).catch(() => {}).finally(() => setRead(true));
  }

  const { discussions, latestReplies, replies } = pageDiscussions(snapshot.comments);
  return (
    <>
      <button ref={trigger} type="button" className={`${styles.iconAction} ${styles.commentAction}`} data-public-discussions
        aria-haspopup="dialog" aria-expanded={open} title={t("discussionsTip")} aria-label={t("comment")} onClick={toggle}>
        <CommentIcon size="regular" aria-hidden="true" />
      </button>
      {open && read ? (
        <PageDiscussionsPopover anchor={trigger} pageId={pageId} session={null} visitor showResolved={all}
          discussions={discussions} latestReplies={latestReplies} replies={replies}
          actorProfiles={snapshot.actorProfiles} onOpenAll={() => setAll(true)} onClose={() => setOpen(false)} />
      ) : null}
    </>
  );
}
