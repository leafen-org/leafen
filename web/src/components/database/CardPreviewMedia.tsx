"use client";

import { useEffect, useRef, useState, useSyncExternalStore } from "react";
export type PageContentPreviewTransport = (
  pageId: string,
  expectedRevision?: number,
) => Promise<{ pageId: string; previewUrl?: string; revision: number }>;
export type WorkspaceFileHook = (
  value: string | undefined,
  dataPrefixes?: string[],
  options?: { width?: FilePreviewWidth },
) => { url: string; failedStatus: number; away?: boolean };
import type { DatabaseRowPageBodyBlock } from "@/databaseRowPageWire.generated";
import { filePreviewWidth, type FilePreviewWidth } from "@/lib/fileUrls";
import { cardPreviewLine, cardPreviewOfPage, useCardPageContent, type CardPageContent } from "@/lib/cardPageContent";
import { useBackgroundImageFailure } from "@/lib/imageLoadFailure";
import type { DbProperty, Page } from "@/lib/types";
import { ShowsWhenConnected } from "../ShowsWhenConnected";
import { CoverCredit } from "../page/CoverCredit";
import { PageIconGlyph } from "../page/PageIcon";
import { FeedPostBlocks } from "./FeedPostBlocks";
import styles from "./CardPreviewMedia.module.css";
import { cardPreviewContentRead } from "./cardPreviewModePolicy";
import { cardCoverValue, coverBackground } from "./cardPreviewValue";

const NO_DATABASES = new Map();
const noSubscription: CardPageContent["subscribe"] = () => () => {};

