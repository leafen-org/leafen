import { useEffect, useState, type ComponentProps } from "react";
import { useTranslation } from "react-i18next";
import { PublicFormView } from "@/components/PublicFormView";
import { PublicSiteActions } from "@/components/PublicSiteActions";
import { setDocumentChrome } from "@/lib/documentChrome";
import styles from "./PublicFormPage.module.css";

/**
 * A form's link opened signed out: a bar with the form's title over it, the
 * form in a page's own colour in the column a member's page has (its title
 * 84 under the bar, 600 wide, 40 in at the least), and, at the page's foot,
 * a line against sending secrets through it, all scrolling under the bar,
 * which keeps the window's whole width. The bar holds the title and, at its
 * end, a published page's own buttons (PublicSiteActions): sharing the form's
 * address and "⋯" with signing in, the form then opened as a member's.
 * Opened as an embed in another site's frame (its embed address, "embed=1"),
 * the form has no bar: the site around it is its page.
 */
export function PublicFormPage({ onDefinition, ...props }: ComponentProps<typeof PublicFormView>) {
  const { t } = useTranslation(["formView", "common"]);
  const [title, setTitle] = useState<string | null>(null);
  const [embedded] = useState(() => new URLSearchParams(window.location.search).get("embed") === "1");
  // Read, the form names the window and its tab alone, as a page shown to the public does: its title, "제목 없음" for one without.
  const untitled = t("common:labels.untitled");
  useEffect(() => { if (title !== null) setDocumentChrome({ title: title || untitled, plain: true }); }, [title, untitled]);
  return (
    <div className={styles.shell} data-public-form-page data-public-form-embed={embedded || undefined}>
      {embedded ? null : (
        <header className={styles.bar} data-public-form-bar>
          <span className={styles.title}>{title}</span>
          <PublicSiteActions title={title || untitled} shareLabel={t("formView:shareForm")} onSignIn={props.onSignIn} />
        </header>
      )}
      <div className={`${styles.scroll} nscroll`} data-public-form-scroll>
        <PublicFormView {...props} onDefinition={(definition) => {
          setTitle(definition.form.title?.trim() ?? "");
          onDefinition?.(definition);
        }} />
        <p className={styles.caution} data-public-form-caution>{t("publicFormCaution")}</p>
      </div>
    </div>
  );
}
