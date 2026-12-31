import { createContext } from "react";
import type { PropertyCellEnvironment } from "./propertyCellTypes";

/**
 * What runs a database's buttons where its other values are only read: on a
 * card of a view, or on a page of it, that is locked, being suggested, or its
 * reader's to read — whoever may run one does there, and it says why to whoever
 * may not (lib/buttonsRefused.ts). Null where nothing runs: in the trash, a
 * version, a preview.
 */
export const ReadButtonCells = createContext<PropertyCellEnvironment | null>(null);
