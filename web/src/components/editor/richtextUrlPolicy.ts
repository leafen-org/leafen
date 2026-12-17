import { ownPageLinkPath } from "@/lib/pageLinks";
import { pagesAddress } from "@/lib/pagesAddressSpace.mjs";
import { serverUrl } from "@/lib/serverOrigin";

/** Only allow safe link schemes (blocks javascript:/data:/vbscript: XSS). */
export function safeUrl(url: string | undefined): string {
  if (!url) return "";
  return /^(https?:|mailto:|tel:|\/|#)/i.test(url.trim()) ? url.trim() : "";
}

/**
 * Where a span's link opens: a page's whole address at one of this server's
 * addresses, at the address links are made with now (ownPageLinkPath,
 * serverUrl) — whole, as a copy taken to another app needs it; a page's path
 * as the app makes it, whichever form the text keeps (pagesAddress); any
 * other as a web address opens (webLinkHref).
 */
export function textLinkHref(url: string | undefined): string {
  const own = url ? ownPageLinkPath(url) : null;
  return own ? serverUrl(own) : pagesAddress(webLinkHref(url));
}

/**
 * Where a web address opens. One written without its scheme (example.com,
 * //a.com/x), which the block API keeps as written and the server takes so
 * (content_graph_text_links.go), opens over https, as a URL property's bare
 * address does; any other as safeUrl takes it, a path in the app ("/…") and
 * an anchor ("#…") staying in the app.
 */
export function webLinkHref(url: string | undefined): string {
  const trimmed = url?.trim() ?? "";
  if (/^(?:[/\\]{2}|\\)/u.test(trimmed)) return `https://${trimmed.replace(/^[/\\]+/u, "")}`;
  return safeUrl(trimmed) || (trimmed && `https://${trimmed}`);
}
