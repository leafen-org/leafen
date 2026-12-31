import { i18next } from "@/i18n";
import type { GraphDataSource } from "@/contentGraph";
import { hasExplicitPageIcon } from "@/components/page/PageIcon";
import type { DataSourceIcon } from "@/lib/nativeDatabaseViewProductAdapter";
import { inlineDatabasePlaceholderTitle } from "@/components/editor/databaseTitles";
import type { TitleValue } from "@/lib/titleMerge";
import type { TextSpan } from "@/lib/types";
import { DatabaseTitleField, DatabaseTitleText, databaseNameReading } from "./DatabaseTitleField";
import { DatabaseTitleIcon } from "./DatabaseTitleIcon";
import styles from "./InlineDatabasePeekTitle.module.css";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { blockNameTarget, sourceNameTarget } from "@/lib/databaseNameTarget";
import { useNamedSource } from "@/lib/pageNames";

/**
 * An inline database opened alone in a peek is titled by its name, as
 * a side peek shows a page: its icon, then its name on the
 * same line, as on its own page (InlineDatabasePageTitle), changed in place
 * as its own title is, rich text as it is (DatabaseTitleField). Enter and
 * Escape leave it. A view block — a dashboard, a link still waiting for its
 * source — shows its icon alone, as on its own page. Its icon opens its
 * picker as a page's (DatabaseTitleIcon).
 */
export function InlineDatabasePeekTitle({ source: held, namedBy, workspaceId, pageId, readOnly, nameless = false, placeholder = inlineDatabasePlaceholderTitle(), onChange, onIconChange }: {
  source: GraphDataSource;
  /** Its block, where that names it and not its source. */
  namedBy?: string;
  workspaceId: string;
  /** The page a picture picked for its icon is kept with. */
  pageId: string;
  readOnly: boolean;
  nameless?: boolean;
  /** What it shows while untitled: "새 데이터베이스", or its sources' names (inlineDatabaseName). */
  placeholder?: string;
  onChange: (title: string, spans: TextSpan[], typedOn?: TitleValue) => void;
  onIconChange: (icon: DataSourceIcon) => void;
}) {
  // Named as typed in its other copies in the tab (the page's inline database name) at each key.
  const source = useNamedSource(held);
  const icon = { icon: source.icon ?? "", iconType: source.iconType ?? "none", workspaceId };
  const spans = source.titleSpans as TextSpan[] | undefined;
  return (
    <div className={styles.header} data-inline-database-peek-title data-nameless={nameless ? "true" : undefined}>
      {hasExplicitPageIcon(icon) ? <DatabaseTitleIcon className={styles.icon} icon={icon} size={36} box={36}
        onIconChange={readOnly ? undefined : onIconChange} uploadTarget={{ workspaceId, pageId }}
        dataAttributes={{ "data-inline-database-peek-icon": "" }} /> : null}
      {nameless ? null : <h1 className={styles.heading}>
        {readOnly ? (
          // Locked or read only, an unnamed one keeps its faint "새 데이터베이스", as on its own page
          // (InlineDatabasePageTitle).
          source.title ? <span className={`${styles.title} ${databaseNameReading.className}`} dir={databaseNameReading.dir}><DatabaseTitleText title={source.title} spans={spans} /></span>
            : <span className={styles.title} data-empty="true" data-placeholder={placeholder} />
        ) : (
          <DatabaseTitleField className={styles.title} value={source.title} spans={spans} placeholder={placeholder}
            ariaLabel={i18next.t("databaseView:databaseTitle")} onTitleChange={onChange} onTitleMade={onChange}
            steps={{ pageId, target: namedBy ? blockNameTarget(namedBy) : sourceNameTarget(held.id) }}
            onKeyDown={(event) => {
              if (!fieldEnter(event)) return undefined;
              (event.target as HTMLElement).blur();
              return true;
            }} />
        )}
      </h1>}
    </div>
  );
}
