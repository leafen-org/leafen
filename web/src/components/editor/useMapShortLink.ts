import { useEffect, useState } from "react";
import type { GraphBlock } from "@/contentGraph";
import type { Session } from "@/types";
import { createUrlMetadataApi } from "@/urlMetadataApi";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { googleMapsPageLink, googleMapsShortLink } from "./googleMapsFrame";
import { mapPageAlone, naverShortLink } from "./mapPageAlone";
import { safeUrl } from "./richtextUrlPolicy";

/** A Google Maps page's address, or a map's no frame draws (mapPageAlone), as given; "" for any other value. */
function mapsPageOf(value: unknown) {
  try {
    return typeof value === "string" && /^https:/iu.test(value) && (googleMapsPageLink(new URL(value)) || mapPageAlone(value)) ? value : "";
  } catch {
    return "";
  }
}

/** The map page a short link leads to, followed once a tab; "" for none. */
const reads = new Map<string, Promise<string>>();
function readMapsPage(session: Session, link: string): Promise<string> {
  let read = reads.get(link);
  if (!read) {
    read = createUrlMetadataApi().readUrlMetadata(session, link)
      .then((response) => mapsPageOf(response.metadata?.url), () => "");
    reads.set(link, read);
    // One that found nothing is tried again when the block is drawn again.
    void read.then((page) => { if (!page) reads.delete(link); });
  }
  return read;
}

function shortLinkOf(value: unknown) {
  const safe = typeof value === "string" ? safeUrl(value.trim()) : null;
  try {
    if (!safe || !/^https?:/iu.test(safe)) return null;
    const url = new URL(safe), naver = naverShortLink(url);
    return naver || googleMapsShortLink(url) ? { link: safe, naver } : null;
  } catch {
    return null;
  }
}

/**
 * The map page an embed's short link leads to: a Google Maps one
 * (maps.app.goo.gl/…), which its frame draws (a shared place link drawn as the
 * place's card and pin), and a Naver one (naver.me/…), whose map no frame
 * draws, shown as its card (mapPageAlone). The server's link reader follows
 * it once and the block keeps the page beside the link, so it draws at once
 * next time and for readers; the link itself stays as given.
 * Undefined for another link, and for a Naver one that leads to no map or
 * can't be followed here, which is framed as it is; "" while it is being
 * followed, or when a Google one leads to no Maps page.
 */
export function useMapShortLink(adapter: NativeEditorGraphAdapter, block: GraphBlock): string | undefined {
  const link = typeof block.content.url === "string" ? block.content.url : "";
  const found = shortLinkOf(link), short = found?.link ?? "";
  const kept = block.content.metadataUrl === link ? mapsPageOf(block.content.mapUrl) : "";
  // None is held for no link, which a page read as "" would be taken for.
  const [read, setRead] = useState<{ link: string; page: string } | null>(null);
  useEffect(() => {
    if (!short || kept || !adapter.session) return;
    let shown = true;
    void readMapsPage(adapter.session, short).then((page) => {
      if (!shown || !adapter.isCurrent() || adapter.signal.aborted) return;
      setRead({ link, page });
      if (!page || adapter.readOnly) return;
      const live = adapter.graph.blocks.find((candidate) => candidate.id === block.id);
      if (!live || live.content.url !== link) return;
      const place = { mapUrl: page, metadataUrl: link };
      if (adapter.fillBlock) adapter.fillBlock(live, place);
      else adapter.updateBlock(live, place);
    });
    return () => { shown = false; };
  }, [adapter, block.id, kept, link, short]);
  if (!found) return undefined;
  const followed = read?.link === link;
  const page = kept || (followed ? read.page : "");
  return !page && found.naver && (followed || !adapter.session) ? undefined : page;
}
