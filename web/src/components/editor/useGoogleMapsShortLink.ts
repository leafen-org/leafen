import { useEffect, useState } from "react";
import type { GraphBlock } from "@/contentGraph";
import type { Session } from "@/types";
import { createUrlMetadataApi } from "@/urlMetadataApi";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { googleMapsPageLink, googleMapsShortLink } from "./googleMapsFrame";
import { safeUrl } from "./richtextUrlPolicy";

/** A Google Maps page's address as given, or "" for any other value. */
function mapsPageOf(value: unknown) {
  try {
    return typeof value === "string" && /^https:/iu.test(value) && googleMapsPageLink(new URL(value)) ? value : "";
  } catch {
    return "";
  }
}

/** The Google Maps page a short link leads to, followed once a tab; "" for none. */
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
    return safe && /^https?:/iu.test(safe) && googleMapsShortLink(new URL(safe)) ? safe : "";
  } catch {
    return "";
  }
}

/**
 * The Google Maps page an embed's short link (maps.app.goo.gl/…) leads to,
 * which its frame draws (a shared place link drawn as the place's card and
 * pin). The server's link
 * reader follows it once and the block keeps the page beside the link, so it
 * draws at once next time and for readers; the link itself stays as given.
 * Undefined for another link, "" while it is being followed or when it leads
 * to no Maps page.
 */
export function useGoogleMapsShortLink(adapter: NativeEditorGraphAdapter, block: GraphBlock): string | undefined {
  const link = typeof block.content.url === "string" ? block.content.url : "";
  const short = shortLinkOf(link);
  const kept = block.content.metadataUrl === link ? mapsPageOf(block.content.mapUrl) : "";
  const [read, setRead] = useState({ link: "", page: "" });
  useEffect(() => {
    if (!short || kept || !adapter.session) return;
    let shown = true;
    void readMapsPage(adapter.session, short).then((page) => {
      if (!shown || !page || !adapter.isCurrent() || adapter.signal.aborted) return;
      setRead({ link, page });
      if (adapter.readOnly) return;
      const live = adapter.graph.blocks.find((candidate) => candidate.id === block.id);
      if (!live || live.content.url !== link) return;
      const place = { mapUrl: page, metadataUrl: link };
      if (adapter.fillBlock) adapter.fillBlock(live, place);
      else adapter.updateBlock(live, place);
    });
    return () => { shown = false; };
  }, [adapter, block.id, kept, link, short]);
  if (!short) return undefined;
  return kept || (read.link === link ? read.page : "");
}
