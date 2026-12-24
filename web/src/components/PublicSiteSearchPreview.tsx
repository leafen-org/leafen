import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { LinkIcon, OpenInNew } from "@/icons/leafen";
import { copyText } from "@/lib/copyText";
import type { Place } from "@/lib/pagePath";
import { useOptionalProductToast } from "@/lib/productToast";
import type { PublicContentPageDocument } from "@/lib/publicContentDocument";
import { hasExplicitPageIcon, PageIconGlyph } from "@/components/page/PageIcon";
import { PageTitleText, PlaceWithCustomEmoji, useCustomEmojiTitles } from "@/components/page/TitleWithCustomEmoji";
import { publicPreviewBlocks } from "@/components/editor/publicMentionCards";
import { HighlightedText } from "@/components/search/SearchResults";
import { SearchPagePreview, type PreviewLineBlock } from "@/components/search/SearchPagePreview";
import type { Page } from "@/types";
import styles from "@/components/search/SearchHighlightPanel.module.css";
import { pageLineWords } from "@/lib/textDirection";

// How long the keys rest on a page before its body is read, as the app's search preview waits.
const READ_DELAY_MS = 120;

/**
 * The preview beside a site's search: the app's search preview card
 * (SearchHighlightPanel) — its link and open buttons, the grey band, the
 * page's place with the words found in it marked, its title, then its body as
 * the visitor reads it. Each page's body is read once a search.
 */
export function PublicSiteSearchPreview({ page, place, query, emojiTitles, workspaceId, read, href, onOpen }: {
  page: Page | null;
  place: Place;
  query: string;
  emojiTitles: ReturnType<typeof useCustomEmojiTitles>;
  workspaceId: string;
  read: (pageId: string, signal: AbortSignal) => Promise<PublicContentPageDocument>;
  href: (pageId: string) => string;
  onOpen: (pageId: string) => void;
}) {
  const { t } = useTranslation("searchDialog");
  const toast = useOptionalProductToast();
  const bodies = useRef(new Map<string, PreviewLineBlock[]>());
  const [body, setBody] = useState<{ pageId: string; blocks: PreviewLineBlock[] } | null>(null);
  const pageId = page?.id ?? "";
  const kept = pageId ? bodies.current.get(pageId) : undefined;

  useEffect(() => {
    if (!pageId || bodies.current.has(pageId)) return;
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      read(pageId, controller.signal).then((opened) => {
        const blocks = publicPreviewBlocks(opened.graph);
        bodies.current.set(pageId, blocks);
        setBody({ pageId, blocks });
      }).catch(() => undefined);
    }, READ_DELAY_MS);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [pageId, read]);

  if (!page) {
    return <aside className={styles.highlightPanel} data-searching={query ? "" : undefined} aria-hidden="true"><div className={styles.highlightCard} /></aside>;
  }
  const blocks = body?.pageId === pageId ? body.blocks : kept;
  return (
    <aside className={styles.highlightPanel} data-searching={query ? "" : undefined} aria-label={t("highlights.label")} data-search-highlights>
      <div className={styles.highlightCard}>
        <div className={styles.highlightButtons}>
          {/* The page's address, through the one way the screens copy (a card to copy by hand where the
              browser refuses), saying it copied as the app's search preview does. */}
          <button type="button" aria-label={t("highlights.copyLink")} data-search-highlight-copy
            onClick={() => void copyText(new URL(href(page.id), window.location.href).href)
              .then((copied) => { if (copied) toast?.notify(t("highlights.copiedLink"), "success"); })}>
            <LinkIcon size="small" aria-hidden="true" />
          </button>
          <button type="button" aria-label={t("highlights.open")} data-search-highlight-open onClick={() => onOpen(page.id)}>
            <OpenInNew size="small" aria-hidden="true" />
          </button>
        </div>
        <div className={styles.highlightBand}>
          {hasExplicitPageIcon(page) ? (
            <span className={styles.highlightIcon} data-search-highlight-icon>
              <PageIconGlyph page={page} size={48} box={48} fallback="none" />
            </span>
          ) : null}
        </div>
        <div className={styles.highlightBody}>
          {/* Its place marks the words found in it. */}
          {place.length ? <PlaceWithCustomEmoji place={place} titles={emojiTitles} className={styles.highlightPath}
            drawText={(text) => <HighlightedText text={text} query={query} />} /> : null}
          <div className={styles.highlightTitle} {...pageLineWords()}><PageTitleText page={page} /></div>
          {blocks ? <SearchPagePreview blocks={blocks} workspaceId={workspaceId} /> : null}
        </div>
      </div>
    </aside>
  );
}
