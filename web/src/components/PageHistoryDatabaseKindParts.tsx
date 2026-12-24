import { titleWithClosedMentions } from "@/lib/closedMentions";
import type { CSSProperties } from "react";
import { useTranslation } from "react-i18next";
import type { PageHistoryRowMark } from "@/lib/pageHistoryChanges";
import type { Page } from "@/lib/types";
import type { PageHistoryDatabase, PageHistoryDatabaseProperty, PageHistoryDatabaseView } from "@/pageHistoryWire.generated";
import sheet from "./database/databaseSheet";
import titleStyles from "./database/CardRowTitle.module.css";
import { CardTitleIcon } from "./database/CardTitleIcon";
import { PersonValueLookArea, type PersonValueLook } from "./database/PersonBadge";
import { orderViewProperties } from "./database/viewPropertyOrder";
import { PageHistoryCellValue } from "./PageHistoryCellValue";
import type { PageHistoryMarks } from "./usePageHistoryMarks";

/** What a version's database drawn as one of its views is given (PageHistoryDatabaseKinds). */
export type KindProps = {
  database: PageHistoryDatabase;
  view: PageHistoryDatabaseView;
  /** Its rows with what the version changed in each. */
  rows: readonly PageHistoryRowMark[];
  colorOf?: PageHistoryMarks["color"];
  workspaceId?: string;
};

/** How a phone's history shows a view: a full-page database's ("page") or one in a page; elsewhere none. */
export type PageHistoryPhoneLook = "page" | "inline" | false;

/**
 * The properties a view shows, in its order, its title among them, as the
 * view lists them on the page (queryProjection visibleViewProperties): those
 * it lists, else all it doesn't hide; a view brought from Notion its listed
 * ones in their order, the title in its place among them — where it is
 * listed, else where the view's order of its properties puts it — not first
 * whatever that order says.
 */
export function shownProperties(properties: readonly PageHistoryDatabaseProperty[], view: PageHistoryDatabaseView) {
  const display = view.display ?? {};
  const ids = (key: string) => Array.isArray(display[key]) ? (display[key] as unknown[]).map(String) : undefined;
  const imported = typeof display.notionViewId === "string" || Array.isArray(display.notionPropertySettings);
  const visible = ids("visibleProperties") ?? (view.type === "gallery" && Array.isArray(display.notionPropertySettings) ? [] : undefined);
  const hidden = new Set(ids("hiddenProperties") ?? []);
  const ordered = orderViewProperties(properties, ids("propertyOrder"));
  if (visible && imported) {
    const byId = new Map(properties.map((property) => [property.id, property]));
    const listed = visible.flatMap((id) => byId.get(id) ? [byId.get(id)!] : []);
    const title = ordered.find((property) => property.type === "title");
    if (!title || listed.includes(title)) return listed;
    // Before the first listed one the view's order puts after it.
    const after = new Set(ordered.slice(ordered.indexOf(title) + 1));
    const at = listed.findIndex((property) => after.has(property));
    return at < 0 ? [...listed, title] : [...listed.slice(0, at), title, ...listed.slice(at)];
  }
  return ordered.filter((property) => property.type === "title" || (visible ? visible.includes(property.id) : !hidden.has(property.id)));
}

export function rowTitle(row: PageHistoryRowMark["row"], properties: readonly PageHistoryDatabaseProperty[]) {
  const title = properties.find((property) => property.type === "title");
  return titleWithClosedMentions(String(row.values[title?.id ?? ""]?.value ?? "")).trim();
}

export function rowPage(row: PageHistoryRowMark["row"], workspaceId?: string) {
  return { icon: row.icon ?? "", iconType: (row.iconType || "none") as Page["iconType"], workspaceId: workspaceId ?? "", hasContent: row.hasContent === true, kind: "page" as const };
}

/** A row's change on its author's tint, as the table marks it (PageHistoryDatabaseTable). */
export function marked({ row, change }: PageHistoryRowMark, colorOf?: PageHistoryMarks["color"]) {
  return {
    "data-history-row": row.id,
    "data-history-row-change": change,
    style: change ? { "--history-change-color": colorOf?.({ row: row.id }) } as CSSProperties : undefined,
  };
}

/**
 * A row's value as the view's own card or row draws it, read only, its
 * people in the place's look as the live view's (`look`: a board's or
 * gallery's card, a calendar's, a list's row its faces alone).
 */
export function Value({ property, mark, properties, look = "card" }: {
  property: PageHistoryDatabaseProperty; mark: PageHistoryRowMark; properties: readonly PageHistoryDatabaseProperty[]; look?: PersonValueLook;
}) {
  const { row } = mark;
  return (
    <PersonValueLookArea look={look}>
      <PageHistoryCellValue property={property} cell={row.values[property.id]}
        version={{ id: row.id, title: rowTitle(row, properties), values: row.values, properties }} />
    </PersonValueLookArea>
  );
}

/** A card's title and the values it shows under it, as a board's and a gallery's card draws them. */
export function CardBody({ mark, shown, properties, workspaceId, titleClass, metaClass, pageIcons }: {
  mark: PageHistoryRowMark; shown: readonly PageHistoryDatabaseProperty[]; properties: readonly PageHistoryDatabaseProperty[];
  workspaceId?: string; titleClass: string; metaClass: string; pageIcons: boolean;
}) {
  const { t } = useTranslation("common");
  const values = shown.filter((property) => property.type !== "title" && mark.row.values[property.id]?.value != null);
  return (
    <>
      {/* Laid out as a shown card title (DatabaseCardTitleBox.module.css): its icon a record icon's 24px place. */}
      <span className={`${titleClass} ${titleStyles.title}`} data-row-title="">
        <CardTitleIcon row={rowPage(mark.row, workspaceId)} show={pageIcons} size={18} className={sheet.cardTitleIcon} />
        {rowTitle(mark.row, properties) || t("labels.untitled")}
      </span>
      {values.length ? (
        <div className={metaClass}>
          {values.map((property) => (
            <span key={property.id} className={sheet.cardLine} data-history-cell-changed={mark.changed?.has(property.id) ? "true" : undefined}>
              <Value property={property} mark={mark} properties={properties} />
            </span>
          ))}
        </div>
      ) : null}
    </>
  );
}
