import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { useTranslation } from "react-i18next";
import { VerifiedIcon } from "@/icons/leafen";
import { isPageVerified } from "@/lib/pageVerification";
import type { Page } from "@/lib/types";
import styles from "./PageNameVerifiedMark.module.css";

/** What the mark reads of a page: when it was verified, and until when. */
type Verification = Pick<Page, "verifiedAt" | "verificationExpiresAt">;

/**
 * Where a verified page's name is drawn with its blue mark:
 * - "path": a piece of the top bar's path above the page, the mark 16px
 *   6px after its name, on the piece's middle (the page's own piece has
 *   its "인증됨" instead, PageVerifiedBadge);
 * - "line": a name in a line of text — a mention, a sub-page's block, a
 *   link to a page — the seal filling a box 0.8 of the letters' size, 4px
 *   after the name, standing on the line's baseline;
 * - "end": a row of the "@", "[[" and "+" menus, 16px at the row's end, on
 *   the name's line, as an archived page's box is;
 * - "after": a row of the "/페이지 링크" picker, 16px, 4px after the name.
 * With no place it is 16px where its row spaces it: a search result's title
 * line, 4px after the name on the line's middle.
 * The sidebar, a page's card and a database's title cells (a wiki's
 * Verification cell says it there) draw none. A
 * verification that has ended draws none (isPageVerified).
 */
export type VerifiedMarkPlace = "path" | "line" | "end" | "after";

const PLACE_CLASS: Record<VerifiedMarkPlace, string> = { path: styles.path, line: styles.line, end: styles.end, after: styles.after };

// The seal fills 224 of its 256 units: in a line it is cropped to them, so it
// fills its box; an archived page's box is drawn to the same (PageNameArchivedMark).
export const LINE_MARK_VIEW = "16 16 224 224";

/** The blue mark after a verified page's name in a place (VerifiedMarkPlace) or a row spacing it; none while it isn't verified. */
export function PageNameVerifiedMark({ page, place }: { page?: Verification | null; place?: VerifiedMarkPlace }) {
  const { t } = useTranslation("topBar");
  if (!isPageVerified(page)) return null;
  return (
    <span className={place ? `${styles.mark} ${PLACE_CLASS[place]}` : styles.mark} role="img" aria-label={t("verified")}
      data-page-name-verified={place ?? "row"}>
      <VerifiedIcon size="small" weight="fill" {...(place === "line" ? { viewBox: LINE_MARK_VIEW } : {})} aria-hidden="true" />
    </span>
  );
}

/**
 * The wrapper keeping a name and its mark together where a row lays out its
 * parts with a gap of its own: a path piece's name and mark on their middle,
 * a block's name and mark on the name's baseline.
 */
export const verifiedNameStyles = { path: styles.pathName, line: styles.lineName };

let lineMask = "";

/**
 * The mark after a mention of a verified page, drawn by the mention's rules
 * (pageMentionIconCss.ts) after its name, the line's mark of this place:
 * the seal as a mask in the mark's blue, 0.8em, 4px after the name, its foot
 * on the line's baseline. `mention` names the mentions it follows.
 */
export function verifiedMentionRule(mention: string) {
  if (!lineMask) {
    const svg = renderToStaticMarkup(createElement(VerifiedIcon, { size: "small", weight: "fill", viewBox: LINE_MARK_VIEW }));
    lineMask = `url("data:image/svg+xml,${encodeURIComponent(svg)}")`;
  }
  return markedMentionRule(mention, lineMask, "var(--accent-blue)");
}

/** A mark after the mentions `mention` names, its picture a mask in `color`, in a line's place for one. */
export function markedMentionRule(mention: string, mask: string, color: string) {
  // The mention's arrow leaves the slot after the name for the mention's own
  // background, as a mention of a page in the trash moves it (pageMentionIconCss.ts).
  const arrow = "var(--mention-arrow) .5em .45em/1em 1em no-repeat";
  return `${mention}{background:${arrow}}${mention}:hover{background:${arrow},var(--mention-hover)}`
    + `${mention}::after{content:"";position:static;display:inline-block;width:.8em;height:.8em;margin-inline-start:4px;`
    + `vertical-align:baseline;background:${color};-webkit-mask:${mask} center/contain no-repeat;`
    + `mask:${mask} center/contain no-repeat}`;
}
