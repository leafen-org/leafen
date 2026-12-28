import { blockItemText } from "./blockItemText";
import { googleMapsFrame, googleMapsShortLink } from "./googleMapsFrame";
import { openStreetMapPageAlone } from "./openStreetMapFrame";
import { safeUrl } from "./richtextUrlPolicy";

/**
 * The services the "/ 메뉴" embed group offers, in order: the ones that draw
 * from a link alone, each with its links' shape and the frame address it
 * draws in. Services that draw only through an account connection are left
 * out. PDF is its own block.
 */
export type EmbedService = {
  id: string;
  /** The service's name, the same in every language. */
  name: string;
  /** Where its empty block names it otherwise ("Google Map 임베드", "Repl 임베드"). */
  rowName?: string;
  /**
   * Its link pasted in a line of text ("붙여넣기 형식"): a service it names has
   * "<name> 임베드" before "북마크" ("miroBoard" is the "Miro 보드" its
   * words name); one it doesn't, the plain "임베드" after it. Figma's and
   * Miro's keep "URL" last, as YouTube's.
   */
  paste?: { name?: string | "miroBoard"; urlLast?: true };
  /**
   * A link preview, an account's (Google Drive, Figma): its "/" search names
   * it "link preview" and finds the service's name as a keyword ("/li" lists
   * the link previews first; "/fi": 파일, 5개의 열, Figma; "/go": Google
   * Maps, then Google Drive).
   */
  linkPreview?: true;
  keywords: string[];
  /**
   * Its empty block's window: the button "링크
   * 임베드", "지도 임베드" or "<name> 임베드" and a line naming the links it
   * takes; without it, the plain "링크" and no line (Google Drive, Figma).
   * Its link field shows the service's link shape where it has one
   * ("https://www.google.com/maps…"), the plain "URL을 붙여넣으세요" otherwise.
   */
  window?: { submit: "embedLink" | "map" | "named"; hint: true; placeholder?: string };
  /**
   * A block of its own once its link is in (Google Maps, Miro and Typeform):
   * its block menu is headed with its name, and
   * "바꾸기" opens its own window. Excalidraw and the rest become a plain embed
   * once filled: "임베드", and the embed window with its upload tab. A test of
   * the link keeps only some of its links so (CodePen's, ownBlockService).
   */
  ownBlock?: true | ((url: URL) => boolean);
  /**
   * Its window takes its own links alone: given another, the block stays the
   * service's row, "알 수 없는 URL" at its end (EmbedUnknownLink) — a link
   * preview's (Google Drive, Figma). Every other window takes any link: one it
   * doesn't draw makes a plain embed of that page, as the embed's own window
   * does (embedServiceTaking).
   */
  ownLinksOnly?: true;
  /** The frame address for one of its links, or null when the link is not its. */
  frame(url: URL): string | null;
};

const host = (url: URL) => url.hostname.replace(/^www\./, "").toLowerCase();
const segments = (url: URL) => url.pathname.split("/").filter(Boolean);

