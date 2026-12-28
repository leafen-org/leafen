import { createContext, useContext, useEffect, useState } from "react";
import {
  appendPublicContentPageWindow,
  changedPublicContentPage,
  type PublicContentPageDocument,
} from "./publicContentDocument";
import type { PublicCardsRead } from "./publicCardPageContent";
import type { PublicContentFollowing } from "./publicContentFollow";
import { followPublicPage } from "./publicPageFollowing";

// A published page opens its database pages in place: the share link or
// site it was opened from reads the database
// page, window by window, for the peek to show.

export type PublicPageSource = {
  /** Reads one window of a page the source shows. */
  read: (pageId: string, graphCursor: string | undefined, signal: AbortSignal) => Promise<PublicContentPageDocument>;
  /** Reads what its databases' cards draw from their rows' pages; without it (a view link, which opens no row's page) they draw none. */
  cards?: PublicCardsRead;
  /** The page its first address opens, which names none; without it no page is said to. */
  firstPageId?: string;
  /** Tells of a page's changes as they are made; without it the page stays as it was read. */
  follow?: PublicContentFollowing["follow"];
  /** A published site shows its pages with static read-only semantics. */
  site: boolean;
};

export const PublicPageSourceContext = createContext<PublicPageSource | null>(null);

export function usePublicPageSource() {
  return useContext(PublicPageSourceContext);
}

type PublicPageDocumentState = {
  pageId: string;
  document?: PublicContentPageDocument;
  failed?: boolean;
};

/** A page of the published source, shown as its windows arrive and then as it changes. */
export function usePublicPageDocument(pageId: string): PublicPageDocumentState {
  const source = usePublicPageSource();
  const [state, setState] = useState<PublicPageDocumentState>({ pageId });
  useEffect(() => {
    if (!source) return undefined;
    const controller = new AbortController();
    let stop: (() => void) | undefined;
    setState((current) => current.pageId === pageId ? current : { pageId });
    // A page shown already stays as it is till all of it is read again.
    const readWhole = async (signal: AbortSignal, arrived?: (document: PublicContentPageDocument) => void) => {
      let document = await source.read(pageId, undefined, signal);
      arrived?.(document);
      while (document.graphHasMore && document.graphNextCursor) {
        const cursor = document.graphNextCursor;
        document = appendPublicContentPageWindow(document, await source.read(pageId, cursor, signal), cursor);
        arrived?.(document);
      }
      return document;
    };
    const show = (document: PublicContentPageDocument) => {
      if (!controller.signal.aborted) setState({ pageId, document });
    };
    readWhole(controller.signal, (document) => setState((current) => (
      controller.signal.aborted || (current.document && document.graphHasMore) ? current : { pageId, document }
    ))).then((document) => {
      if (controller.signal.aborted || !source.follow || !document.marks) return;
      stop = followPublicPage({
        following: { follow: source.follow },
        pageId,
        marks: document.marks,
        change: (change) => {
          if (change.read) setState((current) => current.document ? { pageId, document: changedPublicContentPage(current.document, change) } : current);
        },
        read: (signal) => readWhole(signal).then((read) => {
          show(read);
          return { pageId, marks: read.marks ?? [] };
        }),
        ended: () => source.read(pageId, undefined, controller.signal).then(() => true, () => {
          if (!controller.signal.aborted) setState({ pageId, failed: true });
          return false;
        }),
      });
    }, () => {
      if (!controller.signal.aborted) setState((current) => ({ ...current, failed: true }));
    });
    return () => {
      controller.abort();
      stop?.();
    };
  }, [pageId, source]);
  return state.pageId === pageId ? state : { pageId };
}
