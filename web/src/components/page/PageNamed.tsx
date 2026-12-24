import { EyeSlashIcon } from "@/icons/leafen";
import { i18next } from "@/i18n";
import { pageIconSource, type PageNameReader } from "@/lib/pageNames";
import type { Page } from "@/lib/types";
import { PageIconGlyph, type PageIconSource } from "./PageIcon";
import styles from "./PageNamed.module.css";

/**
 * A page a value names by its ID, as the reader has it: the page; "unseen"
 * where it is there and out of their sight; "gone" where it is there no
 * more; undefined until that is read.
 *
 * Whatever shows such a value — a relation's cell or card, a button's or an
 * automation's step and condition, a filter — names it here, so a page out of
 * sight says the same everywhere, a crossed-out eye and "사용 권한 없음" in the
 * page's place, and neither its name nor its ID.
 */
export type PageNamed = Page | "unseen" | "gone" | undefined;

const isPage = (page: PageNamed): page is Page => typeof page === "object";

/** The page itself where the reader sees it. */
export const pageSeen = (page: PageNamed): Page | undefined => isPage(page) ? page : undefined;

/** What stands for a page out of the reader's sight. */
export const unseenPageWords = () => i18next.t("propertyCell:noAccess");

/** What a value's page is called, by the reader's names (usePageNames, pageNamesNow): nothing until it is read. */
export function pageNamedTitle(page: PageNamed, names: PageNameReader): string {
  if (page === "unseen") return unseenPageWords();
  return isPage(page) ? names.title(page) : page === "gone" ? i18next.t("databaseView:untitled") : "";
}

/**
 * The mark of a page out of the reader's sight, a crossed-out eye `box`
 * across in the second grey, taking `room` in its line: where a page's icon is
 * drawn smaller than its box, that icon's size, so the words start where a
 * page's name does.
 */
export function UnseenPageIcon({ box, room = box, ...marks }: { box: number; room?: number } & { [mark: `data-${string}`]: true | undefined }) {
  return <EyeSlashIcon pixels={box} className={styles.unseen} style={room === box ? undefined : { marginInlineEnd: room - box }} aria-hidden="true" {...marks} />;
}

const NO_PAGE: PageIconSource = { icon: "", iconType: "none", hasContent: false };

/** A value's page's icon at `size` in a `box`, an empty page's until it is read and where it is gone; `room` as UnseenPageIcon's. */
export function PageNamedIcon({ page, size, box, room = size }: { page: PageNamed; size: number; box: number; room?: number }) {
  if (page === "unseen") return <UnseenPageIcon box={box} room={room} />;
  return <PageIconGlyph size={size} emojiBox={box} page={isPage(page) ? pageIconSource(page) : NO_PAGE} />;
}
