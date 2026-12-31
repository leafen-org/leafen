import type { ReactNode } from "react";
import { DotsHorizontal, Search } from "@/icons/leafen";
import type { TextSpan } from "@/lib/types";
import type { Page } from "@/types";
import { ownWords, pageLineWords } from "@/lib/textDirection";
import { RichTextLine } from "../database/RichTextCellText";
import { PageIconGlyph, hasExplicitPageIcon, type PageIconSource } from "./PageIcon";
import type { PageBodyLeadLine } from "./pageBodyLead";
import styles from "./SitePagePicture.module.css";
import { PageTitleText } from "./TitleWithCustomEmoji";

/** A page as the picture names and marks it. */
export type PicturedPage = Pick<Page, "id" | "title"> & { titleSpans?: readonly TextSpan[]; kind?: Page["kind"] }
  & Partial<Omit<PageIconSource, "id" | "kind">>;

const iconOf = (page: PicturedPage | undefined): PageIconSource => ({ ...page, icon: page?.icon ?? "", iconType: page?.iconType ?? "none" });

/**
 * A page drawn small as its site shows it, the one the share window draws
 * before it is published and the site's own share panel draws for a visitor:
 * its site's bar with the page's icon and name, then its icon, its title and
 * the start of its body, each line and page under it where the body has it,
 * cut at the picture's foot. `top` stands over the bar: a browser's dots, or a
 * phone's status bar.
 */
export function SitePagePicture({ page, title, lead, pages, phone = false, top }: {
  page?: PicturedPage;
  /** The page's name as the place shows it. */
  title: ReactNode;
  lead: readonly PageBodyLeadLine[];
  /** The pages the lines that are pages are named by. */
  pages: readonly PicturedPage[];
  phone?: boolean;
  top?: ReactNode;
}) {
  const icon = hasExplicitPageIcon(iconOf(page)) ? iconOf(page) : undefined;
  return (
    <div className={styles.picture} data-phone={phone ? "true" : undefined} data-site-page-picture>
      {top ?? <div className={styles.frameBar}><span /><span /><span /></div>}
      <div className={styles.siteBar}>
        {icon ? <span className={styles.siteBarIcon} data-picture-bar-icon><PageIconGlyph page={icon} size={11} box={11} fallback="none" /></span> : null}
        <span className={styles.siteBarTitle} {...ownWords()}>{title}</span>
        <Search size={phone ? "tiny" : "micro"} />
        <DotsHorizontal size={phone ? "tiny" : "micro"} />
      </div>
      <div className={styles.page} data-has-icon={icon ? "true" : undefined}>
        {icon ? <span className={styles.pageIcon} data-picture-icon><PageIconGlyph page={icon} size={47} box={47} emojiBox={47} fallback="none" /></span> : null}
        <div className={styles.pageTitle} {...pageLineWords()}>{title}</div>
        <div className={phone ? undefined : styles.blocks} data-picture-body>
          {lead.map((line, index) => line.pageId ? <PageLine key={index} line={line} page={pages.find(({ id }) => id === line.pageId)} />
            : <div key={index} className={styles.pageText} data-heading={line.type.includes("heading") ? "true" : undefined} {...pageLineWords()}><RichTextLine text={line.text} spans={line.spans} /></div>)}
        </div>
      </div>
    </div>
  );
}

function PageLine({ line, page }: { line: PageBodyLeadLine; page?: PicturedPage }) {
  return (
    <div className={styles.pageRow}>
      <PageIconGlyph page={iconOf(page)} size={14} fallback={page?.kind === "database" ? "database" : "file"} />
      <span {...ownWords()}>{page ? <PageTitleText page={page} /> : line.text}</span>
    </div>
  );
}
