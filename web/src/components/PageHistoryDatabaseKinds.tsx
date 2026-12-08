import type { CSSProperties, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { PageHistoryRowMark } from "@/lib/pageHistoryChanges";
import type { PageHistoryDatabase, PageHistoryDatabaseProperty, PageHistoryDatabaseView } from "@/pageHistoryWire.generated";
import sheet from "./database/databaseSheet";
import { hasCardPreview } from "./database/cardPreviewModePolicy";
import { PageIconGlyph } from "./page/PageIcon";
import { PageHistoryDatabaseBoard, pageHistoryBoardGroup } from "./PageHistoryDatabaseBoard";
import { PageHistoryDatabaseCalendar } from "./PageHistoryDatabaseCalendar";
import { CardBody, marked, rowPage, rowTitle, shownProperties, Value, type KindProps } from "./PageHistoryDatabaseKindParts";
import { PageHistoryDatabaseTimeline } from "./PageHistoryDatabaseTimeline";
import styles from "./PageHistoryDatabaseKinds.module.css";

/** The layouts a version's preview draws as their own, as Notion's preview does; others show as its table. */
const KINDS = new Set(["list", "board", "gallery", "calendar", "timeline"]);

/**
 * A version's database drawn as the view chosen lays it out, read only, as
 * Notion's preview draws it (seen 2026-11-30 in Chrome at 1440, dpr 1, two
 * tabs at different times): a list as its rows, a board as its groups'
 * columns of cards, a gallery as its cards, a calendar as its month's weeks
 * and a timeline as its dates and bars, each as the view draws them on the
 * page, by its shown properties, without its "+ 새 페이지", heads, handles
 * or hover; a row the version added on its author's tint. The other layouts
 * show as the table (undefined here).
 */
export function PageHistoryDatabaseKind(props: KindProps): ReactNode {
  if (!KINDS.has(props.view.type)) return undefined;
  return (
    <div className={styles.kind} data-history-database-kind={props.view.type} data-page-history-database-view={props.database.blockId}>
      {props.view.type === "list" ? <HistoryList {...props} /> : props.view.type === "board" ? <PageHistoryDatabaseBoard {...props} />
        : props.view.type === "calendar" ? <PageHistoryDatabaseCalendar {...props} /> : props.view.type === "timeline" ? <PageHistoryDatabaseTimeline {...props} />
        : <HistoryGallery {...props} />}
    </div>
  );
}

/** Whether the preview draws this view of the database as its own layout: a board only by a property its live board groups by. */
export function pageHistoryDrawsKind(database: PageHistoryDatabase, view: PageHistoryDatabaseView | undefined) {
  if (!view || !KINDS.has(view.type)) return false;
  return view.type !== "board" || Boolean(pageHistoryBoardGroup(database, view));
}

/** What a list shows before its title and after it, as the list's own (listViewModel listRowSides). */
function listSides(shown: readonly PageHistoryDatabaseProperty[]) {
  const titleAt = shown.findIndex((property) => property.type === "title");
  const beside = (property: PageHistoryDatabaseProperty) => property.type !== "title";
  return { leading: shown.slice(0, Math.max(titleAt, 0)).filter(beside), others: shown.slice(titleAt + 1).filter(beside) };
}

/**
 * A list's rows, as the list draws them (DatabaseSecondaryViews .listRow,
 * Notion's preview, measured 2026-11-30 at 1440: 30px rows 2px apart from
 * 5px under the tab bar, the page's 18px icon 6px in, the name 14px at 500
 * after it; what the view lists before its title before it, the rest at the
 * row's end).
 */
function HistoryList({ database, view, rows, colorOf, workspaceId }: KindProps) {
  const { t } = useTranslation("common");
  const properties = database.properties ?? [];
  const { leading, others } = listSides(shownProperties(properties, view));
  const field = (mark: PageHistoryRowMark) => (property: PageHistoryDatabaseProperty) => (
    <span key={property.id} className={sheet.listField} data-value-type={property.type}
      data-history-cell-changed={mark.changed?.has(property.id) ? "true" : undefined}>
      <span className={styles.listValue}><Value property={property} mark={mark} properties={properties} look="faces" /></span>
    </span>
  );
  // A value's share of the row, past which it ends in "…", those before the title sharing the row less the
  // title's room among them, as the list's own (ListViewRow valueShare).
  const share = { "--list-value-share": `${Math.floor(100 / (leading.length + others.length + 1))}cqi`,
    "--list-lead-count": Math.max(1, leading.length) } as CSSProperties;
  return (
    <div className={sheet.list}>
      {rows.map((mark) => (
        <div key={mark.row.id} className={styles.listLine}>
          <div className={`${sheet.listRow} ${styles.listRow}`} {...marked(mark, colorOf)} style={{ ...share, ...marked(mark, colorOf).style }}>
            {leading.length ? <span className={sheet.listLead}>{leading.map(field(mark))}</span> : null}
            {view.display?.showPageIcons === false ? null : (
              <span className={sheet.listIcon}><PageIconGlyph page={rowPage(mark.row, workspaceId)} size={18} emojiBox={20} fallback="file" /></span>
            )}
            <span className={sheet.listTitle}>{rowTitle(mark.row, properties) || t("labels.untitled")}</span>
            <span className={sheet.listMeta}>{others.map(field(mark))}</span>
          </div>
        </div>
      ))}
    </div>
  );
}

/**
 * A gallery's cards, as the gallery draws them (DatabaseSecondaryViews
 * .gallery, Notion's preview, measured 2026-11-30 at 1440: 284px cards 16px
 * apart in a 884px row, 16px under the tab bar, a card with no preview its
 * 15px title 8px and 10px in). A gallery that previews its pages keeps the
 * preview's place over each card, 16:9 of the card, but empty: Notion's
 * preview draws neither a page's content nor its cover there (seen
 * 2026-11-30 twice, a row with two lines and one with a cover: 159.8 tall
 * in a 284 card, nothing in it).
 */
function HistoryGallery({ database, view, rows, colorOf, workspaceId }: KindProps) {
  const properties = database.properties ?? [];
  const shown = shownProperties(properties, view);
  const size = typeof view.display?.cardSize === "string" ? view.display.cardSize : undefined;
  const preview = hasCardPreview(typeof view.display?.coverProperty === "string" ? view.display.coverProperty : undefined, "gallery");
  return (
    <div className={sheet.gallery} data-size={size}>
      {rows.map((mark) => (
        <div key={mark.row.id} className={styles.cardMark} {...marked(mark, colorOf)}>
          <div className={`${sheet.galleryCard} ${styles.card}`} data-wrap={view.display?.wrap === true ? "true" : undefined}>
            {preview ? <div className={`${sheet.galleryCover} ${styles.cardPreview}`} aria-hidden="true" data-history-card-preview /> : null}
            <div className={sheet.galleryBody}>
              <CardBody mark={mark} shown={shown} properties={properties} workspaceId={workspaceId}
                titleClass={sheet.galleryTitle} metaClass={sheet.galleryMeta} pageIcons={view.display?.showPageIcons !== false} />
            </div>
          </div>
        </div>
      ))}
    </div>
  );
}
