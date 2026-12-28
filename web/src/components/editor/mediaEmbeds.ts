import { isActiveServerOrigin, serverUrl } from "@/lib/serverOrigin";
import { embedServiceFrame } from "./embedServices";
import { googleMapsPageLink } from "./googleMapsFrame";
import { openStreetMapFrame } from "./openStreetMapFrame";
import { safeUrl } from "./richtextUrlPolicy";
import { endsAsVideoFile, endsOnlyAsVideoFile } from "@/lib/videoFiles";
import { focusNotTaken } from "../../../../shared-web/src/typingKept";

export type PastedAssetBlockType = "image" | "video" | "audio" | "pdf";

const AUDIO_FILE_ENDING = /\.(?:aac|flac|m4a|mp3|oga|ogg|opus|wav|weba)$/i;

/** An address's path, lower-cased, or the lower-cased address where it isn't one. */
function linkPath(url: string) {
  try {
    return new URL(url, "https://leafen.local").pathname.toLowerCase();
  } catch {
    return url.trim().toLowerCase();
  }
}

/**
 * Whether a video block plays a link in its player: a streaming site's video,
 * or a video file's address (endsAsVideoFile — the one list of video endings).
 */
export function linkPlaysAsVideo(url: string) {
  return Boolean(streamingVideoEmbed(url)) || endsAsVideoFile(linkPath(url));
}

/** Provider URL normalization and pasted-asset classification for editor media blocks. */
export function blockTypeForPastedAssetUrl(url: string): PastedAssetBlockType | null {
  const pathname = linkPath(url);
  if (/\.(?:apng|avif|gif|jpe?g|png|svg|webp)$/i.test(pathname)) return "image";
  if (streamingVideoEmbed(url) || endsOnlyAsVideoFile(pathname)) return "video";
  if (AUDIO_FILE_ENDING.test(pathname)) return "audio";
  if (/\.pdf$/i.test(pathname)) return "pdf";
  return null;
}

/**
 * The blocks a pasted link's menu offers to make of it: its kind's
 * (blockTypeForPastedAssetUrl), and for an ending a video's and a sound's
 * file share (".ogg", endsAsVideoFile) a video before the sound.
 */
export function pastedLinkBlockTypes(url: string): PastedAssetBlockType[] {
  const kind = blockTypeForPastedAssetUrl(url);
  if (kind === "audio" && endsAsVideoFile(linkPath(url))) return ["video", "audio"];
  return kind ? [kind] : [];
}

/**
 * The block a link given in a plain embed's window makes: a video file's
 * address, ".ogg" too, a video (endsAsVideoFile), and a picture's, a
 * sound's or a PDF's that block (blockTypeForPastedAssetUrl); null for any
 * other, a streaming site's page too, which stays the embed.
 */
export function embedWindowBlockType(url: string): PastedAssetBlockType | null {
  if (endsAsVideoFile(linkPath(url))) return "video";
  const kind = blockTypeForPastedAssetUrl(url);
  return kind === "video" ? null : kind;
}

/**
 * Convert a common provider share/watch URL into its embeddable iframe URL.
 * Returns null when the URL isn't a recognized provider (caller falls back to
 * the raw URL for already-embeddable links). A map is drawn for a frame this
 * high (openStreetMapFrame).
 */
export function providerEmbedUrl(raw: string, height?: number): string | null {
  const safe = safeUrl(raw.trim());
  if (!safe || !/^https?:/i.test(safe)) return null;
  let u: URL;
  try {
    u = new URL(safe);
  } catch {
    return null;
  }
  const host = u.hostname.replace(/^www\./, "").toLowerCase();
  const youTube = youTubeEmbed(u, host, safe);
  // Its player suggests the channel's own videos at the end (rel=0).
  if (youTube) {
    const embed = new URL(youTube);
    embed.searchParams.set("rel", "0");
    return embed.toString();
  }
  return otherProviderEmbedUrl(u, host, safe, height);
}