export const EMBED_SERVICES: readonly EmbedService[] = [
  {
    id: "google_drive",
    name: "Google Drive",
    linkPreview: true,
    ownLinksOnly: true,
    keywords: ["google", "drive", "link preview"],
    frame(url) {
      const parts = segments(url);
      if (host(url) === "drive.google.com" && parts[0] === "file" && parts[1] === "d" && parts[2]) {
        return `https://drive.google.com/file/d/${parts[2]}/preview`;
      }
      if (host(url) === "docs.google.com" && ["document", "spreadsheets", "presentation"].includes(parts[0]) && parts[1] === "d" && parts[2]) {
        return `https://docs.google.com/${parts[0]}/d/${parts[2]}/preview`;
      }
      return null;
    },
  },
  {
    id: "google_maps",
    name: "Google Maps",
    rowName: "Google Map",
    paste: { name: "Google Maps" },
    keywords: ["google", "maps", "map"],
    window: { submit: "map", hint: true, placeholder: "https://www.google.com/maps…" },
    ownBlock: true,
    // A short link is its own frame's name until the server has followed it
    // (useGoogleMapsShortLink); the embed draws no frame till then.
    frame: (url) => googleMapsShortLink(url) ? url.toString() : googleMapsFrame(url),
  },
  {
    id: "figma",
    name: "Figma",
    paste: { urlLast: true },
    linkPreview: true,
    ownLinksOnly: true,
    keywords: ["figma", "link preview"],
    frame(url) {
      if (host(url) !== "figma.com") return null;
      if (url.pathname.startsWith("/embed")) return url.toString();
      return ["file", "design", "proto", "board", "slides"].includes(segments(url)[0] ?? "")
        ? `https://www.figma.com/embed?embed_host=leafen&url=${encodeURIComponent(url.toString())}`
        : null;
    },
  },
  {
    id: "miro",
    name: "Miro",
    paste: { name: "miroBoard", urlLast: true },
    keywords: ["miro"],
    window: { submit: "named", hint: true, placeholder: "https://miro.com/app/board/…" },
    ownBlock: true,
    frame(url) {
      const parts = segments(url);
      if (host(url) !== "miro.com" || parts[0] !== "app" || !parts[2]) return null;
      if (parts[1] === "live-embed") return url.toString();
      // The board itself at once, without Miro's tools.
      return parts[1] === "board" ? `https://miro.com/app/live-embed/${parts[2]}/?embedMode=view_only_without_ui&autoplay=true` : null;
    },
  },
  {
    id: "excalidraw",
    name: "Excalidraw",
    paste: { name: "Excalidraw" },
    keywords: ["excalidraw"],
    window: { submit: "named", hint: true, placeholder: "https://excalidraw.com/…" },
    frame(url) {
      return host(url) === "excalidraw.com" ? url.toString() : null;
    },
  },
  {
    id: "loom",
    name: "Loom",
    paste: { name: "Loom" },
    keywords: ["loom"],
    window: { submit: "embedLink", hint: true },
    frame(url) {
      if (host(url) !== "loom.com") return null;
      const id = url.pathname.replace(/^\/(share|embed)\//, "").split("/")[0];
      return id ? `https://www.loom.com/embed/${id}` : null;
    },
  },
  {
    id: "typeform",
    name: "Typeform",
    paste: { name: "Typeform" },
    keywords: ["typeform"],
    window: { submit: "embedLink", hint: true },
    ownBlock: true,
    frame(url) {
      const parts = segments(url);
      // Typeform's oEmbed player: it takes no focus from the page.
      return host(url).endsWith("typeform.com") && parts[0] === "to" && parts[1]
        ? `https://tfcollect.typeform.com/to/${encodeURIComponent(parts[1])}?typeform-embed=oembed&typeform-medium=embed-oembed&format=json&disable-auto-focus=true`
        : null;
    },
  },
  {
    id: "codepen",
    name: "CodePen",
    keywords: ["codepen", "code"],
    window: { submit: "embedLink", hint: true },
    // A person's own pen (codepen.io/<name>/pen/…) stays a CodePen block, made
    // or given in "바꾸기", 300 high, where a team's (/team/…/pen/…) becomes a
    // plain embed (a pen's menu headed "CodePen" and its "바꾸기" window the
    // service's; a team's pen "임베드").
    ownBlock: (url) => {
      const parts = segments(url);
      return parts[0] !== "team" && parts[1] === "pen" && Boolean(parts[2]);
    },
    frame(url) {
      // Its owner's address may be a team's: /team/codepen/pen/…
      const parts = segments(url);
      const kind = parts.findIndex(part => part === "pen" || part === "embed");
      if (host(url) !== "codepen.io" || kind < 1 || !parts[kind + 1]) return null;
      if (parts[kind] === "embed") return url.toString();
      // Its preview, JS and result tabs, 300 high.
      const pen = parts[kind + 1];
      const query = new URLSearchParams({ "default-tabs": "js,result", height: "300", host: "https://codepen.io", "slug-hash": pen });
      return `https://codepen.io/${parts.slice(0, kind).join("/")}/embed/preview/${pen}?${query}`;
    },
  },
  {
    id: "replit",
    name: "Replit",
    rowName: "Repl",
    paste: { name: "Repl" },
    keywords: ["replit", "repl"],
    window: { submit: "named", hint: true, placeholder: "https://replit.com/…" },
    frame(url) {
      const parts = segments(url);
      if (host(url) !== "replit.com" || !parts[0]?.startsWith("@") || !parts[1]) return null;
      return `https://replit.com/${parts[0]}/${parts[1]}?embed=true`;
    },
  },
];

export function embedService(id: unknown): EmbedService | undefined {
  return EMBED_SERVICES.find((service) => service.id === id);
}

/** The service a link is one of, whose frame draws it; none for another link. */
export function embedServiceForLink(raw: unknown): EmbedService | undefined {
  const safe = typeof raw === "string" ? safeUrl(raw.trim()) : null;
  if (!safe || !/^https?:/i.test(safe)) return undefined;
  try {
    const url = new URL(safe);
    return EMBED_SERVICES.find((service) => service.frame(url) !== null);
  } catch {
    return undefined;
  }
}

/**
 * The service an embed is of once a window takes a link, a plain embed's or a
 * service's (`service`) alike: the one the link is, none for another site's
 * page; the window's own where it takes its links alone (ownLinksOnly).
 */
export function embedServiceTaking(service: EmbedService | undefined, link: string): EmbedService | undefined {
  return service?.ownLinksOnly ? service : embedServiceForLink(link);
}

/**
 * An embed's service: the one it was made for ("/ 메뉴"), else the one its
 * link is. A service's link given to a plain embed — typed, pasted, by an
 * agent or through the API — draws as that service's block (a Google Maps
 * link in a plain "/임베드" becomes its 916px map, a Miro board 416).
 */
export function embedServiceOf(block: { content: Record<string, unknown> }): EmbedService | undefined {
  return embedService(block.content.service) ?? embedServiceForLink(block.content.url);
}

/**
 * The service whose own block an embed's link keeps it as (EmbedService.ownBlock):
 * it spans the column at its service's height, and its "바꾸기" is the service's.
 */
export function ownBlockService(block: { content: Record<string, unknown> }): EmbedService | undefined {
  const service = embedServiceOf(block);
  if (typeof service?.ownBlock !== "function") return service?.ownBlock ? service : undefined;
  const safe = typeof block.content.url === "string" ? safeUrl(block.content.url.trim()) : null;
  try {
    return safe && service.ownBlock(new URL(safe)) ? service : undefined;
  } catch {
    return undefined;
  }
}

/**
 * The service whose own block an embed stands as, its block menu and phone
 * sheet headed with the service's name: none for one the block API made
 * (its "blockWidth", notion_block_file_request.go), which stays a plain
 * embed headed "임베드" while its frame is still the service's (a map made
 * through the API, its menu and its phone sheet "임베드", 704×900; the same
 * link given to "/임베드" in the editor becomes its map block).
 */
export function embedOwnService(block: { content: Record<string, unknown> }): EmbedService | undefined {
  return typeof block.content.blockWidth !== "number" ? ownBlockService(block) : undefined;
}

/** A link embed's frame height until it is resized. */
export const EMBED_DEFAULT_HEIGHT = 320;
// Where a service's frame is another height: its map block 900, a pen 300, a board 400,
// a form 600, each the column wide (a form from "/typeform" and from a pasted link, 704×600).
const SERVICE_DEFAULT_HEIGHT: Record<string, number> = { google_maps: 900, codepen: 300, miro: 400, typeform: 600 };

/**
 * The height an embed's frame has until it is resized: its service's where
 * the embed is made or first takes its link, else 320. A link given in its
 * block menu's "바꾸기" makes a plain embed's 320 unless its service keeps a
 * block of its own (MediaReplacementDialog): a pen 704×300 replaced by
 * another pen is 704×320; a map 704×900 stays 900.
 */
export function embedDefaultHeight(service?: EmbedService) {
  return SERVICE_DEFAULT_HEIGHT[service?.id ?? ""] ?? EMBED_DEFAULT_HEIGHT;
}

/** What a service's window says (EmbedService.window): its empty block's, and its own block's "바꾸기". */
export function serviceWindowText(service: EmbedService) {
  const submit = service.window?.submit;
  return {
    placeholder: service.window?.placeholder ?? blockItemText("blockEmpty.bookmark.placeholder"),
    submit: submit === "embedLink" ? blockItemText("blockEmpty.service.embedLink")
      : submit === "map" ? blockItemText("blockEmpty.service.embedMap")
        : submit === "named" ? blockItemText("blockEmpty.service.embedNamed", { service: service.rowName ?? service.name })
          : blockItemText("blockEmpty.service.submit"),
    hint: service.window ? blockItemText(`blockEmpty.serviceHint.${service.id}`) : undefined,
  };
}

/**
 * The frame address for a link: the named service's when it is that
 * service's link, else any service's that knows it; null when none does.
 */
export function embedServiceFrame(raw: string, serviceId?: unknown): string | null {
  const safe = safeUrl(raw.trim());
  if (!safe || !/^https?:/i.test(safe)) return null;
  let url: URL;
  try {
    url = new URL(safe);
  } catch {
    return null;
  }
  const named = embedService(serviceId);
  const first = named ? [named, ...EMBED_SERVICES.filter((service) => service !== named)] : EMBED_SERVICES;
  for (const service of first) {
    const frame = service.frame(url);
    if (frame) return frame;
  }
  return null;
}

/**
 * A link a site refuses to be framed by, made a bookmark however it is given
 * as an embed — Replit's (replit.com/@replit/Python: from the "/replit"
 * block, a plain embed's link field and the paste menu's "Repl 임베드", each
 * a bookmark card), and a map site's page that has no map to frame
 * (openStreetMapPageAlone).
 * Where a link is taken, embedBecomesBookmark asks this and tells the person.
 */
export function embedLinkMakesBookmark(raw: string, serviceId?: unknown) {
  const target = embedService(serviceId) ?? embedServiceForLink(raw);
  if (!target) return openStreetMapPageAlone(raw);
  return target.id === "replit" && Boolean(embedServiceFrame(raw, target.id));
}
