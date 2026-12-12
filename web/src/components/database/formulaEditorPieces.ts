import { useDeferredValue, useEffect, useMemo, useRef } from "react";
import type { DbProperty, Page } from "@/lib/types";
import { relationFirstPage, relationPagesInOrder, useRelationPageVisits, useRelationPagesInOrder } from "./relationPageOrder";
import { formulaPageField, resolveFormulaPropertyReference } from "./formulaReferences";
import { formulaPieces, type FormulaPiece, type FormulaProblem, type FormulaScopeName } from "./formulaEditorModel";
import { formulaPropertyTypes } from "./formulaPropertyTypes";
import { formulaPropertyReading } from "./formulaTypes";

// The formula editor writes a property a formula names as a chip, a page's too — its
// database's property, of what isn't a page its own database's. Once a property it
// names isn't found, none it names after it is a chip, nor named as not found
// (prop("Nope") + prop("Text") * 2 names Nope alone, Text as text).

/** The formula as its editor writes it, with its chips. */
export function formulaEditorPieces(
  text: string, properties: readonly DbProperty[], names: readonly FormulaScopeName[], related?: Record<string, DbProperty[]>,
) {
  const { sources, lostAt } = formulaPropertyReading(text, formulaPropertyTypes(properties, true, related));
  return formulaPieces(text, (name, at) => {
    if (lostAt !== undefined && at !== undefined && at > lostAt) return undefined;
    const source = at === undefined ? undefined : sources.get(at);
    const among = source ? related?.[source] ?? (source === properties[0]?.databaseId ? properties : undefined) : properties;
    const property = (!source ? formulaPageField(properties, name) : undefined) ?? (among ? resolveFormulaPropertyReference(among, name) : undefined);
    return property ? { name: property.name, type: property.type } : undefined;
  }, names, true);
}

/** The problems a formula's names make, none for a property named after one not found. */
export function formulaWarningsKept(warnings: readonly FormulaProblem[], text: string, properties: readonly DbProperty[], related?: Record<string, DbProperty[]>) {
  const { lostAt } = formulaPropertyReading(text, formulaPropertyTypes(properties, true, related));
  return lostAt === undefined ? warnings : warnings.filter((item) => item.key !== "unknownProperty" || (item.start ?? 0) <= lostAt);
}

/**
 * Where a problem is underlined: every piece of the formula as its editor
 * writes it that the problem's place touches — a token, a chip, or a run of
 * what keeps the text's colour, its spaces and names no token colours with
 * it —: " # " in "1 # 2", " qqq" in "1 qqq", "qqq " in "qqq + 1", "==" whole
 * in "true == false == true" where the place named is its first letter
 * [14,15].
 */
export function formulaUnderlined<T extends { start?: number; end?: number }>(pieces: readonly FormulaPiece[], mark: T): T {
  if (mark.start === undefined || mark.end === undefined) return mark;
  let start = mark.start, end = mark.end, at = 0, runStart = 0;
  pieces.forEach((piece, index) => {
    const plain = !piece.kind && !piece.chip;
    if (!plain || index === 0 || pieces[index - 1].kind || pieces[index - 1].chip) runStart = at;
    at += piece.text.length;
    const next = pieces[index + 1];
    // A run of plain pieces ends where a token or chip follows, or the formula does.
    if (plain && next && !next.kind && !next.chip) return;
    if (runStart < mark.end! && at > mark.start!) [start, end] = [Math.min(start, runStart), Math.max(end, at)];
  });
  return start === mark.start && end === mark.end ? mark : { ...mark, start, end };
}

const NO_VISITS: ReadonlyMap<string, number> = new Map();

// A page the editor may preview a formula on: a row of its database, or the
// page it was opened on whether its parent is loaded or not (a row page opened
// by its address has none), out of the trash.
function previewable(page: Page | undefined, databaseId: string, openedOn?: string): page is Page {
  return Boolean(page && (page.id === openedOn || page.parentType === "database" && page.parentId === databaseId) && !page.inTrash && !page.archivedAt);
}

/**
 * The pages the editor may preview a formula on: its database's rows and the
 * page it was opened on whether its parent is loaded or not (a row page opened
 * by its address has none), in the order the list of them gives — one
 * search of the database, as its relation picker's (relationPagesInOrder):
 * the pages the reader opened on this browser first, in their order there
 * (lib/pageOpensHere.ts), then the rest by when they were last edited, the
 * latest first. The page it was opened on is ticked where it falls, first
 * only as the page just visited.
 */
export function formulaPreviewRows(pagesById: Readonly<Record<string, Page>>, databaseId: string, openedOn?: string,
  visited: ReadonlyMap<string, number> = NO_VISITS): Page[] {
  return relationPagesInOrder(Object.values(pagesById).filter((page) => previewable(page, databaseId, openedOn)), visited);
}

/**
 * The page a formula is previewed on and the pages it may be previewed on
 * (formulaPreviewRows), the pages the reader opened here read as the editor
 * opens. Opening the editor does nothing that grows with its database: the
 * page chosen — at first the one it was opened on — is looked up alone, else
 * the list's first is found in one pass. The list's pages are read and put in
 * order only while the list shows (`listed`), after it is drawn — none yet
 * (undefined) on the press that opens it —, many in slices
 * (useRelationPagesInOrder), `readRows` asking then for the database's pages
 * a row page opened alone hasn't read (it holds only its own).
 */
export function useFormulaPreviewRows(pagesById: Readonly<Record<string, Page>>, databaseId: string, { openedOn, chosen, listed, readRows }: {
  openedOn?: string; chosen?: string; listed: boolean; readRows?: () => void;
}): { row: Page | null; rows?: readonly Page[] } {
  const visited = useRelationPageVisits(true);
  const ordered = useDeferredValue(listed, false);
  // The list's pages as formulaPreviewRows finds them.
  const keep = useMemo(() => listed && ordered ? (page: Page) => previewable(page, databaseId, openedOn) : null, [databaseId, listed, openedOn, ordered]);
  const rows = useRelationPagesInOrder(pagesById, keep, visited);
  const picked = chosen === undefined ? undefined : pagesById[chosen];
  const own = previewable(picked, databaseId, openedOn) ? picked : undefined;
  const first = useMemo(() => own ? null : relationFirstPage(Object.values(pagesById).filter((page) => previewable(page, databaseId, openedOn)), visited),
    [databaseId, openedOn, own, pagesById, visited]);
  const read = useRef(readRows);
  read.current = readRows;
  useEffect(() => { if (listed) read.current?.(); }, [listed]);
  return { row: own ?? first, rows };
}
