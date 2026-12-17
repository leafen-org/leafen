import { serverUrl } from "@/lib/serverOrigin";
import { textLinkHref } from "./richtextUrlPolicy";

/**
 * The whole address a link's copy gives: where it opens — a page here at the
 * address links others open are made at (serverUrl) —, or the address as
 * written where no URL holds that, as a page Markdown write keeps "<a b.com>"
 * (content_graph_text_links.go). A link's pill, the selection toolbars and a
 * phone's link bar copy it.
 */
export function linkCopyAddress(href: string) {
  try {
    const opens = textLinkHref(href);
    return opens.startsWith("/") ? serverUrl(opens) : new URL(opens, window.location.href).toString();
  } catch {
    return href.trim();
  }
}
