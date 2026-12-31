import { createContext, type ReactNode } from "react";

/** What stands for "새로 만들기" at a toolbar's end, where a page has its own: "내 작업"'s "새 작업". */
export const DatabaseNewRowControlContext = createContext<ReactNode>(null);

/** What stands for the "데이터 소스 설정" rows of a view's settings, where a page has its own: "내 작업"'s "작업 출처". */
export const DatabaseSourceSettingsContext = createContext<ReactNode>(null);

/**
 * Whether a view's "데이터 소스 설정" is its "속성 편집" alone, with no "데이터 소스 관리"
 * after it, where its source is no database to change, convert, automate or
 * archive from there: People's, as its owner sees it on People and in a
 * linked view of it, which databaseSourceRules.tsx decides.
 */
export const DatabaseSourcePropertiesOnlyContext = createContext(false);

/** What follows the lock in a view's settings, where a page has its own: "내 작업"'s "작업이 보이지 않나요?". */
export const DatabaseSettingsFootContext = createContext<ReactNode>(null);

/**
 * Whether a view's rows take a new one, where a page decides it — "내 작업"
 * only while one of its sources does — or its source does: People's never
 * (databaseSourceRules.tsx). Without it no layout offers one
 * (useViewOffersNewRows).
 */
export const DatabaseRowsAddableContext = createContext(true);

export const NO_SOURCES: readonly string[] = [];

/** The sources of the database shown in which its reader may make pages (sourcesReadersMakePagesIn), as its block says. */
export const SourcesReadersMakePagesInContext = createContext(NO_SOURCES);

/**
 * Whether the reader of a view, which takes no edits of theirs, may make
 * pages in its source all the same (SourcesReadersMakePagesInContext): its
 * layouts and its "새로 만들기" make rows (useViewTakesNewRows), theirs to
 * edit; the rest of the view stays read only. databaseSourceRules.tsx says
 * it for each source.
 */
export const DatabaseReadersMakePagesContext = createContext(false);

/**
 * Whether a group's "⋯" sends its pages to the trash together
 * (GroupOptionsMenu), where a page decides it: not in "내 작업", whose groups
 * hold tasks of several databases.
 */
export const DatabaseGroupTrashContext = createContext(true);

/**
 * Whether a view's rows can be searched, where a page decides it: "내 작업"
 * only once it has a source. Without one its search stays, faded
 * (DatabaseToolbarControls).
 */
export const DatabaseSearchableContext = createContext(true);

/**
 * What an empty list shows in place of its "+ 새 …" line, where a page has
 * its own: "내 작업"'s "일치하는 작업이 없습니다." with its "+ 새 작업", given the list's own
 * way to add a row when it takes one.
 */
export const DatabaseEmptyRowsContext = createContext<((addRow?: () => void) => ReactNode) | null>(null);

/**
 * A row's value a page draws its own way, else nothing: "내 작업"'s source,
 * its database's icon and name as a link to it. It is drawn so in every
 * layout (PropValue) and takes no edit of its own there — no box opens at its
 * press, which is its own (CardValuePress, TimelineRows; a table's cell
 * by the row's readOnlyValues) — and no value tools under the pointer
 * (TableCellValueTools), being no value of the row's to comment on or copy.
 */
export const DatabaseOwnValueContext = createContext<((rowId: string, propertyId: string) => ReactNode) | null>(null);

/** Whether a row's value is one its page draws its own way (DatabaseOwnValueContext). */
export const drawnOwnWay = (own: ((rowId: string, propertyId: string) => ReactNode) | null, rowId: string, propertyId: string) =>
  own?.(rowId, propertyId) != null;

/**
 * A press on a table's cell — a timeline's table's too — of a value its page
 * draws its own way (marked `data-own-value`), off the value's link: it does
 * nothing at all, its cell not chosen and the rows or cards chosen kept
 * (keepsViewChoice), as the value is no value of the row's to choose; the
 * link, which runs the cell's width, takes its own press, and Shift and a
 * press still choose rows. True when it took the press.
 */
export function ownValueCellPress(event: { currentTarget: Element; target: EventTarget | null; shiftKey: boolean; preventDefault(): void }): boolean {
  if (!event.currentTarget.hasAttribute("data-own-value") || event.shiftKey
    || (event.target instanceof Element && event.target.closest("a, button"))) return false;
  event.preventDefault();
  return true;
}
