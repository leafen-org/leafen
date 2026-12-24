import type { ComponentProps } from "react";
import { FileBlank } from "@/icons/leafen";
import { hasExplicitPageIcon, PageIconGlyph } from "../page/PageIcon";
import { UnseenPageIcon } from "../page/PageNamed";

/** A related page's group: the icon that page shows, true for a page's glyph, or "unseen" for one out of the reader's sight. */
export type GroupPage = true | "unseen" | ComponentProps<typeof PageIconGlyph>["page"];

/**
 * What titles a related page's group, wherever the group is named — a table's
 * or list's head, a board's column or lane, the group menus: the page's own
 * icon, as sprint planning heads its current sprint, or else a page's
 * glyph; an emoji a record icon's share of the box 2px over the glyph's size,
 * as a row's (PageIconGlyph emojiBox).
 */
export function GroupPageGlyph({ page, pixels, ...marks }: {
  page: GroupPage | boolean | undefined; pixels: number;
} & { [mark: `data-${string}`]: true | undefined }) {
  if (!page) return null;
  if (page === "unseen") return <UnseenPageIcon box={pixels} {...marks} />;
  if (page === true || !hasExplicitPageIcon(page)) return <FileBlank pixels={pixels} aria-hidden="true" {...marks} />;
  return <span aria-hidden="true" style={{ display: "inline-flex", fontSize: pixels }} {...marks}><PageIconGlyph page={page} size={pixels} emojiBox={pixels + 2} /></span>;
}
