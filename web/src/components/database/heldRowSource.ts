import { createContext } from "react";
import type { GraphRow } from "@/contentGraph";

/**
 * The row as the rows its table is drawn from hold it, whatever its view's
 * filter keeps: none for a row trashed, archived or deleted
 * (useHeldCellEditor, linesMoved.ts). Null where the table has no such list.
 */
export type HeldRowSource = (rowId: string) => GraphRow | undefined;
export const HeldRowSourceContext = createContext<HeldRowSource | null>(null);
