import { useTranslation } from "react-i18next";
import { loadSession } from "@/lib/authSessionStore";
import { plainTitleOf, titleWithClosedMentions } from "@/lib/closedMentions";
import { usePageLinkTarget } from "@/lib/pageLinkTargets";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { ownWords } from "@/lib/textDirection";
import type { Page } from "@/types";
import type { PageHistoryBlock } from "@/pageHistoryWire.generated";
import { linkedTarget } from "./editor/pageBlock";
import { EmojiGlyph, PageIconGlyph } from "./page/PageIcon";
import { blockPreviewText } from "./pageHistoryPreviewText";
import styles from "./PageHistoryPreview.module.css";

/**
 * The icon and name of a page's line in a version, a sub-page's or a link's,
 * as the page's body names it: by the reader's own list of pages, else as the
 * server says what it leads to — a database's page, a database or a comment is
 * in no list — with nothing named until it has, and "액세스 권한 없음" for a link
 * to what the reader can't open. Read only by the list, each of those stood as
 * "새 페이지", a page nobody named.
 */
export function PageHistoryPageLine({ block, pageId, page }: {
  block: PageHistoryBlock;
  /** The page the version is of, whose reader follows its links. */
  pageId: string;
  /** The page it names, when the reader's list has it. */
  page?: Page;
}) {
  const { t } = useTranslation("blockItem");
  const target = linkedTarget(block.content);
  const targetId = target.id || (block.type === "child_page" ? block.id : "");
  const closed = block.content.pageLinkUnavailable === true;
  const read = usePageLinkTarget(page || closed ? null : loadSession(), pageId, target.kind, targetId);
  if (closed || (!page && read?.available === false && !read.copying)) {
    return <PageHistoryNoAccess words={t("pageLink.noAccess")} />;
  }
  const stored = blockPreviewText(block);
  const untitled = page ?? (read?.sourceTitles ? { kind: "database", sourceTitles: read.sourceTitles } : target.kind === "database" ? "database" : "page");
  const name = target.kind === "comment" ? t("pageLink.comment")
    : page ? plainTitleOf(page) || untitledPageDisplayTitle(untitled)
    : read && !read.copying ? titleWithClosedMentions(read.title || stored) || untitledPageDisplayTitle(untitled) : stored;
  const icon = page ?? {
    icon: read?.icon ?? "", iconType: (read?.iconType ?? "none") as Page["iconType"],
    kind: target.kind === "database" ? "database" : undefined, ...(typeof read?.hasContent === "boolean" ? { hasContent: read.hasContent } : {}),
  };
  return <>
    <span className={styles.historyPreviewPageIcon} aria-hidden="true" data-history-page-icon>
      {target.kind === "comment" ? <EmojiGlyph emoji="💬" /> : page || read ? <PageIconGlyph page={icon} size={18} emojiBox={22} /> : null}
    </span>
    <span className={styles.historyPreviewBlockText} {...ownWords()}>{name || "\u200b"}</span>
  </>;
}

/** The line of a link, or of a linked database, to what the reader can't open: nothing of it is named. */
export function PageHistoryNoAccess({ words }: { words: string }) {
  return <>
    <span className={styles.historyPreviewPageIcon} aria-hidden="true" data-history-page-icon>↗</span>
    <span className={styles.historyPreviewBlockText} data-history-page-no-access {...ownWords()}>{words}</span>
  </>;
}
