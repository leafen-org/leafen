import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { GraphRow } from "@/contentGraph";
import type { PageHistoryRowMark } from "@/lib/pageHistoryChanges";
import type { Page, ViewConfig } from "@/lib/types";
import type { PageHistoryDatabase, PageHistoryDatabaseView } from "@/pageHistoryWire.generated";
import { PersonAvatar } from "./people/PersonAvatar";
import sheet from "./database/databaseSheet";
import { arrangeBoardColumns } from "./database/boardGroupSettings";
import { boardColumns } from "./database/boardColumns";
import { boardGroupMode, isBoardMainGroupProperty, type BoardMainGroupProperty } from "./database/boardGrouping";
import { isBoardValueGroupProperty } from "./database/boardValueGrouping";
import { nativeBoardGroupingBounds } from "./database/boardViewModel";
import { chipStyle } from "./database/colors";
import { galleryPresentationProperty } from "./database/galleryViewModel";
import { GroupPageGlyph } from "./database/GroupPageGlyph";
import { statusGroupTitle } from "./database/StatusGroupLabel";
import { tableHiddenGroupKeys } from "./database/tableGroupSettingsModel";
import { boardGroupPropertyId } from "./database/viewLayoutDefaults";
import { CardBody, marked, shownProperties, type KindProps } from "./PageHistoryDatabaseKindParts";
import { pageHistoryGraphProperties } from "./pageHistoryViewRows";
import styles from "./PageHistoryDatabaseKinds.module.css";
import { ownWords } from "@/lib/textDirection";

/**
 * The property a version's board groups by, as its live board finds it
 * (BoardView, boardGroupPropertyId): one its settings name, else its
 * default; none where the board couldn't group by it.
 */
export function pageHistoryBoardGroup(database: PageHistoryDatabase, view: PageHistoryDatabaseView) {
  const properties = pageHistoryGraphProperties(database);
  const id = boardGroupPropertyId(view.display, properties);
  const index = properties.findIndex((property) => property.id === id);
  if (index < 0) return undefined;
  const shown = galleryPresentationProperty(properties[index], index);
  return isBoardMainGroupProperty(shown) || isBoardValueGroupProperty(shown)
    ? { property: shown as BoardMainGroupProperty, graph: properties[index], properties } : undefined;
}

/**
 * A board's columns by the property it groups by, as its live board draws
 * them (BoardView, BoardColumn): by a property's options each its chip over
 * its cards, by people each its avatar and name, by a box checked and not,
 * by what cards hold (a related page, a date's week, a text) each named so,
 * in the order and with the empty ones its settings say, the one for no
 * value where the board puts it; read only, with no counts, "⋯ +" or "+ 새
 * 페이지", as Notion's preview (seen 2026-11-30 at 1440, dpr 1, two tabs:
 * 276px columns 12px apart, 260px cards; by a person the one its cards name
 * then "Who 없음", by a box "☑ Done" then "☐ Done", by a relation "Rel 없음"
 * then "📄 qzx row 0", by a date's weeks "Date 없음" then the weeks in
 * order).
 */
export function PageHistoryDatabaseBoard({ database, view, rows, colorOf, workspaceId }: KindProps): ReactNode {
  const { t } = useTranslation("boardView");
  const group = pageHistoryBoardGroup(database, view);
  if (!group) return null;
  const properties = database.properties ?? [];
  const shown = shownProperties(properties, view);
  const config = (view.display ?? {}) as Record<string, unknown>;
  // Each row as the live board reads its cards: by their values, its pages for a person's names.
  const byRow = new Map<GraphRow, PageHistoryRowMark>();
  const cards = rows.map((mark, index) => {
    const row = { id: mark.row.id, dataSourceId: database.dataSourceId ?? "", subitemParentId: null, position: String(index).padStart(6, "0"),
      values: mark.row.values } as unknown as GraphRow;
    byRow.set(row, mark);
    return row;
  });
  const pages = rows.map((mark) => ({ id: mark.row.id, properties: Object.fromEntries(Object.entries(mark.row.values)
    .map(([id, cell]) => [id, cell?.value])) }) as unknown as Page);
  const groupMode = boardGroupMode(config as ViewConfig, group.property, nativeBoardGroupingBounds);
  const { columns, valueGroups } = boardColumns({ property: group.property, graphProperty: group.graph, rows: cards, pages, config,
    properties: group.properties, pagesById: {}, bounds: nativeBoardGroupingBounds, groupMode,
    emptyLabel: t("noValue", { groupName: group.property.name }) });
  const hidden = tableHiddenGroupKeys(config);
  const checkbox = group.property.type === "checkbox", people = group.property.type === "person";
  const shownColumns = arrangeBoardColumns(columns.map((column) => checkbox ? { ...column, checked: column.key === "true" } : column),
    config, Boolean(valueGroups), group.property.type).filter((column) => !hidden.has(column.key));
  const size = typeof config.cardSize === "string" ? config.cardSize : undefined;
  return (
    <div className={`${sheet.board} ${styles.board}`} data-size={size} data-column-colors={String(config.boardColumnColors !== false)}>
      {shownColumns.map((column) => {
        const option = column.key === "__none" || column.key.startsWith("unknown:") || column.checked !== undefined ? null : column;
        return (
          <section key={column.key} className={sheet.boardCol} data-group-color={column.color}>
            <header className={sheet.boardColHead}>
              <span className={styles.boardHead}>
                {option && people ? <span className={sheet.boardValueGroup}>
                  <PersonAvatar className={sheet.personAvatar} userId={option.key} name={option.label} size={20} />
                  <span className={sheet.boardColName} {...ownWords()}>{option.label}</span>
                </span>
                  : option ? statusGroupTitle(column, option.label) ?? (option.color
                    ? <span className={sheet.chip} style={chipStyle(option.color)} {...ownWords()}><span className={sheet.chipText}>{option.label}</span></span>
                    : <span className={sheet.boardValueGroup}><GroupPageGlyph page={column.page} pixels={18} /><span className={sheet.boardColName} {...ownWords()}>{option.label}</span></span>)
                  : column.checked !== undefined ? (
                    <span className={sheet.boardCheckboxGroup} data-board-checkbox-group={column.checked ? "checked" : "unchecked"}>
                      <span className={sheet.cardCheckbox} data-checked={column.checked ? "true" : undefined} role="checkbox" aria-checked={column.checked} aria-disabled="true" />
                      <span className={sheet.boardColName} {...ownWords()}>{column.label}</span>
                    </span>
                  ) : <span className={sheet.boardNoGroup}>{column.label}</span>}
              </span>
            </header>
            <div className={sheet.boardCards}>
              {column.rows.map((row) => {
                const mark = byRow.get(row)!;
                return (
                  <div key={row.id} className={`${sheet.boardCardSlot} ${styles.cardMark}`} {...marked(mark, colorOf)}>
                    <div className={`${sheet.card} ${styles.card}`} data-size={size}>
                      <CardBody mark={mark} shown={shown} properties={properties} workspaceId={workspaceId}
                        titleClass={sheet.cardTitle} metaClass={sheet.cardMeta} pageIcons={config.showPageIcons !== false} />
                    </div>
                  </div>
                );
              })}
            </div>
          </section>
        );
      })}
    </div>
  );
}
