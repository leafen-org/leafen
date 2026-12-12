import styles from "./PublicFormPage.module.css";

/**
 * What a form's link opened signed out shows before its screen's code has
 * come: the form page's own bar, its title not yet read, over the column
 * the form will take (PublicFormPage) — not a shared page's "공유 페이지" head
 * and page outline. It stays apart from PublicFormPage so the first download
 * carries none of the form's code.
 */
export function PublicFormLoading() {
  return (
    <div className={styles.shell} data-public-form-page="loading" aria-busy="true">
      <header className={styles.bar} data-public-form-bar><span className={styles.title} /></header>
      <div className={`${styles.scroll} nscroll`} />
    </div>
  );
}
