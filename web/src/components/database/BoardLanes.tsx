import { statusGroupTitle } from "./StatusGroupLabel";
import { useRef, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { CaretRightFill, DotsHorizontal, Plus } from "../icons";
import { keptItems } from "@/lib/rowsReplaced";
import { cappedCount } from "@/lib/countCap";
import { useBoardColumnDrop, type BoardCardDrop } from "./boardColumnDrop";
import type { BoardBucket } from "./boardViewModel";
import { chipStyle } from "./colors";
import { GroupPageGlyph } from "./GroupPageGlyph";
import { groupPageId, GroupPageName } from "./GroupPageName";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { useViewOffersNewRows } from "./databaseArchivedRowsContext";
import styles from "./databaseSheet";
import laneStyles from "./BoardLanes.module.css";
import { ownWords } from "@/lib/textDirection";

/** A folded sub-group's part of a column, none of its cards drawn: a card let go on the sub-group's name goes first among them, in the column it is let go in (boardRoomColumn). */
function FoldedCell({ columnKey, laneKey, drop }: { columnKey: string; laneKey: string; drop: BoardCardDrop }) {
  const cellRef = useRef<HTMLDivElement>(null);
  const over = useBoardColumnDrop(cellRef, columnKey, drop.dragScope, { count: 0, rowIds: [], laneKey, onDropAt: drop.onDropAt, canTakeCard: drop.canTakeCard });
  return <div ref={cellRef} className={`${styles.boardCol} ${laneStyles.foldedCell}`} data-board-part="folded" data-card-group={columnKey} data-subgroup-id={laneKey}>
    {over === "end" && <div className={`${styles.boardDropLine} ${laneStyles.foldedLine}`} aria-hidden="true" />}
  </div>;
}

const cellsKept = new WeakMap<object, Map<string, WeakMap<readonly { id: string }[], readonly { id: string }[]>>>();
const idOf = (row: { id: string }) => row.id;

/**
 * A column's cards in a sub-group (`laneKey`, among those `keysOf` says a
 * card is in), in the column's order: kept for the column's cards and, when
 * an edit that arrives changes some, followed for those alone
 * (lib/rowsReplaced.ts keptItems), not every card looked up again each time
 * the board draws.
 */
export function laneCell<Row extends { id: string }>(columnRows: readonly Row[], laneKey: string, keysOf: (row: Row) => readonly string[]): Row[] {
  let byLane = cellsKept.get(keysOf);
  if (!byLane) cellsKept.set(keysOf, byLane = new Map());
  let kept = byLane.get(laneKey);
  if (!kept) byLane.set(laneKey, kept = new WeakMap());
  return keptItems(columnRows, kept as WeakMap<readonly Row[], readonly Row[]>, (row) => keysOf(row).includes(laneKey), idOf) as Row[];
}

/**
 * A board split by a second property: the columns' heads once on top, then each sub-group as a row
 * across every column — its name, which folds it, the fold kept with the view — and under it a cell
 * per column with that column's cards of the sub-group and "새 페이지"; last, "+ 신규 그룹" (`addLane`,
 * ViewGroupAdd by what the sub-groups are grouped by), at their start. Pointed at, a sub-group's
 * head shows "⋯", its menu, and "+", a page made in it, after its name and the count its menu shows.
 */
export function BoardLanes<Row extends { id: string }>({ columns, lanes, laneKeysOf, folded, onFold, addLane, counted, people = false, onLaneMenu, onLaneAdd, drop, renderColumn }: {
  columns: readonly BoardBucket<Row>[];
  lanes: readonly BoardBucket<Row>[];
  /** The keys of the sub-groups a card is in. */
  laneKeysOf(row: Row): readonly string[];
  folded: ReadonlySet<string>;
  onFold(key: string, folded: boolean): void;
  /** "+ 신규 그룹", given the class that places it. */
  addLane?: (className: string) => ReactNode;
  /** The sub-groups whose count shows, hidden until their menu shows it. */
  counted?: ReadonlySet<string>;
  /** Its sub-groups are people: each named after their avatar, as a person's column (BoardColumn). */
  people?: boolean;
  /** A sub-group's "⋯", or its name chip (`naming`): an option's sub-group renamed in place, a person's given another (useBoardLanes). */
  onLaneMenu?: (lane: BoardBucket<Row>, element: HTMLElement, naming?: boolean) => void;
  onLaneAdd?: (laneKey: string) => void;
  /** How a card is let go on a sub-group's name while it is folded. */
  drop: BoardCardDrop;
  renderColumn(column: BoardBucket<Row>, part: "head" | "cell", laneKey?: string): ReactNode;
}) {
  const { t } = useTranslation(["pageTreeItem", "boardView", "propValue"]);
  const offersNewRows = useViewOffersNewRows();
  const person = (lane: BoardBucket<Row>) => people && lane.key !== "__none" && !lane.key.startsWith("unknown:");
  return (
    <div className={laneStyles.lanes} data-board-lanes>
      <div className={laneStyles.row}>{columns.map((column) => renderColumn(column, "head"))}</div>
      {lanes.map((lane) => {
        const open = !folded.has(lane.key);
        return (
          <section key={lane.key} className={laneStyles.lane} data-board-lane={lane.key} data-lane-open={open ? "" : undefined}>
            <header className={laneStyles.laneHead}>
              <div className={laneStyles.laneLine}>
                <button type="button" className={laneStyles.fold} aria-expanded={open}
                  aria-label={t(open ? "pageTreeItem:collapse" : "pageTreeItem:expand", { title: lane.label })} onClick={() => onFold(lane.key, open)}>
                  <CaretRightFill aria-hidden="true" />
                </button>
                {/* An unnamed, disabled checkbox and the property's name. */}
                {lane.checked !== undefined ? (
                  <span className={styles.boardCheckboxGroup}>
                    <span className={styles.cardCheckbox} data-checked={lane.checked ? "true" : undefined}
                      role="checkbox" aria-checked={lane.checked} aria-disabled="true">
                    </span>
                    {lane.label}
                  </span>
                ) : onLaneMenu && lane.key !== "__none" && (person(lane) || !lane.statusStage && (lane.statusOption || lane.color)) ? (
                  // An option's chip is pressed to rename it in place, a person's to give the sub-group another person, as a column's (BoardColumn).
                  <button type="button" className={`${styles.boardGroupBtn} ${laneStyles.laneName}`} data-lane-name onClick={(event) => onLaneMenu(lane, event.currentTarget, true)}>
                    {laneName(lane, person(lane))}</button>
                ) : lane.key !== "__none" && !person(lane) && !lane.statusStage && (lane.statusOption || lane.color)
                  ? <span className={laneStyles.laneChip}>{laneName(lane, false)}</span>
                  : laneName(lane, person(lane))}
                {counted?.has(lane.key) ? <span className={laneStyles.count}>{cappedCount(lane.rows.length)}</span> : null}
                {onLaneMenu ? <button type="button" className={styles.boardGroupMore} data-lane-action aria-label={t("boardView:groupActions", { groupName: lane.label })}
                  onClick={(event) => onLaneMenu(lane, event.currentTarget)}><DotsHorizontal size="small" aria-hidden="true" /></button> : null}
                {onLaneAdd && offersNewRows ? <button type="button" className={styles.boardGroupMore} data-lane-action aria-label={t("boardView:addToGroup", { groupName: lane.label })}
                  onClick={() => onLaneAdd(lane.key)}><Plus size="small" aria-hidden="true" /></button> : null}
              </div>
            </header>
            {open ? (
              <div className={laneStyles.row}>
                {columns.map((column) => renderColumn({ ...column, rows: laneCell(column.rows, lane.key, laneKeysOf) }, "cell", lane.key))}
              </div>
            ) : <div className={laneStyles.row}>{columns.map((column) => <FoldedCell key={column.key} columnKey={column.key} laneKey={lane.key} drop={drop} />)}</div>}
          </section>
        );
      })}
      {addLane?.(laneStyles.addLane)}
    </div>
  );
}

/** A sub-group's name as its head shows it: a status's mark or option, an option's chip, a relation's page (GroupPageName), no value's words, or its value's. */
function laneName<Row>(lane: BoardBucket<Row>, person = false) {
  if (person) return <span className={styles.boardValueGroup}>
    <PersonAvatar className={styles.personAvatar} userId={lane.key} name={lane.label} size={20} />
    <span className={styles.boardColName} {...ownWords()}>{lane.label}</span>
  </span>;
  const pageId = groupPageId(lane);
  if (pageId) return <GroupPageName pageId={pageId} page={lane.page} name={lane.label} className={laneStyles.lanePage} />;
  return statusGroupTitle(lane, lane.label) ?? (lane.color ? <span className={styles.chip} style={chipStyle(lane.color)}><span className={styles.chipText} {...ownWords()}>{lane.label}</span></span>
    : lane.key === "__none" ? <span className={styles.boardNoGroup}>{lane.label}</span>
    : <span className={styles.boardValueGroup}><GroupPageGlyph page={lane.page} pixels={18} />{lane.label}</span>);
}
