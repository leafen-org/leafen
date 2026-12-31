import { createElement, type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { useTranslation } from "react-i18next";
import { ArchivedMarkIcon } from "@/icons/leafen";
import { LINE_MARK_VIEW, markedMentionRule, verifiedNameStyles } from "./PageNameVerifiedMark";
import styles from "./PageNameArchivedMark.module.css";

/**
 * An archived page's name in a line of another page — a sub-page's block, a
 * link to a page, a mention — while the page is archived itself or with a
 * page above it: its title in the tertiary text colour over the same light
 * underline, its icon as it is, and the filled archive box 0.8 of the
 * letters' size, 4px after the title, in the disabled grey. It takes the
 * place of a verified page's blue mark there; one in the trash says that
 * instead. Lists of pages draw it by their own rows (ArchivedRowMark,
 * PickerArchivedPage).
 */
export function ArchivedPageName({ children }: { children: ReactNode }) {
  const { t } = useTranslation("pageArchive");
  return (
    <span className={`${verifiedNameStyles.line} ${styles.name}`}>
      {children}
      <span className={styles.mark} role="img" aria-label={t("archivedPage")} data-page-name-archived="">
        <ArchivedMarkIcon size="small" viewBox={LINE_MARK_VIEW} aria-hidden="true" />
      </span>
    </span>
  );
}

let boxMask = "";

/** The same of the mentions `mention` names, drawn by the mentions' rules (pageMentionIconCss.ts). */
export function archivedMentionRule(mention: string) {
  if (!boxMask) {
    const svg = renderToStaticMarkup(createElement(ArchivedMarkIcon, { size: "small", viewBox: LINE_MARK_VIEW }));
    boxMask = `url("data:image/svg+xml,${encodeURIComponent(svg)}")`;
  }
  return `${mention}{color:var(--text-tertiary)}${markedMentionRule(mention, boxMask, "var(--text-disabled)")}`;
}
