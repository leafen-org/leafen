import documentStyles from "./LibraryDocuments.module.css";
import loadingStyles from "./LibraryDocumentsLoading.module.css";
import styles from "./LibraryView.module.css";

// Each gray row's bars, as parts of their cell's width: the name, the start
// of its words, the page, who put it there and when it last changed.
const NAME_WIDTHS = [62, 48, 70, 40, 56, 66, 44, 58];
const PREVIEW_WIDTHS = [84, 70, 90, 62, 78, 88, 66, 74];
const PAGE_WIDTHS = [60, 45, 70, 50, 55, 65, 40, 58];
const CREATOR_WIDTHS = [55, 45, 60, 50, 40, 55, 48, 52];
const EDITED_WIDTHS = [40, 35, 45, 30, 42, 38, 34, 44];

/**
 * The documents' rows while the list reads and none have come yet, or while
 * "더 보기" reads the next ones: gray rows in the table's own rows and
 * columns — a kind's square over the name and the start of its words, a
 * page's square and name, who put it there by their round picture, and when
 * — so the list says it is on its way, not that there is nothing.
 */
export function LibraryDocumentsLoading({ rows, label }: { rows: number; label: string }) {
  return (
    <div className={loadingStyles.rows} role="status" aria-label={label} data-library-documents-loading>
      {NAME_WIDTHS.slice(0, rows).map((name, index) => (
        <div key={index} className={`${styles.row} ${documentStyles.row}`} aria-hidden="true">
          <span className={`${styles.nameColumn} ${loadingStyles.name}`}>
            <span className={loadingStyles.kind} />
            <span className={loadingStyles.names}>
              <span className={loadingStyles.title} style={{ inlineSize: `${name}%` }} />
              <span className={loadingStyles.preview} style={{ inlineSize: `${PREVIEW_WIDTHS[index]}%` }} />
            </span>
          </span>
          <span className={styles.column}>
            <span className={loadingStyles.icon} />
            <span className={loadingStyles.bar} style={{ inlineSize: `${PAGE_WIDTHS[index]}%` }} />
          </span>
          <span className={styles.column}>
            <span className={loadingStyles.avatar} />
            <span className={loadingStyles.bar} style={{ inlineSize: `${CREATOR_WIDTHS[index]}%` }} />
          </span>
          <span className={styles.column}>
            <span className={loadingStyles.bar} style={{ inlineSize: `${EDITED_WIDTHS[index]}%` }} />
          </span>
        </div>
      ))}
    </div>
  );
}
