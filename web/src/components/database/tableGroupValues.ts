import type { GraphProperty, GraphRow } from "@/contentGraph";
import type { DbProperty, Page, TextSpan } from "@/lib/types";
import { pageNamedTitle } from "@/components/page/PageNamed";
import { pageNamesNow } from "@/lib/pageNames";
import { rowGoneHere } from "@/lib/rowsGoneHere";
import { rowTypedOn } from "@/lib/rowTypedIn";
import { nativeBoardQueryBounds } from "./boardViewModel";
import { evaluateFormula, rollupFormulaValues } from "./formula";
import { propertiesOwnCopy } from "@/lib/closedDatabase";
import { evaluateRollupGroupingValue } from "./rollup";
import type { GroupPage } from "./GroupPageGlyph";
import { galleryPresentationPage, galleryPresentationProperty } from "./galleryViewModel";
import { cellWordsNow } from "./textCellValueNow";
import { numberFormatForProperty } from "./numberFormat";
import { shownNumberConfig } from "./rollupNumberDisplay";
import { valueAsRead } from "./valueAsRead";

/**
 * What each row groups by: its value as it reads (a status's default while
 * it sets none, valueAsRead), its maker or last editor, or
 * for a formula or rollup the value its cell works out, over the rows' pages
 * and any pages the view holds besides (the related pages they read). A row
 * typed in groups by its value as the typing began (rowTypedIn.ts).
 */
export function tableGroupValueReader(
  property: GraphProperty,
  properties: readonly GraphProperty[],
  rows: readonly GraphRow[],
  pagesById?: Readonly<Record<string, Page>>,
  /** The properties of the databases a rollup reads, as the view's cells hold them. */
  propsByDb?: Readonly<Record<string, readonly DbProperty[]>>,
): (row: GraphRow) => unknown {
  // Who made or last edited a row groups by that person.
  if (property.type === "created_by") return (row) => row.createdBy || undefined;
  if (property.type === "last_edited_by") return (row) => row.lastEditedBy || undefined;
  if (property.type !== "formula" && property.type !== "rollup") return (row) => valueAsRead(row, property, (rowTypedOn(row.id) ?? row).values[property.id]?.value);
  const titleProperty = properties.find((candidate) => candidate.type === "title");
  const pages: Record<string, Page> = { ...(pagesById ?? {}) };
  rows.forEach((row, position) => {
    pages[row.id] ??= galleryPresentationPage({ row, titleProperty, workspaceId: "", position });
  });
  const props = properties.map(galleryPresentationProperty);
  const prop = props.find((candidate) => candidate.id === property.id)!;
  // A formula reading another database through a relation reads its pages with that database's properties, as its cell does.
  const dbProps = { ...propsByDb, [property.dataSourceId]: props } as Record<string, DbProperty[]>;
  if (property.type === "rollup") {
    // A rollup groups by the values it works out, each related value it shows
    // as it is (tableGroupsOf).
    const relation = props.find((candidate) => candidate.id === prop.config?.rollupRelationPropertyId);
    const targetId = relation?.config?.relationDatabaseId ?? prop.databaseId;
    const others = Object.fromEntries(Object.entries(propsByDb ?? {}).map(([id, list]) => [id, propertiesOwnCopy(list)]));
    const targetProps = others[targetId] ?? (targetId === prop.databaseId ? props : []);
    return (row) => {
      const page = pages[row.id];
      if (!page) return undefined;
      try {
        const everyProps = { ...others, [property.dataSourceId]: props };
        const value = evaluateRollupGroupingValue({ row: page, prop, sourceProps: props, targetProps, pagesById: pages, propsByDb: everyProps,
          resolveComputedValue: rollupFormulaValues({ pagesById: pages, propsByDb: everyProps, bounds: nativeBoardQueryBounds.formula }),
          bounds: nativeBoardQueryBounds.formula.rollup });
        return value === "" || value === null ? undefined : value;
      } catch {
        return undefined;
      }
    };
  }
  return (row) => {
    const page = pages[row.id];
    if (!page) return undefined;
    try {
      return evaluateFormula({ row: page, prop, props, pagesById: pages, propsByDb: dbProps, bounds: nativeBoardQueryBounds.formula });
    } catch {
      // A formula that can't be worked out groups with the empty ones.
      return undefined;
    }
  };
}

/**
 * What a related page's group is called: its title as its relation cell
 * shows it, from the view's own rows or the pages it holds besides; one out
 * of the reader's sight as the cell says it, "사용 권한 없음" beside the
 * crossed-out eye (PageNamed.tsx).
 */
export function tableGroupPages(
  properties: readonly GraphProperty[],
  rows: readonly GraphRow[],
  pagesById?: Readonly<Record<string, Page>>,
  /** The properties of the databases a rollup reads, as its values are read with (tableGroupValueReader). */
  propsByDb?: Readonly<Record<string, readonly DbProperty[]>>,
) {
  const titleProperty = properties.find((candidate) => candidate.type === "title");
  // Made when a group asks for a page's title (a relation's), not for every grouping.
  let own: Map<string, GraphRow> | null = null;
  // The titles and texts naming someone renamed since, by the words stored, made when a text's group is first named.
  let renamed: Map<string, string> | null = null;
  const pageOf = (pageId: string) => {
    own ??= new Map(rows.map((row) => [row.id, row]));
    const row = own.get(pageId);
    return row ? galleryPresentationPage({ row, titleProperty, workspaceId: "", position: 0 }) : pagesById?.[pageId];
  };
  const unseen = (pageId: string) => pagesById && !rowGoneHere(pageId) ? "unseen" as const : undefined;
  return {
    numberFormat: (property: GraphProperty) => {
      const shown = property.type === "rollup" ? properties.map(galleryPresentationProperty) : [];
      const own = shown.find((candidate) => candidate.id === property.id);
      return numberFormatForProperty(own ? { config: shownNumberConfig(own, shown, propsByDb) } : property);
    },
    textNow: (text: string) => {
      renamed ??= new Map(rows.flatMap((row) => Object.values(row.values).flatMap((cell): [string, string][] => {
        if (cell.type !== "title" && cell.type !== "rich_text") return [];
        const now = cellWordsNow(cell.spans as TextSpan[] | undefined, cell.value);
        return now === cell.value ? [] : [[String(cell.value), String(now)]];
      })));
      return renamed.get(text) ?? text;
    },
    pageTitle: (pageId: string) => pageNamedTitle(pageOf(pageId) ?? unseen(pageId), pageNamesNow),
    pageIcon: (pageId: string): GroupPage | undefined => {
      const page = pageOf(pageId);
      return page ? { icon: page.icon ?? "", iconType: page.iconType, workspaceId: page.workspaceId } : unseen(pageId);
    },
  };
}