export function CardPreviewMedia({
  row,
  props,
  coverProperty,
  fitImage,
  coverClassName,
  iconClassName,
  iconSize,
  collapseEmptyPageContent = false,
  collapseEmptyCover = false,
  getPageContentPreview,
  useWorkspaceFile,
}: {
  row: Page;
  props: DbProperty[];
  coverProperty?: string;
  fitImage: boolean;
  coverClassName: string;
  iconClassName: string;
  iconSize: number;
  collapseEmptyPageContent?: boolean;
  /** A card whose cover or file is missing draws no preview. */
  collapseEmptyCover?: boolean;
  getPageContentPreview: PageContentPreviewTransport;
  useWorkspaceFile: WorkspaceFileHook;
}) {
  const contentRead = cardPreviewContentRead(coverProperty);
  const pageContentMode = contentRead !== null;
  const preview = contentRead === "preview";
  // "페이지 콘텐츠" draws the page's first block small (cardPreviewLine), or the
  // official API's page_content the first picture in the page's first blocks,
  // else its first lines (cardPreviewOfPage) — read once the card comes near
  // the screen; a viewer without the reader (a view link) keeps the
  // page's first image.
  const pageContent = useCardPageContent();
  const contentMode = pageContentMode && pageContent !== null;
  const changes = useSyncExternalStore(pageContent?.subscribe ?? noSubscription, () => pageContent?.changes(row.id) ?? 0);
  const element = useRef<HTMLDivElement>(null);
  const [near, setNear] = useState(false);
  const [blocks, setBlocks] = useState<readonly DatabaseRowPageBodyBlock[] | null>(null);
  useEffect(() => {
    if (!contentMode || near) return;
    const target = element.current;
    if (!target || typeof IntersectionObserver === "undefined") {
      setNear(true);
      return;
    }
    const observer = new IntersectionObserver((entries) => {
      if (entries.some((entry) => entry.isIntersecting)) setNear(true);
    }, { rootMargin: "300px" });
    observer.observe(target);
    return () => observer.disconnect();
  }, [contentMode, near]);
  useEffect(() => {
    if (!contentMode || !pageContent) {
      setBlocks(null);
      return;
    }
    if (row.hasContent === false && changes === 0) {
      setBlocks([]);
      return;
    }
    if (!near) return;
    let cancelled = false;
    // A body changed since, here or elsewhere, is read again; what was drawn
    // stands while it is read.
    pageContent.read(row.id, row.bodyRevision, preview)
      .then((read) => { if (!cancelled) setBlocks(read); })
      .catch(() => { if (!cancelled) setBlocks([]); });
    return () => { cancelled = true; };
  }, [changes, contentMode, near, pageContent, preview, row.bodyRevision, row.hasContent, row.id]);
  const [pageContentCover, setPageContentCover] = useState("");
  const [pageContentResolved, setPageContentResolved] = useState(false);
  useEffect(() => {
    if (!pageContentMode || contentMode) {
      setPageContentCover("");
      setPageContentResolved(false);
      return;
    }
    let cancelled = false;
    setPageContentCover("");
    setPageContentResolved(false);
    void getPageContentPreview(row.id, row.blockRevision)
      .then((result) => {
        if (
          !cancelled
          && result.pageId === row.id
          && (row.blockRevision === undefined || result.revision === row.blockRevision)
        ) {
          setPageContentCover(result.previewUrl ?? "");
          setPageContentResolved(true);
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [contentMode, pageContentMode, row.blockRevision, row.id]);

  const line = contentMode && blocks ? (preview ? cardPreviewOfPage(blocks) : cardPreviewLine(blocks)) : null;
  // A page whose first block is a picture shows it across the preview as a cover.
  const lineImage = line && "image" in line ? line.image : "";
  const rawCover = contentMode ? lineImage : pageContentMode
    ? pageContentCover
    : cardCoverValue(row, props, coverProperty);
  const gradientCover = rawCover.startsWith("linear-gradient") ? rawCover : "";
  // A card's cover comes at a card's size.
  const coverFile = useWorkspaceFile(
    gradientCover ? undefined : rawCover,
    ["data:image/"],
    { width: filePreviewWidth(320) },
  );
  const resolvedCover = coverFile.url;
  // A cover that couldn't be loaded, or whose file the server no longer
  // gives, leaves the card's own colour — no grey, no icon.
  const { failed, away } = useBackgroundImageFailure(gradientCover ? undefined : resolvedCover, coverFile.failedStatus, coverFile.away);
  const drawn = failed || away ? "" : gradientCover || resolvedCover;
  // One on its way keeps the card's picture place, no icon standing in for it meanwhile.
  const cover = drawn || rawCover;

  if (contentMode) {
    // A board's card with nothing to draw has no preview; a gallery's keeps
    // its empty one. While its page is read it stands without one too, and
    // takes it once there is a line to draw, so no card shrinks under the
    // others. The empty mark takes no room and tells when the card comes near
    // the screen.
    if (collapseEmptyPageContent && !blocks) return <div ref={element} data-page-content-preview="reading" />;
    if (collapseEmptyPageContent && !line) return null;
    if (lineImage) {
      return (
        <div ref={element} className={`${coverClassName} ${styles.cover}`} data-page-content-preview="ready"
          data-has-image={cover ? "true" : undefined} data-fit-image={fitImage ? "true" : undefined}
          data-image-failed={failed ? "true" : undefined}
          style={{ backgroundImage: coverBackground(drawn) }}>
          {failed ? null : <CoverCredit cover={lineImage} />}
          {away ? <ShowsWhenConnected small /> : null}
        </div>
      );
    }
    return (
      <div ref={element} className={`${coverClassName} ${styles.pageContent}`} data-page-content-preview={blocks ? "ready" : "reading"}>
        {line && ("block" in line || "blocks" in line) ? (
          <div className={styles.blocks} aria-hidden="true" inert>
            <FeedPostBlocks blocks={"block" in line ? [line.block] : line.blocks} databases={NO_DATABASES} look="card" />
          </div>
        ) : null}
      </div>
    );
  }
  // A published board's card the same: no preview until its picture is known.
  if (collapseEmptyPageContent && pageContentMode && (!pageContentResolved || !pageContentCover)) return null;
  if (collapseEmptyCover && !pageContentMode && !rawCover) return null;

  return (
    <div
      className={`${coverClassName} ${styles.cover}`}
      data-has-image={cover ? "true" : undefined}
      data-fit-image={fitImage ? "true" : undefined}
      data-image-failed={failed ? "true" : undefined}
      style={{ backgroundImage: coverBackground(drawn) }}
    >
      {failed ? null : <CoverCredit cover={rawCover} />}
      {away ? <ShowsWhenConnected small /> : null}
      {!cover && (
        <span className={iconClassName}>
          <PageIconGlyph
            page={{
              icon: row.icon ?? "",
              iconType: row.iconType,
              workspaceId: row.workspaceId,
              kind: row.kind,
              notionIcon: row.notionIcon,
              hasContent: row.hasContent,
            }}
            size={iconSize}
          />
        </span>
      )}
    </div>
  );
}