function youTubeEmbed(u: URL, host: string, safe: string): string | null {
  if (host === "youtu.be") {
    const id = u.pathname.slice(1).split("/")[0];
    if (id) return `https://www.youtube.com/embed/${id}`;
  }
  if (host === "youtube.com" || host === "m.youtube.com" || host === "youtube-nocookie.com") {
    if (u.pathname === "/watch") {
      const id = u.searchParams.get("v");
      if (id) return `https://www.youtube.com/embed/${id}`;
    }
    if (u.pathname.startsWith("/embed/")) return safe;
    if (u.pathname.startsWith("/shorts/")) {
      const id = u.pathname.split("/")[2];
      if (id) return `https://www.youtube.com/embed/${id}`;
    }
  }

  return null;
}

function otherProviderEmbedUrl(u: URL, host: string, safe: string, height?: number): string | null {
  // Vimeo
  if (host === "vimeo.com") {
    const id = u.pathname.split("/").filter(Boolean)[0];
    if (id && /^\d+$/.test(id)) return `https://player.vimeo.com/video/${id}`;
  }
  if (host === "player.vimeo.com") return safe;

  // Loom
  if (host === "loom.com") {
    const id = u.pathname.replace(/^\/(share|embed)\//, "").split("/")[0];
    if (id) return `https://www.loom.com/embed/${id}`;
  }

  // Google Maps, drawn as its service's embed draws it.
  if (googleMapsPageLink(u)) return embedServiceFrame(safe, "google_maps");

  // An OpenStreetMap link, the map it shows.
  const map = openStreetMapFrame(u, height);
  if (map) return map;

  // SoundCloud (audio) — uses its player widget.
  if (host === "soundcloud.com") {
    return `https://w.soundcloud.com/player/?url=${encodeURIComponent(safe)}`;
  }

  // Figma / CodePen / Twitter use embed wrappers; pass through their embed forms.
  if (host === "figma.com" && u.pathname.startsWith("/embed")) return safe;
  if (host === "codepen.io" && u.pathname.includes("/embed/")) return safe;

  return null;
}

/** Streaming providers whose video can't play in a native <video> element. */
export function streamingVideoEmbed(raw: string): string | null {
  const embed = providerEmbedUrl(raw);
  if (!embed) return null;
  return /youtube\.com\/embed|player\.vimeo\.com|loom\.com\/embed/.test(embed)
    ? embed
    : null;
}

/** What a streaming provider's player may do in its frame. */
export const PROVIDER_FRAME_ALLOW = `accelerometer; autoplay; clipboard-write; encrypted-media; fullscreen; gyroscope; picture-in-picture; ${focusNotTaken}`;
/** A web page framed in a page: it takes the whole screen where it is asked to, and never the focus from what is written beside it. */
export const WEB_FRAME_ALLOW = `fullscreen; ${focusNotTaken}`;

/**
 * Where a frame opens a streaming provider's player. A page whose address isn't http(s),
 * the Mac and iPhone apps' wails://, sends no Referer, and YouTube answers
 * one without it with "error 153"; the server's own small page
 * frames the player for it. A server on this computer by its number (127.0.0.1,
 * [::1]) is named localhost there: YouTube refuses some videos to a page named by
 * a number ("이 동영상은 볼 수 없습니다": a music video
 * played framed from localhost and not from 127.0.0.1).
 */
export function providerFrameSrc(player: string) {
  if (/^https?:$/u.test(window.location.protocol)) return player;
  const frame = new URL(serverUrl(`/api/leafen/v1/provider-frame?src=${encodeURIComponent(player)}`), window.location.href);
  if (frame.hostname === "127.0.0.1" || frame.hostname === "[::1]") frame.hostname = "localhost";
  return frame.toString();
}

/** A web page's frame sends the page's origin: many a site draws nothing without it (CodePen). */
export const WEB_FRAME_REFERRER = "strict-origin-when-cross-origin";

/**
 * What a web page may do in its frame: another
 * site keeps its own storage, without which many a site fails. A page of this
 * very server never does: with its scripts it could reach out of the frame.
 */
export function webFrameSandbox(url: string) {
  const base = "allow-forms allow-popups allow-popups-to-escape-sandbox allow-scripts allow-top-navigation-by-user-activation";
  try {
    const { origin } = new URL(url);
    if (origin === window.location.origin || isActiveServerOrigin(origin)) return base;
  } catch {
    return base;
  }
  return `${base} allow-same-origin allow-storage-access-by-user-activation`;
}
