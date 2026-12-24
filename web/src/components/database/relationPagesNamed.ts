import { useMemo } from "react";
import type { PageNamed } from "@/components/page/PageNamed";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { dataSourcePageLastRead, useDataSourcePagesNamed } from "@/lib/dataSourcePages";
import { placesById } from "@/lib/rowsReplaced";
import type { Page } from "@/lib/types";
import { relationSession, relationWorkspace } from "./relationPageOrder";

type RowsByDatabase = Readonly<Record<string, readonly Page[] | undefined>>;
type IdsByDatabase = Readonly<Record<string, readonly string[]>>;

const pageId = (page: Page) => page.id;
const heldPage = (rows: readonly Page[] | undefined, id: string) => rows?.[placesById(rows, pageId).get(id) ?? -1];

/**
 * The pages values name, `asked` by the ID of the database each is a row of:
 * from the rows the screen holds, and those it doesn't — a database held
 * elsewhere, a page in the trash, which the screen's rows leave out and a
 * value goes on naming, one out of the reader's sight — asked of the server
 * by their IDs (lib/dataSourcePages.ts).
 */
export function useRelationPagesNamedIn(held: RowsByDatabase | null | undefined, asked: IdsByDatabase, workspace?: string) {
  const session = useProductPagesSelect(relationSession), productWorkspaceId = useProductPagesSelect(relationWorkspace);
  const elsewhere = useMemo(() => Object.fromEntries(Object.entries(asked).map(([dataSourceId, ids]) =>
    [dataSourceId, [...new Set(ids)].filter((id) => heldPage(held?.[dataSourceId], id) === undefined)])), [asked, held]);
  const named = useDataSourcePagesNamed(session, workspace ?? productWorkspaceId, elsewhere);
  return useMemo(() => (dataSourceId: string | undefined, id: string): PageNamed =>
    heldPage(held?.[dataSourceId ?? ""], id) ?? named.byId.get(id)
      ?? (named.whole ? "gone" : dataSourcePageLastRead(session, dataSourceId, id)), [held, named, session]);
}

/** The pages of one database that values name (useRelationPagesNamedIn), each found by its ID. */
export function useRelationPagesNamed(held: RowsByDatabase | null | undefined, dataSourceId: string | undefined, ids: readonly string[], workspace?: string) {
  const asked = useMemo((): IdsByDatabase => ({ [dataSourceId ?? ""]: ids }), [dataSourceId, ids]);
  const named = useRelationPagesNamedIn(held, asked, workspace);
  return useMemo(() => (id: string) => named(dataSourceId, id), [dataSourceId, named]);
}
