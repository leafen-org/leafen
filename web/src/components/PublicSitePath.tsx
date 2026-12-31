import type { ReactNode } from "react";
import type { Page } from "@/types";
import { isPageVerified } from "@/lib/pageVerification";
import { hasExplicitPageIcon, PageIconGlyph } from "./page/PageIcon";
import { PageNameVerifiedMark, verifiedNameStyles } from "./page/PageNameVerifiedMark";
import { PageVerifiedLabel } from "./page/PageVerifiedLabel";
import { styles as topBar } from "./page/topBarStyles";
import styles from "./PublicSiteView.module.css";

/** A page in a published site's path: what draws its icon and says how it is verified, and its name as the site says it. */
export type PublicSitePathPiece = {
  page?: Parameters<typeof hasExplicitPageIcon>[0] & Partial<Pick<Page, "verifiedAt" | "verificationExpiresAt">>; name: ReactNode;
};

/**
 * A published site's path at the start of its bar, in the pieces the app's own bar draws its path in (TopBarBreadcrumbs):
 * each page's icon and its name, a faint "/" between them. The site's first page opens as it is pressed; the page shown
 * under it is only named. Verified, a page above the one shown has its blue
 * mark after its name and the one shown its "인증됨" after the path, as in the
 * app's bar.
 */
export function PublicSitePath({ first, shown, label, language, onOpenFirst }: {
  first: PublicSitePathPiece;
  /** The page shown under the first; none on the first itself, or where the site shows no path. */
  shown?: PublicSitePathPiece;
  label?: string;
  /** The titles' language, which the bar's own words needn't be in. */
  language?: string;
  onOpenFirst: () => void;
}) {
  const named = ({ page, name }: PublicSitePathPiece, above: boolean) => {
    const label = <span className={topBar.crumbLabel} data-topbar-crumb-label lang={language}>{name}</span>;
    return above && isPageVerified(page) ? (
      <span className={verifiedNameStyles.path}>{label}<PageNameVerifiedMark page={page} place="path" /></span>
    ) : label;
  };
  const piece = (at: PublicSitePathPiece, above = false, { page } = at) => (
    <>
      {page && hasExplicitPageIcon(page) ? (
        <span className={topBar.crumbIcon} data-topbar-crumb-icon aria-hidden="true">
          <PageIconGlyph page={page} size={18} fallback="none" />
        </span>
      ) : null}
      {named(at, above)}
    </>
  );
  return (
    <div className={styles.path} aria-label={shown ? label : undefined} data-site-path>
      <span className={topBar.crumbWrap}>
        <button type="button" className={topBar.crumb} onClick={onOpenFirst}>{piece(first, Boolean(shown))}</button>
      </span>
      {shown ? (
        <span className={topBar.crumbWrap}>
          <span className={topBar.sep} aria-hidden="true">/</span>
          <span className={`${topBar.crumb} ${styles.shownPage}`} aria-current="page">{piece(shown)}</span>
        </span>
      ) : null}
      <PageVerifiedLabel page={(shown ?? first).page} />
    </div>
  );
}
