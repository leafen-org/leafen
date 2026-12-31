import { openStreetMapPageAlone } from "./openStreetMapFrame";
import { safeUrl } from "./richtextUrlPolicy";

/**
 * Map sites that refuse their pages a frame, whatever the page shows, and give
 * none to draw instead without a key: Naver Map, Apple Maps and Bing Maps (its
 * page made for a frame, /maps/embed, draws). KakaoMap's pages draw in a frame
 * as they are.
 */
function refusesFrames(url: URL) {
  const host = url.hostname.replace(/^www\./u, "").toLowerCase();
  return host === "map.naver.com" || host === "m.map.naver.com" || host === "maps.apple.com" || host === "maps.apple"
    || (host === "bing.com" && /^\/maps(?:\/(?!embed\b)|$)/u.test(url.pathname));
}

/** Whether an address is a map site's page no frame draws, which an embed shows as its card. */
export function mapPageAlone(raw: unknown) {
  if (openStreetMapPageAlone(raw)) return true;
  const safe = typeof raw === "string" ? safeUrl(raw.trim()) : null;
  if (!safe || !/^https?:/iu.test(safe)) return false;
  try {
    return refusesFrames(new URL(safe));
  } catch {
    return false;
  }
}

/** Naver's short link (naver.me/…), what its map's share button gives, and its other services' too. */
export function naverShortLink(url: URL) {
  return url.hostname.toLowerCase() === "naver.me" && url.pathname.length > 1;
}
